// Package session runs a node's agent conversations. Each session is an
// actor: one goroutine owns its state, its timeline and its agent process.
package session

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
	"github.com/1molchuan/1molchuan-code/server/node/store"
)

// Workspaces resolves workspace names to directories.
type Workspaces interface {
	Path(name string) (string, error)
}

// Attachments resolves uploaded attachment ids to files on disk.
type Attachments interface {
	Resolve(id string) (driver.Attachment, error)
}

type Manager struct {
	store       *store.Store
	publish     func(*nodev1.Event)
	workspaces  Workspaces
	attachments Attachments
	order       []string

	// probeCtx ends the probes in flight when the manager closes.
	probeCtx   context.Context
	stopProbes context.CancelFunc
	probes     sync.WaitGroup
	probing    sync.Map // driver.Driver → struct{} while its Probe runs
	closeOnce  sync.Once

	mu      sync.Mutex
	drivers map[string]driver.Driver
	// disabled holds the agents the settings turned off, by id.
	disabled map[string]bool
	// installed holds each agent as its driver's Agent describes it, by id.
	installed map[string]*nodev1.Agent
	// agents are what clients are offered: installed, with the catalog and
	// the settings.
	agents   map[string]*nodev1.Agent
	sessions map[string]*Session
	// catalogs holds what each agent offered, as probed or told in a
	// conversation, by agent id.
	catalogs map[string]store.StoredCatalog
}

const catalogMaxAge = time.Hour

// probeTimeouts bound each agent's Probe. The ACP agents, which open a
// session and walk its models, get acpProbeTimeout.
var probeTimeouts = map[string]time.Duration{
	"claude": 20 * time.Second,
	"codex":  15 * time.Second,
}

const acpProbeTimeout = 45 * time.Second

// disabledReason is the unavailable_reason of an agent the settings turned off.
const disabledReason = "已在设置中停用"

// NewManager loads the stored catalogs, settings, sessions and tasks and
// starts probing the agents. publish receives every change; order lists the
// drivers by agent id in the order agents are presented.
func NewManager(ctx context.Context, st *store.Store, publish func(*nodev1.Event), ws Workspaces, att Attachments, drivers map[string]driver.Driver, order []string) (*Manager, error) {
	catalogs, err := st.Catalogs()
	if err != nil {
		return nil, err
	}
	settings, err := st.NodeSettings()
	if err != nil {
		return nil, err
	}
	probeCtx, stopProbes := context.WithCancel(context.Background())
	m := &Manager{
		store:       st,
		publish:     publish,
		workspaces:  ws,
		attachments: att,
		order:       order,
		probeCtx:   probeCtx,
		stopProbes: stopProbes,
		drivers:    maps.Clone(drivers),
		disabled:   disabledOf(settings),
		installed:  make(map[string]*nodev1.Agent),
		agents:     make(map[string]*nodev1.Agent),
		sessions:   make(map[string]*Session),
		catalogs:   catalogs,
	}
	m.RefreshAgents(ctx, false)
	if err := m.load(); err != nil {
		m.Close()
		return nil, err
	}
	return m, nil
}

func disabledOf(settings *nodev1.NodeSettings) map[string]bool {
	disabled := make(map[string]bool)
	for id, a := range settings.Agents {
		disabled[id] = a.Disabled
	}
	return disabled
}

// load starts the stored sessions with their timelines and tasks.
func (m *Manager) load() error {
	stored, err := m.store.Sessions()
	if err != nil {
		return err
	}
	storedTasks, err := m.store.Tasks()
	if err != nil {
		return err
	}
	tasks := make(map[string][]*nodev1.Task)
	for _, t := range storedTasks {
		tasks[t.SessionID] = append(tasks[t.SessionID], t.Task)
	}
	for _, s := range stored {
		id := idOf(s.Session.Name)
		items, err := m.store.Items(id)
		if err != nil {
			return err
		}
		upgrade(s.Session)
		sess := newSession(m, s.Session, s.Handle, items, tasks[id])
		sess.recover()
		m.sessions[sess.id] = sess
		go sess.run()
	}
	return nil
}

// upgrade carries a session an older node stored to the current fields.
func upgrade(data *nodev1.Session) {
	// Claude's plan was a mode before it became Session.plan.
	if data.Agent == "claude" && data.Mode == "plan" {
		data.Mode, data.Plan = "default", true
	}
	// Claude's default model was no --model; now it is --model default.
	if data.Agent == "claude" && data.Model == "" {
		data.Model = "default"
	}
}

// RefreshAgents asks every driver's CLI for its version and returns the
// agents in order with their cached catalogs. Catalogs that are missing,
// stale, of another version or, with force, any, are probed again in the
// background; each new one is published as AgentsChanged.
func (m *Manager) RefreshAgents(ctx context.Context, force bool) []*nodev1.Agent {
	m.mu.Lock()
	drivers := maps.Clone(m.drivers)
	m.mu.Unlock()
	installed := make([]*nodev1.Agent, len(m.order))
	var wg sync.WaitGroup
	for i, id := range m.order {
		wg.Go(func() { installed[i] = drivers[id].Agent(ctx) })
	}
	wg.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, id := range m.order {
		// A driver set meanwhile describes itself in its Reprobe.
		if m.drivers[id] == drivers[id] {
			m.installed[id] = installed[i]
		}
		m.offer(id, force)
	}
	return m.agentList()
}

// offer makes the agent clients are offered from the installed one, its
// catalog and the settings, and probes it when it is enabled and its
// catalog is missing, stale, of another version or, with force, any.
// m.mu is held.
func (m *Manager) offer(id string, force bool) {
	a := m.installed[id]
	c, known := m.catalogs[id]
	if known {
		a = withCatalog(a, c.Agent)
	}
	if m.disabled[id] {
		a = proto.Clone(a).(*nodev1.Agent)
		a.UnavailableReason = disabledReason
	}
	m.agents[id] = a
	if a.UnavailableReason == "" && (force || !fresh(c, a.Version)) {
		m.probe(id, a.Version)
	}
}

// agentList returns the offered agents in order. m.mu is held.
func (m *Manager) agentList() []*nodev1.Agent {
	list := make([]*nodev1.Agent, 0, len(m.order))
	for _, id := range m.order {
		list = append(list, m.agents[id])
	}
	return list
}

// SetDriver makes d the agent's driver. Sessions with a running agent
// process keep it; the next process starts with d.
func (m *Manager) SetDriver(id string, d driver.Driver) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.drivers[id] = d
}

// SetDisabled turns off the agents in disabled and on the others, and
// publishes the agents. Agents turned off are not probed; those turned on
// are, when their catalog needs it.
func (m *Manager) SetDisabled(disabled map[string]bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.disabled = disabled
	for _, id := range m.order {
		m.offer(id, false)
	}
	m.publishAgents()
}

// Reprobe asks the agent's CLI again, in the background, what it is and
// what it offers, as after its driver changed.
func (m *Manager) Reprobe(id string) {
	m.mu.Lock()
	d := m.drivers[id]
	m.mu.Unlock()
	m.probes.Go(func() {
		a := d.Agent(m.probeCtx)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.drivers[id] != d {
			return
		}
		m.installed[id] = a
		m.offer(id, true)
		m.publishAgents()
	})
}

func fresh(c store.StoredCatalog, version string) bool {
	probed := c.Agent.GetCatalogTime()
	return c.Version == version && probed != nil && time.Since(probed.AsTime()) < catalogMaxAge
}

// probe runs the agent's Probe in the background unless one already runs.
// A failed probe keeps the catalog and tells why in its warning, without
// storing it. m.mu is held.
func (m *Manager) probe(id, version string) {
	d := m.drivers[id]
	if _, running := m.probing.LoadOrStore(d, struct{}{}); running {
		return
	}
	m.probes.Go(func() {
		defer m.probing.Delete(d)
		ctx, cancel := context.WithTimeout(m.probeCtx, cmp.Or(probeTimeouts[id], acpProbeTimeout))
		defer cancel()
		probed, err := d.Probe(ctx)
		m.mu.Lock()
		defer m.mu.Unlock()
		// What a replaced driver's CLI offers is not the agent's any more.
		if m.drivers[id] != d {
			return
		}
		a := m.agents[id]
		if err != nil {
			c := catalogOf(a)
			c.Warning = fmt.Sprintf("无法读取 %s 的模型列表：%v", a.Title, err)
			m.catalogs[id] = store.StoredCatalog{Version: m.catalogs[id].Version, Agent: c}
			m.setCatalog(id, c)
			return
		}
		c := catalogOf(probed)
		c.CatalogTime = timestamppb.Now()
		m.putCatalog(id, version, c)
	})
}

// learn records what an agent offered in a conversation. Models that come
// without options keep the options known for them. Known options keep their
// defaults: a conversation tells the values it runs with, which are its own
// choices, not what every other session starts with.
func (m *Manager) learn(agentID string, cat driver.Catalog) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[agentID]
	known := catalogOf(a)
	c := catalogOf(a)
	if cat.Models != nil {
		c.Models = keepKnown(cat.Models, known.Models)
	}
	if cat.Modes != nil {
		c.Modes = cat.Modes
	}
	if cat.Options != nil {
		c.Options = keepDefaults(cat.Options, known.Options)
	}
	if proto.Equal(c, known) {
		return
	}
	m.putCatalog(agentID, a.Version, c)
}

// putCatalog stores the agent's catalog and publishes it. m.mu is held.
func (m *Manager) putCatalog(id, version string, c *nodev1.Agent) {
	if err := m.store.PutCatalog(id, version, c); err != nil {
		slog.Error("persist catalog", "agent", id, "err", err)
	}
	m.catalogs[id] = store.StoredCatalog{Version: version, Agent: c}
	m.setCatalog(id, c)
}

// setCatalog gives the agent the catalog and publishes the agents. m.mu is held.
func (m *Manager) setCatalog(id string, c *nodev1.Agent) {
	// Agents in the map may be read by a response being sent; replace, not change.
	m.agents[id] = withCatalog(m.agents[id], c)
	m.publishAgents()
}

// publishAgents publishes the offered agents. m.mu is held.
func (m *Manager) publishAgents() {
	m.publish(&nodev1.Event{Kind: &nodev1.Event_Agents{Agents: &nodev1.AgentsChanged{Agents: m.agentList()}}})
}

// catalogOf keeps the fields of a that probing and conversations decide.
func catalogOf(a *nodev1.Agent) *nodev1.Agent {
	return &nodev1.Agent{
		Models:       a.Models,
		Modes:        a.Modes,
		Options:      a.Options,
		DefaultModel: a.DefaultModel,
		DefaultMode:  a.DefaultMode,
		SupportsPlan: a.SupportsPlan,
		CustomModels: a.CustomModels,
		Commands:     a.Commands,
		Warning:      a.Warning,
		CatalogTime:  a.CatalogTime,
	}
}

// withCatalog returns a copy of the installed agent with the catalog's fields.
func withCatalog(installed, c *nodev1.Agent) *nodev1.Agent {
	a := proto.Clone(installed).(*nodev1.Agent)
	a.Models, a.Modes, a.Options = c.Models, c.Modes, c.Options
	a.DefaultModel, a.DefaultMode = c.DefaultModel, c.DefaultMode
	a.SupportsPlan, a.CustomModels = c.SupportsPlan, c.CustomModels
	a.Commands, a.Warning, a.CatalogTime = c.Commands, c.Warning, c.CatalogTime
	return a
}

// keepKnown gives the models the options, or the defaults, known for them.
func keepKnown(models, known []*nodev1.AgentModel) []*nodev1.AgentModel {
	out := make([]*nodev1.AgentModel, len(models))
	for i, model := range models {
		k := find(known, model.Id).GetOptions()
		model = proto.Clone(model).(*nodev1.AgentModel)
		if len(model.Options) == 0 {
			model.Options = k
		}
		model.Options = keepDefaults(model.Options, k)
		out[i] = model
	}
	return out
}

// keepDefaults gives the options the defaults known for them, where they
// still allow those.
func keepDefaults(options, known []*nodev1.AgentOption) []*nodev1.AgentOption {
	out := make([]*nodev1.AgentOption, len(options))
	for i, o := range options {
		if k := find(known, o.Id); k != nil && k.DefaultValue != o.DefaultValue && allows(o, k.DefaultValue) {
			o = proto.Clone(o).(*nodev1.AgentOption)
			o.DefaultValue = k.DefaultValue
		}
		out[i] = o
	}
	return out
}

// Interactive returns an agent and the command line of its own interactive CLI.
func (m *Manager) Interactive(id string) (*nodev1.Agent, []string, error) {
	agent, err := m.agent(id)
	if err != nil {
		return nil, nil, err
	}
	if agent.UnavailableReason != "" {
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, agent.UnavailableReason)
	}
	return agent, m.driver(id).Interactive(), nil
}

func (m *Manager) driver(id string) driver.Driver {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.drivers[id]
}

func (m *Manager) agent(id string) (*nodev1.Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.agents[id]
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "unknown agent %q", id)
	}
	return a, nil
}

// all returns the sessions; one may be deleted by the time it is asked.
func (m *Manager) all() []*Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Collect(maps.Values(m.sessions))
}

func (m *Manager) List() []*nodev1.Session {
	sessions := m.all()
	out := make([]*nodev1.Session, 0, len(sessions))
	for _, s := range sessions {
		// A session deleted since the lock was released has no snapshot.
		if snap := s.snapshot(); snap != nil {
			out = append(out, snap)
		}
	}
	return out
}

// InWorkspace tells whether any session runs in the workspace.
func (m *Manager) InWorkspace(workspace string) bool {
	for _, s := range m.List() {
		if s.Workspace == workspace {
			return true
		}
	}
	return false
}

func (m *Manager) Get(name string) (*Session, error) {
	id, ok := ids.ID("sessions", name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q is not a session name", name)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, connect.Errorf(connect.CodeNotFound, "%s not found", name)
	}
	return s, nil
}

func (m *Manager) Create(ctx context.Context, req *nodev1.CreateSessionRequest) (*nodev1.Session, error) {
	if _, err := m.workspaces.Path(req.Workspace); err != nil {
		return nil, err
	}
	agent, err := m.agent(req.Agent)
	if err != nil {
		return nil, err
	}
	if agent.UnavailableReason != "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, agent.UnavailableReason)
	}
	want := driver.Settings{
		Model:   firstNonEmpty(req.Model, agent.DefaultModel),
		Mode:    firstNonEmpty(req.Mode, agent.DefaultMode),
		Plan:    req.Plan && agent.SupportsPlan,
		Options: req.Options,
	}
	if err := validate(agent, driver.Settings{}, want); err != nil {
		return nil, err
	}
	resolved, err := m.resolveAttachments(req.Attachments)
	if err != nil {
		return nil, err
	}
	now := timestamppb.Now()
	data := &nodev1.Session{
		Name:       ids.Name("sessions", ids.New()),
		Workspace:  req.Workspace,
		Agent:      agent.Id,
		Model:      want.Model,
		Mode:       want.Mode,
		Plan:       want.Plan,
		Options:    want.Options,
		Title:      titleFrom(req.Text, resolved),
		State:      nodev1.SessionState_SESSION_STATE_IDLE,
		CreateTime: now,
		UpdateTime: now,
	}
	s := newSession(m, data, "", nil, nil)
	if err := m.store.PutSession(s.id, data, ""); err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.sessions[s.id] = s
	m.mu.Unlock()
	go s.run()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{Session: proto.Clone(data).(*nodev1.Session)}}})
	if req.Text != "" || len(resolved) > 0 {
		// A first message that fails leaves the session FAILED with the
		// error, which the client opens it to show.
		s.sendResolved(ctx, req.Text, resolved)
	}
	return s.snapshot(), nil
}

func (m *Manager) resolveAttachments(ids []string) ([]driver.Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]driver.Attachment, len(ids))
	for i, id := range ids {
		att, err := m.attachments.Resolve(id)
		if err != nil {
			return nil, err
		}
		out[i] = att
	}
	return out, nil
}

func (m *Manager) Delete(ctx context.Context, name string) error {
	s, err := m.Get(name)
	if err != nil {
		return err
	}
	// Out of the map first, so Close cannot stop it a second time.
	m.mu.Lock()
	delete(m.sessions, s.id)
	m.mu.Unlock()
	s.stop()
	if err := m.store.DeleteSession(s.id); err != nil {
		return err
	}
	m.publish(&nodev1.Event{Kind: &nodev1.Event_SessionRemoved{SessionRemoved: &nodev1.SessionRemoved{Name: name}}})
	return nil
}

// Close stops the probes and every session's agent process. The Shutdown
// RPC and the daemon's exit both call it.
func (m *Manager) Close() {
	m.closeOnce.Do(func() {
		m.stopProbes()
		m.probes.Wait()
		var wg sync.WaitGroup
		for _, s := range m.all() {
			wg.Go(s.stop)
		}
		wg.Wait()
	})
}

func (m *Manager) persistItem(sessionID string, ord int, it *nodev1.Item) {
	if err := m.store.PutItem(sessionID, ord, it); err != nil {
		slog.Error("persist item", "session", sessionID, "item", it.Id, "err", err)
	}
}

func (m *Manager) persistSession(id string, data *nodev1.Session, handle string) {
	if err := m.store.PutSession(id, data, handle); err != nil {
		slog.Error("persist session", "session", id, "err", err)
	}
}

// validate checks the settings that change from prev to next against what
// the agent is known to offer; an agent that has not told its choices yet
// accepts any. Settings that stay are not checked again, so a session keeps
// working after its agent stopped offering them.
func validate(agent *nodev1.Agent, prev, next driver.Settings) error {
	if len(agent.Models) == 0 && len(agent.Modes) == 0 {
		return nil
	}
	if next.Model != prev.Model && len(agent.Models) > 0 && !agent.CustomModels && find(agent.Models, next.Model) == nil {
		return connect.Errorf(connect.CodeInvalidArgument, "%s has no model %q", agent.Title, next.Model)
	}
	if next.Mode != prev.Mode && len(agent.Modes) > 0 && find(agent.Modes, next.Mode) == nil {
		return connect.Errorf(connect.CodeInvalidArgument, "%s has no mode %q", agent.Title, next.Mode)
	}
	if next.Plan && !prev.Plan && !agent.SupportsPlan {
		return connect.Errorf(connect.CodeInvalidArgument, "%s has no plan mode", agent.Title)
	}
	options := optionsOf(agent, next.Model)
	for id, v := range next.Options {
		if next.Model == prev.Model && prev.Options[id] == v {
			continue
		}
		o := find(options, id)
		if o == nil {
			return connect.Errorf(connect.CodeInvalidArgument, "%s has no option %q for model %q", agent.Title, id, next.Model)
		}
		if !allows(o, v) {
			return connect.Errorf(connect.CodeInvalidArgument, "option %q has no value %q", id, v)
		}
	}
	return nil
}

// effective completes the settings with the default of every option the
// model and the agent have, as drivers expect them.
func effective(agent *nodev1.Agent, s driver.Settings) driver.Settings {
	options := make(map[string]string)
	for _, o := range optionsOf(agent, s.Model) {
		options[o.Id] = o.DefaultValue
	}
	maps.Copy(options, s.Options)
	s.Options = options
	return s
}

// prune keeps the options the model has too, with a value it allows, as
// a session switching to it does.
func prune(agent *nodev1.Agent, model string, options map[string]string) map[string]string {
	if len(agent.Models) == 0 {
		return options
	}
	defined := optionsOf(agent, model)
	kept := make(map[string]string)
	for id, v := range options {
		if o := find(defined, id); o != nil && allows(o, v) {
			kept[id] = v
		}
	}
	return kept
}

// optionsOf returns the options of the model and those of the agent.
func optionsOf(agent *nodev1.Agent, model string) []*nodev1.AgentOption {
	return slices.Concat(find(agent.Models, model).GetOptions(), agent.Options)
}

func allows(o *nodev1.AgentOption, v string) bool {
	if len(o.Choices) == 0 {
		return v == "true" || v == "false"
	}
	return find(o.Choices, v) != nil
}

// find returns the element of list with the id, or nil.
func find[T interface{ GetId() string }](list []T, id string) T {
	var none T
	for _, v := range list {
		if v.GetId() == id {
			return v
		}
	}
	return none
}

func hasID[T any](list []T, id string, idOf func(T) string) bool {
	for _, v := range list {
		if idOf(v) == id {
			return true
		}
	}
	return false
}

const titleRunes = 48

// titleFrom names a session after the first line of its first message, or its
// first attachment when the message carries no text.
func titleFrom(text string, attachments []driver.Attachment) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if line == "" && len(attachments) > 0 {
		line = attachments[0].Name
	}
	if line == "" {
		return "新会话"
	}
	if utf8.RuneCountInString(line) <= titleRunes {
		return line
	}
	return string([]rune(line)[:titleRunes]) + "…"
}

func idOf(name string) string {
	id, _ := ids.ID("sessions", name)
	return id
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

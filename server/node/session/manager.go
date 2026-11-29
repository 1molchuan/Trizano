// Package session runs a node's agent conversations. Each session is an
// actor: one goroutine owns its state, its timeline and its agent process.
package session

import (
	"context"
	"log/slog"
	"strings"
	"sync"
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

type Manager struct {
	store      *store.Store
	publish    func(*nodev1.Event)
	workspaces Workspaces
	drivers    map[string]driver.Driver
	order      []string

	mu       sync.Mutex
	agents   map[string]*nodev1.Agent
	sessions map[string]*Session
	// learned holds the models and modes agents reported in conversations,
	// for agents that only tell them per conversation.
	learned map[string]catalog
}

type catalog struct {
	models []*nodev1.AgentModel
	modes  []*nodev1.AgentMode
}

// NewManager loads the stored sessions. publish receives every change;
// order lists the drivers by agent id in the order agents are presented.
func NewManager(ctx context.Context, st *store.Store, publish func(*nodev1.Event), ws Workspaces, drivers map[string]driver.Driver, order []string) (*Manager, error) {
	m := &Manager{
		store:      st,
		publish:    publish,
		workspaces: ws,
		drivers:    drivers,
		order:      order,
		sessions:   make(map[string]*Session),
		learned:    make(map[string]catalog),
	}
	m.RefreshAgents(ctx)
	stored, err := st.Sessions()
	if err != nil {
		return nil, err
	}
	for _, s := range stored {
		items, err := st.Items(idOf(s.Session.Name))
		if err != nil {
			return nil, err
		}
		sess := newSession(m, s.Session, s.Handle, items)
		sess.recover()
		m.sessions[sess.id] = sess
		go sess.run()
	}
	return m, nil
}

// RefreshAgents probes every driver's CLI and returns the agents in order.
func (m *Manager) RefreshAgents(ctx context.Context) []*nodev1.Agent {
	probed := make([]*nodev1.Agent, len(m.order))
	var wg sync.WaitGroup
	for i, id := range m.order {
		wg.Go(func() { probed[i] = m.drivers[id].Agent(ctx) })
	}
	wg.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.agents = make(map[string]*nodev1.Agent, len(probed))
	for _, a := range probed {
		if known, ok := m.learned[a.Id]; ok && len(a.Models) == 0 && len(a.Modes) == 0 {
			a.Models, a.Modes = known.models, known.modes
		}
		m.agents[a.Id] = a
	}
	return probed
}

// learn records the models and modes an agent offered in a conversation.
func (m *Manager) learn(agentID string, models []*nodev1.AgentModel, modes []*nodev1.AgentMode) {
	if len(models) == 0 && len(modes) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.learned[agentID] = catalog{models: models, modes: modes}
	a, ok := m.agents[agentID]
	if !ok || (proto.Equal(&nodev1.Agent{Models: a.Models, Modes: a.Modes}, &nodev1.Agent{Models: models, Modes: modes})) {
		return
	}
	// Agents in the map may be read by a response being sent; replace, not change.
	updated := proto.Clone(a).(*nodev1.Agent)
	updated.Models, updated.Modes = models, modes
	m.agents[agentID] = updated
	list := make([]*nodev1.Agent, 0, len(m.order))
	for _, id := range m.order {
		list = append(list, m.agents[id])
	}
	m.publish(&nodev1.Event{Kind: &nodev1.Event_Agents{Agents: &nodev1.AgentsChanged{Agents: list}}})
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
	return agent, m.drivers[id].Interactive(), nil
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

func (m *Manager) List() []*nodev1.Session {
	m.mu.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()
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
	model, mode := firstNonEmpty(req.Model, agent.DefaultModel), firstNonEmpty(req.Mode, agent.DefaultMode)
	if err := validate(agent, model, mode); err != nil {
		return nil, err
	}
	now := timestamppb.Now()
	data := &nodev1.Session{
		Name:       ids.Name("sessions", ids.New()),
		Workspace:  req.Workspace,
		Agent:      agent.Id,
		Model:      model,
		Mode:       mode,
		Title:      titleFrom(req.Text),
		State:      nodev1.SessionState_SESSION_STATE_IDLE,
		CreateTime: now,
		UpdateTime: now,
	}
	s := newSession(m, data, "", nil)
	if err := m.store.PutSession(s.id, data, ""); err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.sessions[s.id] = s
	m.mu.Unlock()
	go s.run()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{Session: proto.Clone(data).(*nodev1.Session)}}})
	if req.Text != "" {
		if err := s.Send(ctx, req.Text); err != nil {
			return nil, err
		}
	}
	return s.snapshot(), nil
}

func (m *Manager) Delete(ctx context.Context, name string) error {
	s, err := m.Get(name)
	if err != nil {
		return err
	}
	s.stop()
	if err := m.store.DeleteSession(s.id); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.sessions, s.id)
	m.mu.Unlock()
	m.publish(&nodev1.Event{Kind: &nodev1.Event_SessionRemoved{SessionRemoved: &nodev1.SessionRemoved{Name: name}}})
	return nil
}

// Close stops every session's agent process.
func (m *Manager) Close() {
	m.mu.Lock()
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, s := range sessions {
		wg.Go(s.stop)
	}
	wg.Wait()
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

// validate checks a model and mode against what the agent is known to offer.
// Empty means the agent's own default, and an agent that has not told its
// choices yet accepts any.
func validate(agent *nodev1.Agent, model, mode string) error {
	if model != "" && len(agent.Models) > 0 && !hasID(agent.Models, model, (*nodev1.AgentModel).GetId) {
		return connect.Errorf(connect.CodeInvalidArgument, "%s has no model %q", agent.Title, model)
	}
	if mode != "" && len(agent.Modes) > 0 && !hasID(agent.Modes, mode, (*nodev1.AgentMode).GetId) {
		return connect.Errorf(connect.CodeInvalidArgument, "%s has no mode %q", agent.Title, mode)
	}
	return nil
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

// titleFrom names a session after the first line of its first message.
func titleFrom(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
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

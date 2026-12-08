package discussion

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/agentoptions"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// previewWait is how long the room's setup waits after the last change
// before it asks the node for the flow preview (PREVIEW_DEBOUNCE_MS).
const previewWait = 400 * time.Millisecond

// Hooks are what the setup asks of the packages it does not import: the IDE.
type Hooks struct {
	// EditMode opens a file of the workspace in the IDE, at a line (0 for
	// none), with the mode shown there.
	EditMode func(node, workspace, file string, line int, mode string)
	// AuthorMode opens the IDE with the prompt written in the agent's new
	// session, and file, "" for none, open.
	AuthorMode func(node, workspace, prompt, file string)
}

// Env is where the setup reads the page it is on.
type Env struct {
	// Active says the discussion room is the kind chosen: the modes are
	// loaded only while it is.
	Active func() bool
	// Node is the machine chosen, nil for none; Workspace the workspace's
	// name, "" for none.
	Node      func() *state.Node
	Workspace func() string
	// Mode is the mode the route asked for, "" for the first.
	Mode string
}

// part is a participant of the room being set up; its fields are signals
// so that an edit remakes nothing but what shows it.
type part struct {
	id                       string
	name, agent, model, role *ui.Signal[string]
	options                  *ui.Signal[map[string]string]
}

// live is the room being set up for a mode.
type live struct {
	preset      string
	maxRounds   *ui.Signal[int32]
	chair       *ui.Signal[string]
	checkpoints *ui.Signal[bool]
	parts       *ui.Signal[[]*part]
}

// preview is the flow preview: the graph, why there is none, or that it is
// being made.
type preview struct {
	graph   *nodev1.DiscussionGraph
	err     string
	loading bool
}

// Room is the setup of a discussion room on the new session page
// (DiscussionSetup and what NewSession.tsx keeps for it): the modes the
// workspace has, the one chosen and the room set up for it.
type Room struct {
	m     *state.App
	act   state.Actions
	c     *ui.Context
	scope state.Scope
	hooks Hooks
	env   Env
	rv    *review.Reviews
	panes *layout.Panes

	modes   *ui.Signal[[]*nodev1.DiscussionModeInfo]
	version *ui.Signal[int]
	loading *ui.Signal[bool]
	reload  *ui.Signal[int]
	chosen  *ui.Signal[string]
	// selected is the mode chosen, the first valid one if the choice is not.
	selected *ui.Memo[*nodev1.DiscussionMode]
	title    *ui.Signal[string]
	draft    *ui.Signal[*live]
	preview  *ui.Signal[preview]
	// create is the dialog of a new mode, open while it is not nil.
	create *ui.Signal[*createRequest]
	// loaded is the machine and workspace the modes listed are of.
	loaded string
}

// NewRoom makes the setup of a room on the page env describes. Call it
// while the page's view is made.
func NewRoom(m *state.App, act state.Actions, env Env, hooks Hooks) *Room {
	r := &Room{
		m: m, act: act, c: ui.Current(), scope: act.Scope(), hooks: hooks, env: env, rv: review.For(m, act), panes: panes.Use(),
		modes: ui.NewSignalFunc[[]*nodev1.DiscussionModeInfo](nil, nil), version: ui.NewSignal(0), loading: ui.NewSignal(false), reload: ui.NewSignal(0),
		chosen: ui.NewSignal(env.Mode), title: ui.NewSignal(""), draft: ui.NewSignalFunc[*live](nil, nil),
		preview: ui.NewSignal(preview{}), create: ui.NewSignalFunc[*createRequest](nil, nil),
	}
	r.selected = ui.NewMemo(func() *nodev1.DiscussionMode {
		valid := r.valid()
		if i := slices.IndexFunc(valid, func(m *nodev1.DiscussionMode) bool { return m.GetId() == r.chosen.Get() }); i >= 0 {
			return valid[i]
		}
		if len(valid) > 0 {
			return valid[0]
		}
		return nil
	})
	r.watchModes()
	r.watchDraft()
	r.watchPreview()
	return r
}

// valid are the modes whose manifests parse.
func (r *Room) valid() []*nodev1.DiscussionMode {
	var out []*nodev1.DiscussionMode
	for _, info := range r.modes.Get() {
		if info.GetError() == "" && info.GetMode() != nil {
			out = append(out, info.GetMode())
		}
	}
	return out
}

func (r *Room) nodeID() string {
	if n := r.env.Node(); n != nil {
		return n.ID
	}
	return ""
}

// agents are the machine's agents.
func (r *Room) agents() []*nodev1.Agent {
	if n := r.env.Node(); n != nil {
		return n.Agents.Get()
	}
	return nil
}

// target is the machine and workspace the page is on, read where nothing
// follows them: in a handler or the apply of a watch.
func (r *Room) target() (node, workspace string) {
	return ui.Untrack(r.nodeID), ui.Untrack(r.env.Workspace)
}

func (r *Room) fail(title string, err error) {
	toast.Show(r.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
}

// watchModes lists the workspace's modes while the room is the kind chosen,
// again as the window is back (a script edited in the IDE) and as asked.
func (r *Room) watchModes() {
	type target struct {
		active    bool
		node, ws  string
		reloadSeq int
	}
	var cancel func()
	ui.Watch(func() target { return target{r.env.Active(), r.nodeID(), r.env.Workspace(), r.reload.Get()} }, func(t, _ target) {
		if !t.active {
			return
		}
		if t.node == "" || t.ws == "" {
			r.loaded = ""
			r.modes.Set(nil)
			r.draft.Set(nil)
			return
		}
		at := t.node + "/" + t.ws
		switched := r.loaded != at
		r.loaded = at
		if switched {
			r.modes.Set(nil)
			r.draft.Set(nil)
		}
		r.loading.Set(true)
		if cancel != nil {
			cancel()
		}
		var res *nodev1.ListDiscussionModesResponse
		cancel = r.scope.Do(func(ctx context.Context) (err error) {
			res, err = r.act.Node(t.node).Sessions.ListDiscussionModes(ctx, &nodev1.ListDiscussionModesRequest{Workspace: t.ws})
			return err
		}, func(err error) {
			r.loading.Set(false)
			if err != nil {
				r.fail("无法加载讨论模式", err)
				if switched {
					r.modes.Set(nil)
					r.draft.Set(nil)
				}
				return
			}
			r.modes.Set(res.GetModes())
			r.version.Set(r.version.Peek() + 1)
		})
	})
	active, first := r.c.WindowActive(), true
	ui.Watch(active.Get, func(on, _ bool) {
		if node, ws := r.target(); !first && on && ui.Untrack(r.env.Active) && node != "" && ws != "" {
			r.reload.Set(r.reload.Peek() + 1)
		}
		first = false
	})
}

// watchDraft keeps the room set up for the mode chosen: a draft that still
// fits it (its mode, two participants, agents that are there, roles it has)
// stays as the person made it, any other starts over from the mode's
// defaults, with the title kept.
func (r *Room) watchDraft() {
	type basis struct {
		mode    *nodev1.DiscussionMode
		node    string
		enabled string
	}
	ui.Watch(func() basis {
		var ids []string
		for _, a := range Enabled(r.agents()) {
			ids = append(ids, a.GetId())
		}
		return basis{r.selected.Get(), r.nodeID(), strings.Join(ids, ",")}
	}, func(b, _ basis) {
		if b.mode == nil {
			r.draft.Set(nil)
			return
		}
		if b.mode.GetId() != r.chosen.Peek() {
			r.chosen.Set(b.mode.GetId())
		}
		if r.fits(b.mode) {
			return
		}
		r.install(DefaultFor(b.mode, ui.Untrack(r.agents)))
	})
}

// fits says the draft is still a room of the mode, for the agents there are.
func (r *Room) fits(m *nodev1.DiscussionMode) bool {
	d := r.draft.Peek()
	if d == nil || d.preset != m.GetId() {
		return false
	}
	enabled := Enabled(ui.Untrack(r.agents))
	ps := d.parts.Peek()
	return len(ps) >= 2 && !slices.ContainsFunc(ps, func(p *part) bool {
		return p.agent.Peek() == "" || !slices.ContainsFunc(enabled, func(a *nodev1.Agent) bool { return a.GetId() == p.agent.Peek() }) ||
			!slices.ContainsFunc(m.GetRoles(), func(role *nodev1.DiscussionRole) bool { return role.GetId() == p.role.Peek() })
	})
}

// install sets the room up as d says; the title stays.
func (r *Room) install(d *Draft) {
	var ps []*part
	for _, p := range d.Participants {
		ps = append(ps, &part{
			id: p.ID, name: ui.NewSignal(p.Name), agent: ui.NewSignal(p.Agent), model: ui.NewSignal(p.Model), role: ui.NewSignal(p.Role),
			options: ui.NewSignalFunc(p.Options, nil),
		})
	}
	r.draft.Set(&live{
		preset: d.Preset, maxRounds: ui.NewSignal(d.MaxRounds), chair: ui.NewSignal(d.ChairID), checkpoints: ui.NewSignal(d.HumanCheckpoints),
		parts: ui.NewSignalFunc(ps, nil),
	})
}

// Draft is the room as it is set up now, nil while there is none. It reads
// the signals it is made of.
func (r *Room) Draft() *Draft {
	l := r.draft.Get()
	if l == nil {
		return nil
	}
	d := &Draft{Preset: l.preset, Title: r.title.Get(), MaxRounds: l.maxRounds.Get(), ChairID: l.chair.Get(), HumanCheckpoints: l.checkpoints.Get()}
	for _, p := range l.parts.Get() {
		d.Participants = append(d.Participants, Participant{ID: p.id, Name: p.name.Get(), Agent: p.agent.Get(), Model: p.model.Get(), Role: p.role.Get(), Options: p.options.Get()})
	}
	return d
}

// Error is why the room cannot be made: the modes still loading or none, or
// what the participants lack; "" when it can.
func (r *Room) Error() string {
	d, m := r.Draft(), r.selected.Get()
	if m == nil || d == nil {
		if r.loading.Get() {
			return "正在加载讨论模式…"
		}
		return "没有可用的讨论模式"
	}
	return Validate(m, d.Participants)
}

// Ready says the room can be made: a machine, a workspace, a mode and
// participants that fit it.
func (r *Room) Ready() bool {
	return r.env.Node() != nil && r.env.Workspace() != "" && r.selected.Get() != nil && r.Draft() != nil && r.Error() == ""
}

// Hint is what the empty input says: why the room cannot be made, or what
// to write.
func (r *Room) Hint() string {
	if err := r.Error(); err != "" {
		return err
	}
	return "输入讨论议题，发起「" + r.selected.Get().GetTitle() + "」…"
}

// Summary is the footer's capsule: the mode, its participants, whether they
// may write, and the rounds.
func (r *Room) Summary() string {
	m, d := r.selected.Get(), r.Draft()
	if m == nil || d == nil {
		return ""
	}
	access := "只读"
	if Writable(m) {
		access = "可写（独立分支）"
	}
	return fmt.Sprintf("%s · %d 位 · %s · 最多 %d 轮", m.GetTitle(), len(d.Participants), access, d.MaxRounds)
}

// Request is what makes the room: the title and the configuration of
// CreateSession. Call it where the signals are read untracked.
func (r *Room) Request() (title string, cfg *nodev1.DiscussionConfig) {
	d := ui.Untrack(r.Draft)
	return strings.TrimSpace(d.Title), d.Config()
}

// watchPreview asks the node for the flow of the room set up, a moment after
// the last change, keeping the graph before while the next is made.
func (r *Room) watchPreview() {
	key := ui.NewMemo(func() string {
		node, ws := r.nodeID(), r.env.Workspace()
		d := r.Draft()
		if node == "" || ws == "" || d == nil {
			return ""
		}
		b, _ := proto.MarshalOptions{Deterministic: true}.Marshal(d.Config())
		return fmt.Sprintf("%s\x00%s\x00%d\x00%x", node, ws, r.version.Get(), b)
	})
	// A machine or workspace other than the preview's own leaves no preview.
	ui.Watch(func() [2]string { return [2]string{r.nodeID(), r.env.Workspace()} }, func(_, _ [2]string) { r.preview.Set(preview{}) })
	var stop func()
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
	ui.Watch(key.Get, func(k, _ string) {
		if stop != nil {
			stop()
			stop = nil
		}
		if k == "" {
			r.preview.Set(preview{})
			return
		}
		node, ws := r.target()
		cfg := ui.Untrack(r.Draft).Config()
		r.preview.Set(preview{graph: r.preview.Peek().graph, loading: true})
		var cancel func()
		after := r.c.After(previewWait, func() {
			var res *nodev1.PreviewDiscussionResponse
			cancel = r.scope.Do(func(ctx context.Context) (err error) {
				res, err = r.act.Node(node).Sessions.PreviewDiscussion(ctx, &nodev1.PreviewDiscussionRequest{Workspace: ws, Discussion: cfg})
				return err
			}, func(err error) {
				if err != nil {
					r.preview.Set(preview{graph: r.preview.Peek().graph, err: toast.Message(err)})
					return
				}
				r.preview.Set(preview{graph: res.GetGraph()})
			})
		})
		stop = func() {
			after()
			if cancel != nil {
				cancel()
			}
		}
	})
}

// Choose switches to a mode: the room starts over from its defaults, the
// title kept.
func (r *Room) Choose(m *nodev1.DiscussionMode) {
	r.chosen.Set(m.GetId())
	r.install(DefaultFor(m, ui.Untrack(r.agents)))
}

// Reload lists the workspace's modes again.
func (r *Room) Reload() { r.reload.Set(r.reload.Peek() + 1) }

// agentOf is the machine's agent of the id, nil for none.
func agentOf(agents []*nodev1.Agent, id string) *nodev1.Agent {
	if i := slices.IndexFunc(agents, func(a *nodev1.Agent) bool { return a.GetId() == id }); i >= 0 {
		return agents[i]
	}
	return nil
}

// settingsOf are the node's settings of an agent: what it is delegated with.
func (r *Room) settingsOf(agent string) *nodev1.AgentSettings {
	n := r.env.Node()
	if n == nil {
		return nil
	}
	return n.Settings.Get().GetAgents()[agent]
}

// modelOf is the model a participant runs, as its options are those of.
func (r *Room) modelOf(p *part) string {
	a := agentOf(r.agents(), p.agent.Get())
	if a == nil {
		return p.model.Get()
	}
	return ModelOf(a, p.model.Get(), r.settingsOf(a.GetId()).GetDelegationModel())
}

// setAgent gives a participant another agent, with its default model and a
// name of its own among the others.
func (r *Room) setAgent(p *part, id string) {
	a := agentOf(Enabled(ui.Untrack(r.agents)), id)
	var others []string
	for _, o := range r.draft.Peek().parts.Peek() {
		if o != p {
			others = append(others, o.name.Peek())
		}
	}
	base := id
	if a.GetTitle() != "" {
		base = a.GetTitle()
	}
	p.agent.Set(id)
	p.model.Set(a.GetDefaultModel())
	p.options.Set(map[string]string{})
	p.name.Set(UniqueName(base, others))
}

// setModel gives a participant another model, with the options it still has.
func (r *Room) setModel(p *part, model string) {
	p.model.Set(model)
	if a := agentOf(ui.Untrack(r.agents), p.agent.Peek()); a != nil {
		p.options.Set(agentoptions.Prune(a, ModelOf(a, model, ui.Untrack(func() string { return r.settingsOf(a.GetId()).GetDelegationModel() })), p.options.Peek()))
	} else {
		p.options.Set(map[string]string{})
	}
}

// setOption sets a participant's option, "" back to the default.
func (r *Room) setOption(p *part, id, v string) {
	next := map[string]string{}
	for k, o := range p.options.Peek() {
		next[k] = o
	}
	if v == "" {
		delete(next, id)
	} else {
		next[id] = v
	}
	p.options.Set(next)
}

// addParticipant adds one after the others, of the next agent in turn and
// the role the mode asks for next.
func (r *Room) addParticipant() {
	d, mode := r.draft.Peek(), r.selected.Peek()
	ps := d.parts.Peek()
	enabled := Enabled(ui.Untrack(r.agents))
	var a *nodev1.Agent
	if len(enabled) > 0 {
		a = enabled[len(ps)%len(enabled)]
	}
	counts := map[string]int{}
	var names []string
	for _, p := range ps {
		counts[p.role.Peek()]++
		names = append(names, p.name.Peek())
	}
	base := fmt.Sprintf("参与者 %d", len(ps)+1)
	if a != nil {
		base = a.GetTitle()
	}
	d.parts.Set(append(slices.Clone(ps), &part{
		id: fmt.Sprintf("p%d", len(ps)+1), name: ui.NewSignal(UniqueName(base, names)), agent: ui.NewSignal(a.GetId()), model: ui.NewSignal(a.GetDefaultModel()),
		role: ui.NewSignal(PickRole(mode.GetRoles(), counts)), options: ui.NewSignalFunc(map[string]string{}, nil),
	}))
}

// removeParticipant takes one out, the chair passing to the first if it was
// the chair.
func (r *Room) removeParticipant(p *part) {
	d := r.draft.Peek()
	ps := d.parts.Peek()
	if len(ps) <= Min(r.selected.Peek()) {
		return
	}
	next := slices.DeleteFunc(slices.Clone(ps), func(o *part) bool { return o == p })
	if d.chair.Peek() == p.id {
		d.chair.Set(next[0].id)
	}
	d.parts.Set(next)
}

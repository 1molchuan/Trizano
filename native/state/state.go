// Package state is the client's model: the signals the views follow, and the
// actions they call.
//
// Everything here belongs to the window's main thread. Views read the signals
// while they are made and in bindings; the code that talks to the hub changes
// them only on the main thread, inside ui.Context.Post, and views put what an
// RPC answered in the done of their Scope's Do. Nothing else holds a copy of
// this state.
//
// Identity is by pointer: one *Node per node id, one *Session per session,
// one *Item per timeline item and one *Named per terminal, browser tab or
// task for as long as each is known, so that a list keyed by pointer keeps
// the rows of what did not come or go. What changes within one of them is a
// signal of its own, and a list of them is set only as its members or their
// order change.
//
// Views make RPCs through the clients of Actions.Hub and Actions.Node, as the
// web client's components do, inside the Do of a Scope. The bidirectional
// streams (TerminalService.AttachTerminal, PreviewService.Dial,
// BrowserService.AttachTab) do not go through those clients: the hub serves
// each as a WebSocket at its procedure's path under /nodes/{node}/, one
// protobuf message a frame (web/src/components/panes/terminal/socket.ts), and
// they will come from an action of their own that dials it.
package state

import (
	"context"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/client"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// StreamState is the state of the event stream to the hub.
type StreamState int

const (
	Connecting StreamState = iota
	Live
	Reconnecting
)

// SessionKey names a session across nodes: the node's id and the last segment
// of the session's resource name. The zero value is no session.
type SessionKey struct {
	Node    string
	Session string
}

// KeyOf is the key of a node's session of the resource name.
func KeyOf(node, name string) SessionKey {
	return SessionKey{Node: node, Session: strings.TrimPrefix(name, "sessions/")}
}

// App is the whole model of one window.
type App struct {
	Stream *ui.Signal[StreamState]
	// Nodes in display order.
	Nodes *ui.Signal[[]*Node]
	// Failure is the last error of an action or of the stream, for the shell to
	// show. Every Report wakes its readers, the same error twice too.
	Failure *ui.Signal[error]
	// Epoch counts the Resets. What was asked before one goes nowhere, and
	// what keeps state of its own about the hub beyond the model watches it
	// to drop that.
	Epoch *ui.Signal[int]

	// SignedIn turns false as the hub refuses a call for want of a sign-in
	// (Unauthenticated), through any client of Actions, which also stops
	// following the hub and resets the model: the shell then goes back to
	// signing in. A model is made, and reset, for a hub signed in to.
	SignedIn *ui.Signal[bool]
	// Me is the device signed in (AuthService.Me), nil until the entry's
	// first hello loaded it.
	Me *ui.Signal[*hubv1.Device]

	// What follows is the entry's own state: its hello loads it again when
	// the entry cannot replay its events, and the event named keeps it
	// current meanwhile.

	// Pairings are the devices waiting for the owner to let them in
	// (PairingsChanged).
	Pairings *ui.Signal[[]*hubv1.Pairing]
	// NodeEnrollments are the reverse nodes waiting for the owner to approve
	// them (NodeEnrollmentsChanged).
	NodeEnrollments *ui.Signal[[]*hubv1.NodeEnrollment]
	// NotifyChannels are the entry's notification channels
	// (NotifyChannelsChanged).
	NotifyChannels *ui.Signal[[]*hubv1.NotifyChannel]
	// Entries are the reachable entries of the roster, loaded again at every
	// hello of the entry and at every RosterChanged, which also counts
	// RosterRev up for the views of the roster to load what they show again.
	Entries   *ui.Signal[[]*hubv1.Entry]
	RosterRev *ui.Signal[int]
	// HubUpdate is the entry's self-update status, which PutHubUpdate takes
	// (HubUpdateChanged); nil before it is loaded, and while HubTooOld: the
	// entry lacks HubService.
	HubUpdate *ui.Signal[*hubv1.HubUpdate]
	HubTooOld *ui.Signal[bool]
	// UpgradingTo is the version this window asked the entry to upgrade to,
	// which the view that asked sets as UpgradeHub returns, until
	// PutHubUpdate sees the entry run it or the upgrade end short of it.
	// Empty for none.
	UpgradingTo *ui.Signal[string]

	timelines map[SessionKey]*Timeline
}

// Node is what the client knows about one node. What it has besides Info
// is loaded as the node says hello and cannot replay its events, and the
// node's events keep it current meanwhile.
type Node struct {
	ID         string
	Info       *ui.Signal[*hubv1.Node]
	Workspaces *ui.Signal[[]*nodev1.Workspace]
	// Resolved checkout identities live with the node, outside the project list.
	worktrees map[checkout]*nodev1.Workspace
	// Sessions in no particular order; views sort them.
	Sessions *ui.Signal[[]*Session]
	// Agents are replaced whole (AgentsChanged).
	Agents *ui.Signal[[]*nodev1.Agent]
	// Terminals, BrowserTabs and Tasks change as TerminalChanged,
	// BrowserTabChanged and TaskChanged tell, and terminals and tabs go as
	// their removals do. Tasks are those of every session, named under the
	// session's name, and go with the session.
	// Of a session, the node's load brings the tasks that run or ended
	// lately (ListTasksRequest.active_only), and watching its timeline the
	// rest; so the views that show ended tasks watch the session.
	Terminals   *ui.Signal[[]*Terminal]
	BrowserTabs *ui.Signal[[]*BrowserTab]
	Tasks       *ui.Signal[[]*Task]
	// Settings is replaced whole (SettingsChanged); nil until loaded.
	Settings *ui.Signal[*nodev1.NodeSettings]
	// RateLimits are the account rate limits each agent last told, by agent
	// id (RateLimitsChanged).
	RateLimits *ui.Signal[map[string]*nodev1.AgentRateLimits]
	// LoadError is why the node's state could not be loaded as it said hello:
	// the node then shows what it had before, nothing at first, and what its
	// events bring. nil once it is loaded; Actions.RetryNodes loads it again.
	LoadError *ui.Signal[error]
}

// Session is one session of a node. Info is replaced whole as the node tells
// of changes.
type Session struct {
	Key  SessionKey
	Info *ui.Signal[*nodev1.Session]
}

// Named is a terminal, a browser tab or a task of a node's, which the node
// names. Info is replaced whole as the node tells of changes.
type Named[T any] struct {
	Name string
	Info *ui.Signal[T]
}

type (
	Terminal   = Named[*nodev1.Terminal]
	BrowserTab = Named[*nodev1.BrowserTab]
	Task       = Named[*nodev1.Task]
)

// Timeline is the timeline of a session that was opened.
type Timeline struct {
	Key SessionKey
	// Loaded is false until the first view of the session arrives.
	Loaded *ui.Signal[bool]
	// Items in timeline order.
	Items *ui.Signal[[]*Item]
	// Earlier counts the turns before Items that are not loaded.
	Earlier *ui.Signal[int]
	// EarlierChanges sums the file changes of the turns not loaded, as each
	// view of the session tells.
	EarlierChanges *ui.Signal[*nodev1.FileChangeTotals]
	// Commands are the session's slash commands as its agent last told them:
	// with each view of the session, then SessionCommandsChanged. Empty until
	// it told, when views take its agent's (Agent.commands).
	Commands *ui.Signal[[]*nodev1.SlashCommand]
	// Rev is the revision Items reflect. Only the code applying events reads it.
	Rev uint64
}

// Item is one timeline item.
type Item struct {
	ID string
	// Value is the item as last sent whole. Its streamed field (see Text) is as
	// it was then, so views read that field from Text.
	Value *ui.Signal[*nodev1.Item]
	// Text is the field deltas append to: the text of an assistant message or
	// of reasoning, the output of a tool call. Empty for other items.
	Text *ui.Signal[string]
}

// Actions is what views ask for, on the main thread. Every method returns at
// once; the work happens off the main thread and its outcome arrives as
// changes to the signals, or as App.Report.
type Actions interface {
	// Watch tells that a view shows a session's timeline until the view calls
	// release: the first to watch it loads it, and the events keep it
	// current. Of the timelines no view watches, the last released few stay
	// loaded, so that going back to one loads nothing; a timeline watched
	// stays loaded whatever else is opened.
	Watch(key SessionKey) (release func())
	// Watching reports whether a view watches the session's timeline now:
	// the web's timelineShown.
	Watching(key SessionKey) bool
	// LoadEarlier loads the turns before the timeline's first item.
	LoadEarlier(key SessionKey)
	// Send sends a user message; the node queues it while a turn runs.
	Send(key SessionKey, text string)
	// Interrupt stops the running turn.
	Interrupt(key SessionKey)
	// Answer answers the pending prompt item.
	Answer(key SessionKey, item string, answer Answer)
	// Hub returns the clients of the hub's own services, and Node those of a
	// node's, which the hub serves. Both may be called inside a Scope's Do.
	Hub() *HubClients
	Node(id string) *NodeClients
	// Scope returns the scope of the RPCs of the component being made, which
	// ends with it. Call it while a component is made.
	Scope() Scope
	// PutSession takes a session an RPC answered with, unless the model
	// holds a newer copy, as the events' sessions are taken.
	PutSession(node string, s *nodev1.Session)
	// OnNodeEvent calls fn with every event of a node's but its hello, on the
	// main thread, after the model took it, until stop is called: for what
	// keeps state of its own about nodes beyond the model, as caches of
	// item details, reviews, knowledge or scripts.
	OnNodeEvent(fn func(node string, ev *nodev1.Event)) (stop func())
	// OnNodeReloaded calls fn, until stop is called, as the model took a
	// node's whole state again (its hello could not replay what it missed),
	// when what was kept about the node may be stale, and as the node goes
	// from the model (gone).
	OnNodeReloaded(fn func(node string, gone bool)) (stop func())
	// RetryNodes loads again the nodes whose state could not be loaded
	// (Node.LoadError).
	RetryNodes()
}

// Scope makes the RPCs of one component. All of it is called on the main
// thread but fn.
type Scope interface {
	// Do runs fn off the main thread, with a context that ends with the
	// component or with cancel, and then, on the main thread, calls done
	// with fn's error as it is, nil on success; with no done, an error goes
	// to App.Report. done does not run once the component went, cancel was
	// called, or the model was reset. done puts in the model what an answer
	// tells sooner than the events do, as with Actions.PutSession and
	// App.PutHubUpdate. cancel serves to keep the answer of the last call
	// alone.
	Do(fn func(ctx context.Context) error, done func(err error)) (cancel func())
	// Post runs fn on the main thread unless the component went or the model
	// was reset meanwhile: for what a stream that fn reads tells as it goes.
	Post(fn func())
}

// HubClients are the clients of the hub's own services. Their calls sign the
// model out as the hub refuses them for want of a sign-in, and tell an
// Unimplemented as the hub being too old for the call, as the web client's
// interceptors do; so do NodeClients', naming the node and its version.
// What is not a Connect call (uploads, images, reading ranges of large
// files) goes to URL through HTTP, which is signed in as this device.
type HubClients struct {
	URL           string
	HTTP          client.Doer
	Auth          hubv1connect.AuthServiceClient
	Devices       hubv1connect.DeviceServiceClient
	Enrollment    hubv1connect.NodeEnrollmentServiceClient
	Entry         hubv1connect.EntryServiceClient
	Events        hubv1connect.EventServiceClient
	Hub           hubv1connect.HubServiceClient
	Nodes         hubv1connect.NodeServiceClient
	Notify        hubv1connect.NotifyServiceClient
	Orchestration hubv1connect.OrchestrationServiceClient
	Usage         hubv1connect.UsageServiceClient
}

// NodeClients are the clients of one node's services, which the hub serves
// at URL.
type NodeClients struct {
	URL        string
	Agents     nodev1connect.AgentServiceClient
	Browser    nodev1connect.BrowserServiceClient
	Events     nodev1connect.EventServiceClient
	Files      nodev1connect.FileServiceClient
	Format     nodev1connect.FormatServiceClient
	Git        nodev1connect.GitServiceClient
	Knowledge  nodev1connect.KnowledgeServiceClient
	Language   nodev1connect.LanguageServiceClient
	Ports      nodev1connect.PortServiceClient
	Preview    nodev1connect.PreviewServiceClient
	Review     nodev1connect.ReviewServiceClient
	Sessions   nodev1connect.SessionServiceClient
	System     nodev1connect.SystemServiceClient
	Terminals  nodev1connect.TerminalServiceClient
	Usage      nodev1connect.UsageServiceClient
	Workspaces nodev1connect.WorkspaceServiceClient
}

// Answer is the answer to a prompt: the option chosen of an approval or a
// plan, or the choices of each question, and the text typed with either.
type Answer struct {
	Option  string
	Text    string
	Answers []*nodev1.QuestionAnswer
}

// New makes an empty model. Call it on the main thread.
func New() *App {
	return &App{
		Stream:          ui.NewSignal(Connecting),
		Nodes:           ui.NewSignalFunc[[]*Node](nil, nil),
		Failure:         ui.NewSignalFunc[error](nil, nil),
		Epoch:           ui.NewSignal(0),
		SignedIn:        ui.NewSignal(true),
		Me:              ui.NewSignalFunc[*hubv1.Device](nil, nil),
		Pairings:        ui.NewSignalFunc[[]*hubv1.Pairing](nil, nil),
		NodeEnrollments: ui.NewSignalFunc[[]*hubv1.NodeEnrollment](nil, nil),
		NotifyChannels:  ui.NewSignalFunc[[]*hubv1.NotifyChannel](nil, nil),
		Entries:         ui.NewSignalFunc[[]*hubv1.Entry](nil, nil),
		RosterRev:       ui.NewSignal(0),
		HubUpdate:       ui.NewSignalFunc[*hubv1.HubUpdate](nil, nil),
		HubTooOld:       ui.NewSignal(false),
		UpgradingTo:     ui.NewSignal(""),
		timelines:       map[SessionKey]*Timeline{},
	}
}

// Timeline returns the timeline of a session, making an empty one that is not
// loaded the first time.
func (a *App) Timeline(key SessionKey) *Timeline {
	t, ok := a.timelines[key]
	if !ok {
		t = &Timeline{
			Key:            key,
			Loaded:         ui.NewSignal(false),
			Items:          ui.NewSignalFunc[[]*Item](nil, nil),
			Earlier:        ui.NewSignal(0),
			EarlierChanges: ui.NewSignalFunc[*nodev1.FileChangeTotals](nil, nil),
			Commands:       ui.NewSignalFunc[[]*nodev1.SlashCommand](nil, nil),
		}
		a.timelines[key] = t
	}
	return t
}

// Opened returns the timeline of a session that was opened, or nil: unlike
// Timeline it makes none, for what only reads a timeline if there is one.
func (a *App) Opened(key SessionKey) *Timeline { return a.timelines[key] }

// Session returns the session a key names, or nil where the client knows
// none: before its node's sessions arrive, and once it is deleted. It reads
// the signals on its way, so a memo calling it follows them.
func (a *App) Session(key SessionKey) *Session {
	for _, n := range a.Nodes.Get() {
		if n.ID != key.Node {
			continue
		}
		for _, se := range n.Sessions.Get() {
			if se.Key == key {
				return se
			}
		}
	}
	return nil
}

// TaskForTool finds a subagent's task in its owning session. A tool id
// alone can match another session on the same node.
func (a *App) TaskForTool(key SessionKey, tool string) *nodev1.Task {
	prefix := "sessions/" + key.Session + "/tasks/"
	for _, n := range a.Nodes.Get() {
		if n.ID != key.Node {
			continue
		}
		for _, t := range n.Tasks.Get() {
			if strings.HasPrefix(t.Name, prefix) && t.Info.Get().GetToolItem() == tool {
				return t.Info.Get()
			}
		}
	}
	return nil
}

// Report shows an error to the user.
func (a *App) Report(err error) { a.Failure.Set(err) }

// Reset empties the model, as the device signs out or the window turns to
// another hub: it is as New made it, but for Failure, and Epoch counts one
// up. The timelines views hold are unloaded.
func (a *App) Reset() {
	a.Stream.Set(Connecting)
	a.Nodes.Set(nil)
	a.SignedIn.Set(true)
	a.Me.Set(nil)
	a.Pairings.Set(nil)
	a.NodeEnrollments.Set(nil)
	a.NotifyChannels.Set(nil)
	a.Entries.Set(nil)
	a.RosterRev.Set(0)
	a.HubUpdate.Set(nil)
	a.HubTooOld.Set(false)
	a.UpgradingTo.Set("")
	for _, t := range a.timelines {
		t.Unload()
	}
	a.timelines = map[SessionKey]*Timeline{}
	a.Epoch.Set(a.Epoch.Peek() + 1)
}

// Unload empties a timeline that is no longer kept loaded.
func (t *Timeline) Unload() {
	t.Items.Set(nil)
	t.Earlier.Set(0)
	t.EarlierChanges.Set(nil)
	t.Commands.Set(nil)
	t.Loaded.Set(false)
}

// PutHubUpdate takes the entry's update status, as an event, a reload or an
// RPC told it, and ends UpgradingTo as the entry runs that version, or as
// the upgrade stopped short of it: it failed, or the entry was loaded again
// (reloaded, as after a restart) with no upgrade running.
func (a *App) PutHubUpdate(u *hubv1.HubUpdate, reloaded bool) {
	if to := a.UpgradingTo.Peek(); to != "" && (u.GetCurrentVersion() == to || !u.GetUpgrading() && (u.GetUpgradeError() != "" || reloaded)) {
		a.UpgradingTo.Set("")
	}
	a.HubUpdate.Set(u)
	a.HubTooOld.Set(false)
}

// NewNode makes a node with nothing in it.
func NewNode(id string, info *hubv1.Node) *Node {
	return &Node{
		ID:          id,
		Info:        ui.NewSignalFunc(info, nil),
		worktrees:   make(map[checkout]*nodev1.Workspace),
		Workspaces:  ui.NewSignalFunc[[]*nodev1.Workspace](nil, nil),
		Sessions:    ui.NewSignalFunc[[]*Session](nil, nil),
		Agents:      ui.NewSignalFunc[[]*nodev1.Agent](nil, nil),
		Terminals:   ui.NewSignalFunc[[]*Terminal](nil, nil),
		BrowserTabs: ui.NewSignalFunc[[]*BrowserTab](nil, nil),
		Tasks:       ui.NewSignalFunc[[]*Task](nil, nil),
		Settings:    ui.NewSignalFunc[*nodev1.NodeSettings](nil, nil),
		RateLimits:  ui.NewSignalFunc(map[string]*nodev1.AgentRateLimits{}, nil),
		LoadError:   ui.NewSignalFunc[error](nil, nil),
	}
}

type checkout struct{ project, path string }

// Directory returns the directory known for a project and its optional worktree.
// An unresolved worktree has no file models to refresh.
func (n *Node) Directory(project, path string) *nodev1.Workspace {
	if path != "" {
		return n.worktrees[checkout{project, path}]
	}
	for _, w := range n.Workspaces.Get() {
		if w.GetName() == project {
			return w
		}
	}
	return nil
}

// Workspace looks up a file resource, including resolved worktrees.
func (n *Node) Workspace(name string) *nodev1.Workspace {
	for _, ws := range n.worktrees {
		if ws.GetName() == name {
			return ws
		}
	}
	return n.Directory(name, "")
}

// ResolveWorktree asks the node to validate the checkout on each entry.
// The cache serves events and jumps, never authorization to open a directory.
func (n *Node) ResolveWorktree(act Actions, scope Scope, project, path string, done func(*nodev1.Workspace, error)) {
	var res *nodev1.ResolveWorktreeResponse
	scope.Do(func(ctx context.Context) (err error) {
		res, err = act.Node(n.ID).Workspaces.ResolveWorktree(ctx, &nodev1.ResolveWorktreeRequest{Workspace: project, WorktreePath: path})
		return err
	}, func(err error) {
		if err != nil {
			delete(n.worktrees, checkout{project, path})
			done(nil, err)
			return
		}
		n.worktrees[checkout{project, path}] = res.GetWorkspace()
		done(res.GetWorkspace(), nil)
	})
}

// PutSession takes a session the node sent, in an event or in an answer
// (Actions.PutSession), unless the model holds a newer copy: sessions are
// replaced whole.
func (n *Node) PutSession(info *nodev1.Session) {
	key := KeyOf(n.ID, info.GetName())
	for _, s := range n.Sessions.Peek() {
		if s.Key == key {
			if info.GetUpdateTime().AsTime().Compare(s.Info.Peek().GetUpdateTime().AsTime()) >= 0 {
				// A node predating side chats cannot echo a locally recovered link.
				if host := s.Info.Peek().GetSideSessionOf(); host != "" && info.GetSideSessionOf() == "" && info.GetArchiveTime() == nil {
					info = proto.Clone(info).(*nodev1.Session)
					info.SideSessionOf = host
				}
				s.Info.Set(info)
			}
			return
		}
	}
	n.Sessions.Set(append(slices.Clip(n.Sessions.Peek()), NewSession(key, info)))
}

// NewSession makes a session from what the node sent.
func NewSession(key SessionKey, info *nodev1.Session) *Session {
	return &Session{Key: key, Info: ui.NewSignalFunc(info, nil)}
}

// NewNamed makes a terminal, a browser tab or a task from what the node sent.
func NewNamed[T interface{ GetName() string }](info T) *Named[T] {
	return &Named[T]{Name: info.GetName(), Info: ui.NewSignalFunc(info, nil)}
}

// NewItem makes an item from what the node sent.
func NewItem(it *nodev1.Item) *Item {
	return &Item{ID: it.GetId(), Value: ui.NewSignalFunc(it, nil), Text: ui.NewSignal(StreamedText(it))}
}

// StreamedText returns the field of an item that deltas append to.
func StreamedText(it *nodev1.Item) string {
	switch b := it.GetBody().(type) {
	case *nodev1.Item_Text:
		return b.Text.GetText()
	case *nodev1.Item_Reasoning:
		return b.Reasoning.GetText()
	case *nodev1.Item_Tool:
		return b.Tool.GetOutput()
	}
	return ""
}

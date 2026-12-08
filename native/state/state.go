// Package state is the client's model: the signals the views follow, and the
// actions they call.
//
// Everything here belongs to the window's main thread. Views read the signals
// while they are made and in bindings; the code that talks to the hub changes
// them only inside ui.Context.Post. Nothing else holds a copy of this state.
//
// Identity is by pointer: one *Node per node id, one *Session per session and
// one *Item per timeline item for as long as each is known, so that a list
// keyed by pointer keeps the rows of what did not come or go. What changes
// within one of them is a signal of its own.
package state

import (
	"github.com/egoist/mygo/ui"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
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

// App is the whole model of one window.
type App struct {
	Stream *ui.Signal[StreamState]
	// Nodes in display order.
	Nodes *ui.Signal[[]*Node]
	// Open is the session the window shows. Views change it through
	// Actions.Open, which also loads the timeline.
	Open *ui.Signal[SessionKey]
	// Failure is the last error of an action or of the stream, for the shell to
	// show. Every Report wakes its readers, the same error twice too.
	Failure *ui.Signal[error]

	timelines map[SessionKey]*Timeline
}

// Node is what the client knows about one node.
type Node struct {
	ID         string
	Info       *ui.Signal[*hubv1.Node]
	Workspaces *ui.Signal[[]*nodev1.Workspace]
	// Sessions in no particular order; views sort them.
	Sessions *ui.Signal[[]*Session]
}

// Session is one session of a node. Info is replaced whole as the node tells
// of changes.
type Session struct {
	Key  SessionKey
	Info *ui.Signal[*nodev1.Session]
}

// Timeline is the timeline of a session that was opened.
type Timeline struct {
	Key SessionKey
	// Loaded is false until the first view of the session arrives.
	Loaded *ui.Signal[bool]
	// Items in timeline order.
	Items *ui.Signal[[]*Item]
	// Earlier counts the turns before Items that are not loaded.
	Earlier *ui.Signal[int]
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

// Actions is what views ask for. Every method returns at once; the work
// happens off the main thread and its outcome arrives as changes to the
// signals, or as App.Report.
type Actions interface {
	// Open shows a session: it sets App.Open and loads the session's timeline
	// if it is not loaded.
	Open(key SessionKey)
	// LoadEarlier loads the turns before the timeline's first item.
	LoadEarlier(key SessionKey)
	// Send sends a user message; the node queues it while a turn runs.
	Send(key SessionKey, text string)
	// Interrupt stops the running turn.
	Interrupt(key SessionKey)
	// Answer answers the pending prompt item.
	Answer(key SessionKey, item string, answer Answer)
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
		Stream:    ui.NewSignal(Connecting),
		Nodes:     ui.NewSignalFunc[[]*Node](nil, nil),
		Open:      ui.NewSignal(SessionKey{}),
		Failure:   ui.NewSignalFunc[error](nil, nil),
		timelines: map[SessionKey]*Timeline{},
	}
}

// Timeline returns the timeline of a session, making an empty one that is not
// loaded the first time.
func (a *App) Timeline(key SessionKey) *Timeline {
	t, ok := a.timelines[key]
	if !ok {
		t = &Timeline{
			Key:     key,
			Loaded:  ui.NewSignal(false),
			Items:   ui.NewSignalFunc[[]*Item](nil, nil),
			Earlier: ui.NewSignal(0),
		}
		a.timelines[key] = t
	}
	return t
}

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

// Report shows an error to the user.
func (a *App) Report(err error) { a.Failure.Set(err) }

// NewNode makes a node with nothing in it.
func NewNode(id string, info *hubv1.Node) *Node {
	return &Node{
		ID:         id,
		Info:       ui.NewSignalFunc(info, nil),
		Workspaces: ui.NewSignalFunc[[]*nodev1.Workspace](nil, nil),
		Sessions:   ui.NewSignalFunc[[]*Session](nil, nil),
	}
}

// NewSession makes a session from what the node sent.
func NewSession(key SessionKey, info *nodev1.Session) *Session {
	return &Session{Key: key, Info: ui.NewSignalFunc(info, nil)}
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

// Package live keeps a model in step with a hub: it follows the hub's event
// stream, loads what views watch, and sends what they ask for.
//
// This is the client of web/src/state/sync.ts and timeline.ts, of the
// interceptors of web/src/rpc/client.ts, and of the Android app's
// state/Store, for MyGo: goroutines only talk to the hub, and what they get
// changes the model on the main thread, in order.
package live

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// live is the Actions of one view, and what the main thread knows of the
// hub beyond the model.
type live struct {
	// again asks the follower to watch anew (RetryNodes).
	again chan struct{}
	m     *state.App
	hub   *client.Hub
	// clients are the clients of the hub's own services.
	clients *state.HubClients
	c       *ui.Context
	// ctx ends with the view.
	ctx context.Context
	// stopFollowing ends the follower, as the hub refuses this device.
	stopFollowing context.CancelFunc

	mu sync.Mutex
	// queue is what goroutines posted that the main thread has yet to run.
	queue []func()

	// The rest belongs to the main thread.

	// opened are the loaded timelines, which events keep current.
	opened map[state.SessionKey]*state.Timeline
	// fetching are the timelines being loaded.
	fetching map[state.SessionKey]*fetch
	// watched counts the views that watch each timeline.
	watched map[state.SessionKey]int
	// released are the timelines no view watches that stay loaded, the
	// last released last.
	released []state.SessionKey
	// tasksOf are the sessions whose tasks the model holds all of: a node
	// loads those that run or ended lately, and the rest of a session's load
	// once, with its timeline.
	tasksOf map[state.SessionKey]bool
	// nodeEvents and nodeReloads are the hooks of OnNodeEvent and
	// OnNodeReloaded.
	nodeEvents  []*func(string, *nodev1.Event)
	nodeReloads []*func(string, bool)
}

// keptTimelines is how many timelines no view watches stay loaded: going
// back and forth between a few sessions loads nothing, and the memory of
// the rest returns. Watching one again loads its last turns, a few hundred
// kilobytes.
const keptTimelines = 3

// Start follows the hub into m for as long as the view it is called in lasts,
// and returns the actions that reach the hub. Call it while a view is made.
// The model is reset as the view goes, as the window turns to another hub.
func Start(m *state.App, hub *client.Hub) state.Actions {
	ctx, cancel := context.WithCancel(context.Background())
	follow, stop := context.WithCancel(ctx)
	l := &live{
		m: m, hub: hub, c: ui.Current(), ctx: ctx, stopFollowing: stop,
		opened:   map[state.SessionKey]*state.Timeline{},
		fetching: map[state.SessionKey]*fetch{},
		watched:  map[state.SessionKey]int{},
		tasksOf:  map[state.SessionKey]bool{},
		again:    make(chan struct{}, 1),
	}
	ui.OnCleanup(func() {
		cancel()
		m.Reset()
	})
	c := l.connect(hub.BaseURL, "")
	l.clients = &state.HubClients{
		URL:           hub.BaseURL,
		HTTP:          hub.HTTP,
		Auth:          hubv1connect.NewAuthServiceClient(c),
		Devices:       hubv1connect.NewDeviceServiceClient(c),
		Enrollment:    hubv1connect.NewNodeEnrollmentServiceClient(c),
		Entry:         hubv1connect.NewEntryServiceClient(c),
		Events:        hubv1connect.NewEventServiceClient(c),
		Hub:           hubv1connect.NewHubServiceClient(c),
		Nodes:         hubv1connect.NewNodeServiceClient(c),
		Notify:        hubv1connect.NewNotifyServiceClient(c),
		Orchestration: hubv1connect.NewOrchestrationServiceClient(c),
		Usage:         hubv1connect.NewUsageServiceClient(c),
	}
	go newFollower(l, follow).run()
	return l
}

// post runs fn on the main thread after what was posted before it. What is
// posted before the main thread gets to it runs there in one go.
func (l *live) post(fn func()) {
	l.mu.Lock()
	l.queue = append(l.queue, fn)
	first := len(l.queue) == 1
	l.mu.Unlock()
	if first {
		l.c.Post(l.drain)
	}
}

func (l *live) drain() {
	l.mu.Lock()
	q := l.queue
	l.queue = nil
	l.mu.Unlock()
	// What goroutines got after the view went changes nothing.
	if l.ctx.Err() != nil {
		return
	}
	for _, fn := range q {
		fn()
	}
}

// call runs an RPC of the window's off the main thread and reports its
// error.
func (l *live) call(rpc func(ctx context.Context) error) {
	go func() {
		if err := rpc(l.ctx); err != nil {
			l.post(func() { l.m.Report(err) })
		}
	}()
}

// connect is a client of the services at baseURL: the hub's own, or node's
// when it is not "". Its calls go by the interceptors of the web client. It
// takes messages of any size, as the web client does: the transport's
// default of 4 MiB is less than a node's lists come to (the tasks of one
// that ran thousands of them), and the hub is the person's own.
func (l *live) connect(baseURL, node string) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(l.hub.HTTP, baseURL, connecthttp.WithReadMaxBytes(0)), func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			s, err := next(ctx, spec)
			return intercepted{s, l, node}, err
		}
	})
}

// intercepted is a stream whose verdict, which Receive returns, l sees.
type intercepted struct {
	connect.ClientStream
	l    *live
	node string
}

func (s intercepted) Receive(msg any) error { return s.l.seen(s.node, s.ClientStream.Receive(msg)) }

// seen signs the device out as the hub refuses a call for want of a
// sign-in, and turns an Unimplemented of the hub's (node "") or of a node's
// into a hint that it is too old for the call.
func (l *live) seen(node string, err error) error {
	switch connect.CodeOf(err) {
	case connect.CodeUnauthenticated:
		l.post(l.signOut)
	case connect.CodeUnimplemented:
		return connect.NewError(connect.CodeUnimplemented, l.tooOld(node)).WithCause(err)
	}
	return err
}

// signOut stops following the hub and resets the model, as the hub refused
// this device. Of the calls refused together, the first does it.
func (l *live) signOut() {
	if !l.m.SignedIn.Peek() {
		return
	}
	l.stopFollowing()
	for _, f := range l.fetching {
		f.cancel()
	}
	clear(l.fetching)
	clear(l.opened)
	clear(l.watched)
	clear(l.tasksOf)
	l.released = nil
	l.m.Reset()
	l.m.SignedIn.Set(false)
}

// tooOld is the web client's rpcErrorMessage for an Unimplemented of the
// hub's, or of a node's, whose title and version it reads on the main
// thread.
func (l *live) tooOld(node string) string {
	if node == "" {
		return "Hub 版本过旧，还不支持这个功能"
	}
	msg := make(chan string, 1)
	l.post(func() {
		name, version := node, ""
		// The hub may have removed the node meanwhile.
		if n := l.node(node); n != nil {
			name, version = cmp.Or(n.Info.Peek().GetTitle(), node), n.Info.Peek().GetInfo().GetVersion()
		}
		if version == "" {
			msg <- name + " 上的节点版本过旧，还不支持这个功能"
		} else {
			msg <- fmt.Sprintf("%s 上的节点版本过旧（%s），还不支持这个功能", name, version)
		}
	})
	select {
	case m := <-msg:
		return m
	case <-l.ctx.Done():
		// What the call fails with reaches no view now.
		return ""
	}
}

func (l *live) Hub() *state.HubClients { return l.clients }

func (l *live) Node(id string) *state.NodeClients {
	url := l.hub.NodeURL(id)
	c := l.connect(url, id)
	return &state.NodeClients{
		URL:        url,
		Agents:     nodev1connect.NewAgentServiceClient(c),
		Browser:    nodev1connect.NewBrowserServiceClient(c),
		Events:     nodev1connect.NewEventServiceClient(c),
		Files:      nodev1connect.NewFileServiceClient(c),
		Format:     nodev1connect.NewFormatServiceClient(c),
		Git:        nodev1connect.NewGitServiceClient(c),
		Knowledge:  nodev1connect.NewKnowledgeServiceClient(c),
		Language:   nodev1connect.NewLanguageServiceClient(c),
		Ports:      nodev1connect.NewPortServiceClient(c),
		Preview:    nodev1connect.NewPreviewServiceClient(c),
		Review:     nodev1connect.NewReviewServiceClient(c),
		Sessions:   nodev1connect.NewSessionServiceClient(c),
		System:     nodev1connect.NewSystemServiceClient(c),
		Terminals:  nodev1connect.NewTerminalServiceClient(c),
		Usage:      nodev1connect.NewUsageServiceClient(c),
		Workspaces: nodev1connect.NewWorkspaceServiceClient(c),
	}
}

// scope is the Scope of a component: its calls end with it, and their
// answers go nowhere once the model was reset.
type scope struct {
	l     *live
	ctx   context.Context
	epoch int
}

func (l *live) Scope() state.Scope {
	ctx, cancel := context.WithCancel(l.ctx)
	ui.OnCleanup(cancel)
	return &scope{l: l, ctx: ctx, epoch: l.m.Epoch.Peek()}
}

func (s *scope) Do(fn func(ctx context.Context) error, done func(err error)) func() {
	ctx, cancel := context.WithCancel(s.ctx)
	go func() {
		err := fn(ctx)
		s.post(ctx, func() {
			cancel()
			if done != nil {
				done(err)
			} else if err != nil {
				s.l.m.Report(err)
			}
		})
	}()
	return cancel
}

func (s *scope) Post(fn func()) { s.post(s.ctx, fn) }

// post runs fn on the main thread unless ctx ended or the model was reset.
func (s *scope) post(ctx context.Context, fn func()) {
	s.l.c.Post(func() {
		if ctx.Err() == nil && s.l.m.Epoch.Peek() == s.epoch {
			fn()
		}
	})
}

func (l *live) PutSession(node string, s *nodev1.Session) {
	// The hub may have removed the node meanwhile.
	if n := l.node(node); n != nil {
		n.PutSession(s)
	}
}

func (l *live) OnNodeEvent(fn func(node string, ev *nodev1.Event)) func() {
	return hook(&l.nodeEvents, fn)
}

func (l *live) OnNodeReloaded(fn func(node string, gone bool)) func() {
	return hook(&l.nodeReloads, fn)
}

// hook adds fn to hooks, and returns what takes it out. Hooks are called
// from a copy of the list, so that one may take itself out.
func hook[F any](hooks *[]*F, fn F) func() {
	p := &fn
	*hooks = append(*hooks, p)
	return func() { *hooks = slices.DeleteFunc(slices.Clone(*hooks), func(q *F) bool { return q == p }) }
}

func sessionName(key state.SessionKey) string { return "sessions/" + key.Session }

func (l *live) Watch(key state.SessionKey) func() {
	l.watched[key]++
	if l.watched[key] == 1 {
		l.released = slices.DeleteFunc(l.released, func(k state.SessionKey) bool { return k == key })
		if l.opened[key] == nil {
			l.reload(key)
		}
	}
	epoch := l.m.Epoch.Peek()
	return func() {
		// A reset forgot who watched what.
		if l.m.Epoch.Peek() == epoch {
			l.release(key)
		}
	}
}

func (l *live) Watching(key state.SessionKey) bool { return l.watched[key] > 0 }

func (l *live) release(key state.SessionKey) {
	if l.watched[key]--; l.watched[key] > 0 {
		return
	}
	delete(l.watched, key)
	l.released = append(l.released, key)
	if len(l.released) > keptTimelines {
		l.forget(l.released[0])
	}
}

// Trim forgets the loaded timelines no view watches, which the model keeps
// only so that going back to one loads nothing: a window out of sight has no
// one to go back, and watching one again loads it as it was. The window's
// program calls it, through the Trimmer the actions are.
func (l *live) Trim() {
	for _, key := range slices.Clone(l.released) {
		l.forget(key)
	}
}

// Tables tells how many timelines are loaded, being loaded and watched: as
// many as the views ask for, whatever the time.
func (l *live) Tables() map[string]int {
	return map[string]int{"opened": len(l.opened), "fetching": len(l.fetching), "watched": len(l.watched), "released": len(l.released)}
}

// Trimmer is what the actions of Start are besides state.Actions.
type Trimmer interface {
	Trim()
	Tables() map[string]int
}

// LoadEarlier loads all of the timeline, as the web client does.
func (l *live) LoadEarlier(key state.SessionKey) { l.load(key, true, 0) }

// RetryNodes has the follower watch anew: the nodes whose load failed load
// at their hello.
func (l *live) RetryNodes() {
	select {
	case l.again <- struct{}{}:
	default:
	}
}

func (l *live) Send(key state.SessionKey, text string) {
	l.call(func(ctx context.Context) error {
		_, err := l.Node(key.Node).Sessions.SendMessage(ctx, &nodev1.SendMessageRequest{Session: sessionName(key), Text: text})
		return err
	})
}

func (l *live) Interrupt(key state.SessionKey) {
	l.call(func(ctx context.Context) error {
		_, err := l.Node(key.Node).Sessions.Interrupt(ctx, &nodev1.InterruptRequest{Session: sessionName(key)})
		return err
	})
}

func (l *live) Answer(key state.SessionKey, item string, a state.Answer) {
	l.call(func(ctx context.Context) error {
		_, err := l.Node(key.Node).Sessions.AnswerPrompt(ctx, &nodev1.AnswerPromptRequest{
			Session: sessionName(key), Item: item, Option: a.Option, Text: a.Text, Answers: a.Answers,
		})
		return err
	})
}

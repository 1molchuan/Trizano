// Package live keeps a model in step with a hub: it follows the hub's event
// stream, loads what views open, and sends what they ask for.
//
// This is the client of web/src/state/sync.ts and timeline.ts, and of the
// Android app's state/Store, for MyGo: goroutines only talk to the hub, and
// what they get changes the model on the main thread, in order.
package live

import (
	"context"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// live is the Actions of one view, and what the main thread knows of the
// hub beyond the model.
type live struct {
	m   *state.App
	hub *client.Hub
	c   *ui.Context
	// ctx ends with the view.
	ctx context.Context

	mu sync.Mutex
	// queue is what goroutines posted that the main thread has yet to run.
	queue []func()

	// The rest belongs to the main thread.

	// opened are the loaded timelines, which events keep current.
	opened map[state.SessionKey]*state.Timeline
	// fetching are the timelines being loaded.
	fetching map[state.SessionKey]*fetch
	// recent are the sessions opened last, the latest last, whose timelines
	// are kept.
	recent []state.SessionKey
}

// keptTimelines is how many timelines stay loaded: going back and forth
// between a few sessions loads nothing, and the memory of the rest returns.
// Opening one again loads its last turns, a few hundred kilobytes.
const keptTimelines = 3

// Start follows the hub into m for as long as the view it is called in lasts,
// and returns the actions that reach the hub. Call it while a view is made.
func Start(m *state.App, hub *client.Hub) state.Actions {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	l := &live{
		m: m, hub: hub, c: ui.Current(), ctx: ctx,
		opened:   map[state.SessionKey]*state.Timeline{},
		fetching: map[state.SessionKey]*fetch{},
	}
	go newFollower(l).run()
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

// call runs an RPC off the main thread and reports its error.
func (l *live) call(rpc func(ctx context.Context) error) {
	go func() {
		if err := rpc(l.ctx); err != nil {
			l.post(func() { l.m.Report(err) })
		}
	}()
}

func (l *live) connect(baseURL string) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(l.hub.HTTP, baseURL))
}

func (l *live) sessions(node string) nodev1connect.SessionServiceClient {
	return nodev1connect.NewSessionServiceClient(l.connect(l.hub.NodeURL(node)))
}

func sessionName(key state.SessionKey) string { return "sessions/" + key.Session }

// keyOf is the key of a node's session of the resource name.
func keyOf(node, name string) state.SessionKey {
	return state.SessionKey{Node: node, Session: strings.TrimPrefix(name, "sessions/")}
}

func nodeID(name string) string { return strings.TrimPrefix(name, "nodes/") }

func (l *live) Open(key state.SessionKey) {
	l.m.Open.Set(key)
	l.recent = append(slices.DeleteFunc(l.recent, func(k state.SessionKey) bool { return k == key }), key)
	if len(l.recent) > keptTimelines {
		l.forget(l.recent[0])
		l.recent = l.recent[1:]
	}
	if _, ok := l.opened[key]; !ok {
		l.reload(key)
	}
}

// LoadEarlier loads all of the timeline, as the web client does.
func (l *live) LoadEarlier(key state.SessionKey) { l.load(key, true, 0) }

func (l *live) Send(key state.SessionKey, text string) {
	l.call(func(ctx context.Context) error {
		_, err := l.sessions(key.Node).SendMessage(ctx, &nodev1.SendMessageRequest{Session: sessionName(key), Text: text})
		return err
	})
}

func (l *live) Interrupt(key state.SessionKey) {
	l.call(func(ctx context.Context) error {
		_, err := l.sessions(key.Node).Interrupt(ctx, &nodev1.InterruptRequest{Session: sessionName(key)})
		return err
	})
}

func (l *live) Answer(key state.SessionKey, item string, a state.Answer) {
	l.call(func(ctx context.Context) error {
		_, err := l.sessions(key.Node).AnswerPrompt(ctx, &nodev1.AnswerPromptRequest{
			Session: sessionName(key), Item: item, Option: a.Option, Text: a.Text, Answers: a.Answers,
		})
		return err
	})
}

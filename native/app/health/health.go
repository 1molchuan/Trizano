// Package health is the host telemetry of the nodes (web/src/lib/health.ts):
// a poll of GetHealth every 30 s for what shows a node's health in passing,
// as the sidebar does, a WatchHealth stream for what follows it live, as the
// machines page does, and the formatting of the figures. It holds no view:
// views bind to an Entry's signals, as they do to the model's.
//
// However many views watch a node, it has one stream, which ends as the
// last of them stops watching, or as the node goes offline, and starts
// again as it comes back. A stream for the detail serves those who want
// less too, and the stream asks for the detail while anyone wants it. No
// poll asks while a stream feeds the node.
//
// A stream runs in the scope of the view watching it that came last. When
// that view goes while others still watch, the stream starts again in the
// scope of one of them: one stream at a time, whose first message brings the
// history again.
package health

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// pollEvery is POLL_MS: how often a polled node's health is asked for while
// the window shows.
const pollEvery = 30 * time.Second

// maxHistory is MAX_HISTORY: the samples the charts draw, the last 150.
const maxHistory = 150

// Entry is a node's health as last told. It belongs to the window's main
// thread.
type Entry struct {
	// Health is the last sample, nil until one came.
	Health *ui.Signal[*nodev1.NodeHealth]
	// Detail is what a stream for the detail last told, nil until it did.
	Detail *ui.Signal[*nodev1.NodeHealthDetail]
	// History is the samples streamed, oldest first.
	History *ui.Signal[[]*nodev1.NodeHealth]
	// Error says why the stream failed, "" while it did not.
	Error *ui.Signal[string]
	// Streaming says a stream runs and has not failed.
	Streaming *ui.Signal[bool]

	h    *Health
	node string
	// watchers are the views streaming the node while it is online.
	watchers []*watcher
	// stream is the one running, nil for none: one that ended or failed
	// still counts, and starts again only as the detail wanted changes, as
	// the watchers all leave and come back, or as its view goes.
	stream *stream
	// pollers are the views polling the node while it is online.
	pollers []*watcher
	// polling is the view whose poll is under way, nil for none.
	polling *watcher
	// stopTick cancels the next poll's timer; nil while none is polling.
	stopTick func()
}

// watcher is a view streaming or polling a node.
type watcher struct {
	scope  state.Scope
	detail bool
}

type stream struct {
	detail bool
	by     *watcher
	cancel func()
}

// Health is the telemetry of one window's model. Get it with For.
type Health struct {
	m       *state.App
	act     state.Actions
	c       *ui.Context
	epoch   int
	entries map[string]*Entry
}

var (
	allMu sync.Mutex
	all   = map[*state.App]*Health{}
)

// For returns the telemetry of the window whose view is being made. Windows
// are few and last as long as the program, so none is dropped.
func For(m *state.App, act state.Actions) *Health {
	allMu.Lock()
	defer allMu.Unlock()
	if h, ok := all[m]; ok {
		return h
	}
	h := &Health{m: m, act: act, c: ui.Current(), epoch: m.Epoch.Peek(), entries: map[string]*Entry{}}
	all[m] = h
	return h
}

// Entry returns the health last told of a node, asking for none.
func (h *Health) Entry(node string) *Entry {
	if epoch := h.m.Epoch.Peek(); epoch != h.epoch {
		h.reset(epoch)
	}
	e, ok := h.entries[node]
	if !ok {
		e = &Entry{
			Health:    ui.NewSignalFunc[*nodev1.NodeHealth](nil, nil),
			Detail:    ui.NewSignalFunc[*nodev1.NodeHealthDetail](nil, nil),
			History:   ui.NewSignalFunc[[]*nodev1.NodeHealth](nil, nil),
			Error:     ui.NewSignal(""),
			Streaming: ui.NewSignal(false),
			h:         h, node: node,
		}
		h.entries[node] = e
	}
	return e
}

// reset drops what was told before the model was reset: the hub may be
// another. The views of the old model's nodes go with them.
func (h *Health) reset(epoch int) {
	h.epoch = epoch
	for _, e := range h.entries {
		if e.stream != nil {
			e.stream.cancel()
		}
		if e.stopTick != nil {
			e.stopTick()
		}
		e.watchers, e.pollers, e.stream, e.polling, e.stopTick = nil, nil, nil, nil, nil
	}
	h.entries = map[string]*Entry{}
}

// whileOnline calls join with a watcher of the view being made as the node
// comes online, and leave with it as it goes offline or the view goes.
func (h *Health) whileOnline(n *state.Node, detail bool, join, leave func(*watcher)) *watcher {
	w := &watcher{scope: h.act.Scope(), detail: detail}
	ui.Watch(func() bool { return n.Info.Get().State == hubv1.NodeState_NODE_STATE_ONLINE }, func(on, _ bool) {
		if on {
			join(w)
			ui.OnCleanup(func() { leave(w) })
		}
	})
	return w
}

// Watch streams the node's health while the view being made lasts and the
// node is online, with the detail if detail; the entry fills as the stream
// tells.
func (h *Health) Watch(n *state.Node, detail bool) *Entry {
	e := h.Entry(n.ID)
	h.whileOnline(n, detail, func(w *watcher) {
		e.watchers = append(e.watchers, w)
		e.sync()
	}, func(w *watcher) {
		e.watchers = slices.DeleteFunc(slices.Clone(e.watchers), func(x *watcher) bool { return x == w })
		if e.stream != nil && e.stream.by == w {
			// What runs in a scope that ended told its last.
			e.stream = nil
		}
		// The views going with it go first: the stream is not started again
		// for one that goes as well.
		h.c.Post(e.sync)
	})
	return e
}

// sync starts, ends or starts again the stream for what the watchers want.
func (e *Entry) sync() {
	if len(e.watchers) == 0 {
		if e.stream != nil {
			e.stream.cancel()
			e.stream = nil
		}
		e.Streaming.Set(false)
		return
	}
	detail := slices.ContainsFunc(e.watchers, func(w *watcher) bool { return w.detail })
	if e.stream != nil && e.stream.detail == detail {
		return
	}
	if e.stream != nil {
		e.stream.cancel()
	}
	// The view that came last likely stays longest: the detail of what the
	// list shows.
	st := &stream{detail: detail, by: e.watchers[len(e.watchers)-1]}
	e.stream = st
	e.Error.Set("")
	e.Streaming.Set(true)
	st.cancel = st.by.scope.Do(func(ctx context.Context) error {
		res, err := e.h.act.Node(e.node).System.WatchHealth(ctx, &nodev1.WatchHealthRequest{Detail: detail})
		if err != nil {
			return err
		}
		defer res.Close()
		for {
			msg, err := res.Receive()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			st.by.scope.Post(func() {
				if e.stream == st {
					e.take(msg, detail)
				}
			})
		}
	}, func(err error) {
		if err != nil && e.stream == st {
			e.Error.Set(message(err))
			e.Streaming.Set(false)
		}
	})
}

// take takes a message of a stream: the history whole as the first brings
// it, then each sample added to it.
func (e *Entry) take(msg *nodev1.WatchHealthResponse, detail bool) {
	history := e.History.Peek()
	switch {
	case len(msg.History) > 0:
		history = msg.History
	case msg.Health != nil:
		history = append(slices.Clip(history), msg.Health)
	}
	if msg.Health != nil {
		e.Health.Set(msg.Health)
	}
	if detail && msg.Detail != nil {
		e.Detail.Set(msg.Detail)
	}
	e.History.Set(history[max(0, len(history)-maxHistory):])
	e.Error.Set("")
	e.Streaming.Set(true)
}

// message is what a failed call says, without its code.
func message(err error) string {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// Poll asks for the node's health while the view being made lasts and the
// node is online: at once, then every 30 s while the window shows, and as it
// shows again.
func (h *Health) Poll(n *state.Node) *Entry {
	e := h.Entry(n.ID)
	me := h.whileOnline(n, false, func(w *watcher) {
		if e.pollers = append(e.pollers, w); len(e.pollers) == 1 {
			e.restartPolls()
		}
	}, func(w *watcher) {
		e.pollers = slices.DeleteFunc(slices.Clone(e.pollers), func(x *watcher) bool { return x == w })
		if e.polling == w {
			// The poll of a view that went never answers.
			e.polling = nil
		}
		if len(e.pollers) == 0 && e.stopTick != nil {
			e.stopTick()
			e.stopTick = nil
		}
	})
	// The first of the views polling the node polls as the window shows again.
	ui.Watch(screen.Hidden(h.c).Get, func(hide, was bool) {
		if was && !hide && len(e.pollers) > 0 && e.pollers[0] == me {
			e.restartPolls()
		}
	})
	return e
}

// restartPolls polls now, while the window shows, and every 30 s from now.
func (e *Entry) restartPolls() {
	if e.stopTick != nil {
		e.stopTick()
	}
	var tick func()
	tick = func() {
		if !screen.Hidden(e.h.c).Peek() {
			e.poll()
		}
		e.stopTick = e.h.c.After(pollEvery, tick)
	}
	tick()
}

// poll asks for the node's health, unless a poll is under way or a stream
// feeds it.
func (e *Entry) poll() {
	if e.polling != nil || len(e.watchers) > 0 {
		return
	}
	w := e.pollers[0]
	e.polling = w
	var res *nodev1.GetHealthResponse
	w.scope.Do(func(ctx context.Context) (err error) {
		res, err = e.h.act.Node(e.node).System.GetHealth(ctx, &nodev1.GetHealthRequest{})
		return err
	}, func(err error) {
		e.polling = nil
		// As the web's: where GetHealth fails, what polls shows no figures
		// beyond those it had.
		if err == nil && res.Health != nil {
			e.Health.Set(res.Health)
		}
	})
}

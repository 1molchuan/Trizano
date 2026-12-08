package live

import (
	"context"
	"errors"
	"io"
	"maps"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

const (
	// stallTimeout ends a silent stream: the hub sends a heartbeat every 10
	// seconds, so one silent this long is dead.
	stallTimeout = 25 * time.Second
	// minBackoff and maxBackoff bound the wait before reconnecting, which
	// doubles from one to the other, as sync.ts does.
	minBackoff = time.Second
	maxBackoff = 10 * time.Second
)

var (
	errStalled = connect.NewError(connect.CodeDeadlineExceeded, "事件流超过 25 秒没有消息")
	errEnded   = connect.NewError(connect.CodeUnavailable, "hub 结束了事件流")
)

// cursor is where the model stands in an event log: the log's boot and the
// seq of the last event applied.
type cursor struct {
	boot string
	seq  uint64
}

// follower follows the hub's event stream on a goroutine of its own, which
// owns its fields. It reloads what the hub or a node could not replay, and
// posts what it got to the main thread in the order of the stream.
type follower struct {
	l      *live
	events hubv1connect.EventServiceClient
	nodes  hubv1connect.NodeServiceClient
	// entry is where the model stands in the entry's own events; nil before
	// the first hello.
	entry *cursor
	// cursors are where it stands in each node's, by node name.
	cursors map[string]cursor
	// behind are the nodes whose reload failed, by id: their next hello
	// reloads them, whatever they could replay.
	behind  map[string]bool
	backoff time.Duration
}

func newFollower(l *live) *follower {
	c := l.connect(l.hub.BaseURL)
	return &follower{
		l: l, events: hubv1connect.NewEventServiceClient(c), nodes: hubv1connect.NewNodeServiceClient(c),
		cursors: map[string]cursor{}, behind: map[string]bool{}, backoff: minBackoff,
	}
}

// run watches the hub until the view goes, resuming after each break from
// where the model stands.
func (f *follower) run() {
	for {
		err := f.watch()
		if f.l.ctx.Err() != nil {
			return
		}
		// The first break is told; the banner stands for the retries after it.
		first := f.backoff == minBackoff
		f.l.post(func() {
			f.l.m.Stream.Set(state.Reconnecting)
			if first {
				f.l.m.Report(err)
			}
		})
		select {
		case <-f.l.ctx.Done():
			return
		case <-time.After(f.backoff):
		}
		f.backoff = min(f.backoff*2, maxBackoff)
	}
}

// watch follows one Watch stream until it breaks.
func (f *follower) watch() error {
	ctx, cancel := context.WithCancelCause(f.l.ctx)
	defer cancel(nil)
	stall := time.AfterFunc(stallTimeout, func() { cancel(errStalled) })
	defer stall.Stop()
	req := &hubv1.WatchRequest{Nodes: map[string]*hubv1.Cursor{}, BriefTools: true}
	if f.entry != nil {
		req.Entry = &hubv1.Cursor{Boot: f.entry.boot, Seq: f.entry.seq}
	}
	for name, c := range f.cursors {
		req.Nodes[name] = &hubv1.Cursor{Boot: c.boot, Seq: c.seq}
	}
	stream, err := f.events.Watch(ctx, req)
	if err != nil {
		return err
	}
	defer stream.Close()
	for {
		res, err := stream.Receive()
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		if errors.Is(err, io.EOF) {
			return errEnded
		}
		if err != nil {
			return err
		}
		stall.Reset(stallTimeout)
		if err := f.apply(ctx, res.GetEvent()); err != nil {
			return err
		}
		f.backoff = minBackoff
	}
}

// apply applies an event and moves the cursors past it; a heartbeat moves
// none. What else the entry tells (pairings, enrollments, hub updates…) is
// not in the model.
func (f *follower) apply(ctx context.Context, ev *hubv1.Event) error {
	switch k := ev.GetKind().(type) {
	case *hubv1.Event_Hello:
		if !k.Hello.GetResumed() {
			res, err := f.nodes.ListNodes(ctx, &hubv1.ListNodesRequest{})
			if err != nil {
				return err
			}
			// A node removed meanwhile goes with where the model stood in its events.
			listed := map[string]bool{}
			for _, n := range res.GetNodes() {
				listed[n.GetName()] = true
			}
			maps.DeleteFunc(f.cursors, func(name string, _ cursor) bool { return !listed[name] })
			f.l.post(func() { f.l.setNodes(res.GetNodes()) })
		}
		f.entry = &cursor{boot: k.Hello.GetBoot(), seq: ev.GetSeq()}
		f.l.post(func() { f.l.m.Stream.Set(state.Live) })
		return nil
	case *hubv1.Event_NodeEvent:
		name, nev := k.NodeEvent.GetNode(), k.NodeEvent.GetEvent()
		if h := nev.GetHello(); h != nil {
			f.nodeHello(ctx, nodeID(name), h.GetResumed())
			f.cursors[name] = cursor{boot: h.GetBoot(), seq: nev.GetSeq()}
			return nil
		}
		f.l.post(func() { f.l.nodeEvent(nodeID(name), nev) })
		f.cursors[name] = cursor{boot: f.cursors[name].boot, seq: nev.GetSeq()}
		return nil
	case *hubv1.Event_Heartbeat:
		return nil
	case *hubv1.Event_Node:
		f.l.post(func() { f.l.nodeChanged(k.Node.GetNode()) })
	case *hubv1.Event_NodeRemoved:
		name := k.NodeRemoved.GetName()
		delete(f.cursors, name)
		delete(f.behind, nodeID(name))
		f.l.post(func() { f.l.nodeRemoved(nodeID(name)) })
	}
	f.entry.seq = ev.GetSeq()
	return nil
}

// nodeHello reloads a node that could not replay its events, or whose last
// reload failed; of one that replays them, it loads the open timeline if
// the model lacks it. A node that fails to reload stays behind, and the
// stream goes on for the others.
func (f *follower) nodeHello(ctx context.Context, id string, resumed bool) {
	if resumed && !f.behind[id] {
		f.l.post(func() { f.l.loadMissing(id) })
		return
	}
	f.behind[id] = true
	c := f.l.connect(f.l.hub.NodeURL(id))
	ws, err := nodev1connect.NewWorkspaceServiceClient(c).ListWorkspaces(ctx, &nodev1.ListWorkspacesRequest{})
	if err != nil {
		f.l.post(func() { f.l.m.Report(err) })
		return
	}
	ss, err := nodev1connect.NewSessionServiceClient(c).ListSessions(ctx, &nodev1.ListSessionsRequest{})
	if err != nil {
		f.l.post(func() { f.l.m.Report(err) })
		return
	}
	delete(f.behind, id)
	f.l.post(func() { f.l.nodeReloaded(id, ws.GetWorkspaces(), ss.GetSessions()) })
}

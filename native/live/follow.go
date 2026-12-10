package live

import (
	"cmp"
	"context"
	"errors"
	"io"
	"maps"
	"sync"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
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
	// errAgain ends a Watch for the next to load the nodes that are behind.
	errAgain = errors.New("watch again")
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
	l *live
	// ctx ends with the view, or as the hub refuses this device.
	ctx context.Context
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

func newFollower(l *live, ctx context.Context) *follower {
	return &follower{l: l, ctx: ctx, cursors: map[string]cursor{}, behind: map[string]bool{}, backoff: minBackoff}
}

// post runs fn on the main thread unless the follower ended meanwhile: once
// the device is signed out, what it got belongs to no model.
func (f *follower) post(fn func()) {
	f.l.post(func() {
		if f.ctx.Err() == nil {
			fn()
		}
	})
}

// run watches the hub until the view goes or the hub refuses this device,
// resuming after each break from where the model stands.
func (f *follower) run() {
	for {
		err := f.watch()
		if f.ctx.Err() != nil || connect.CodeOf(err) == connect.CodeUnauthenticated {
			return
		}
		if errors.Is(err, errAgain) {
			continue
		}
		// The first break is told; the banner stands for the retries after it.
		first := f.backoff == minBackoff
		f.post(func() {
			f.l.m.Stream.Set(state.Reconnecting)
			if first {
				f.l.m.Report(err)
			}
		})
		select {
		case <-f.ctx.Done():
			return
		case <-time.After(f.backoff):
		}
		f.backoff = min(f.backoff*2, maxBackoff)
	}
}

// watch follows one Watch stream until it breaks.
func (f *follower) watch() error {
	ctx, cancel := context.WithCancelCause(f.ctx)
	defer cancel(nil)
	stall := time.AfterFunc(stallTimeout, func() { cancel(errStalled) })
	defer stall.Stop()
	// RetryNodes: the nodes behind load at their hello of the next Watch.
	go func() {
		select {
		case <-f.l.again:
			cancel(errAgain)
		case <-ctx.Done():
		}
	}()
	req := &hubv1.WatchRequest{Nodes: map[string]*hubv1.Cursor{}, BriefTools: true}
	if f.entry != nil {
		req.Entry = &hubv1.Cursor{Boot: f.entry.boot, Seq: f.entry.seq}
	}
	for name, c := range f.cursors {
		req.Nodes[name] = &hubv1.Cursor{Boot: c.boot, Seq: c.seq}
	}
	stream, err := f.l.clients.Events.Watch(ctx, req)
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
// none.
func (f *follower) apply(ctx context.Context, ev *hubv1.Event) error {
	m := f.l.m
	switch k := ev.GetKind().(type) {
	case *hubv1.Event_Hello:
		if err := f.entryHello(ctx, k.Hello.GetResumed()); err != nil {
			return err
		}
		f.entry = &cursor{boot: k.Hello.GetBoot(), seq: ev.GetSeq()}
		f.post(func() { m.Stream.Set(state.Live) })
		return nil
	case *hubv1.Event_NodeEvent:
		name, nev := k.NodeEvent.GetNode(), k.NodeEvent.GetEvent()
		if h := nev.GetHello(); h != nil {
			f.nodeHello(ctx, nodeID(name), h.GetResumed())
			f.cursors[name] = cursor{boot: h.GetBoot(), seq: nev.GetSeq()}
			return nil
		}
		f.post(func() { f.l.nodeEvent(nodeID(name), nev) })
		f.cursors[name] = cursor{boot: f.cursors[name].boot, seq: nev.GetSeq()}
		return nil
	case *hubv1.Event_Heartbeat:
		return nil
	case *hubv1.Event_Node:
		f.post(func() { f.l.nodeChanged(k.Node.GetNode()) })
	case *hubv1.Event_NodeRemoved:
		name := k.NodeRemoved.GetName()
		delete(f.cursors, name)
		delete(f.behind, nodeID(name))
		f.post(func() { f.l.nodeRemoved(nodeID(name)) })
	case *hubv1.Event_Pairings:
		f.post(func() { m.Pairings.Set(k.Pairings.GetPairings()) })
	case *hubv1.Event_NodeEnrollments:
		f.post(func() { m.NodeEnrollments.Set(k.NodeEnrollments.GetEnrollments()) })
	case *hubv1.Event_NotifyChannels:
		f.post(func() { m.NotifyChannels.Set(k.NotifyChannels.GetChannels()) })
	case *hubv1.Event_HubUpdate:
		f.post(func() { m.PutHubUpdate(k.HubUpdate.GetUpdate(), false) })
	case *hubv1.Event_Roster:
		res, err := f.l.clients.Devices.ListEntries(ctx, &hubv1.ListEntriesRequest{})
		if err != nil {
			return err
		}
		f.keepEntries(res.GetEntries())
		f.post(func() {
			m.Entries.Set(res.GetEntries())
			m.RosterRev.Set(m.RosterRev.Peek() + 1)
		})
	}
	f.entry.seq = ev.GetSeq()
	return nil
}

// keepEntries has the entries the roster lists replace those of the group the
// hub reaches its entries by, which is how it finds another as one fails.
func (f *follower) keepEntries(entries []*hubv1.Entry) {
	if err := f.l.hub.SetEntries(entries); err != nil {
		f.post(func() { f.l.m.Report(err) })
	}
}

// entryHello loads the roster's entries, as at every hello of the entry,
// and the entry's own state when it could not replay its events: its nodes,
// pairings, enrollments, notification channels, update status, and the
// device signed in. Each node's state goes by that node's hello.
func (f *follower) entryHello(ctx context.Context, resumed bool) error {
	h := f.l.clients
	var (
		entries  *hubv1.ListEntriesResponse
		nodes    *hubv1.ListNodesResponse
		pairings *hubv1.ListPairingsResponse
		enrolls  *hubv1.ListNodeEnrollmentsResponse
		channels *hubv1.ListChannelsResponse
		update   *hubv1.GetHubUpdateResponse
		me       *hubv1.MeResponse
		tooOld   bool
	)
	loads := []func() error{into(ctx, &entries, h.Devices.ListEntries, &hubv1.ListEntriesRequest{})}
	if !resumed {
		loads = append(loads,
			into(ctx, &nodes, h.Nodes.ListNodes, &hubv1.ListNodesRequest{}),
			into(ctx, &pairings, h.Devices.ListPairings, &hubv1.ListPairingsRequest{}),
			into(ctx, &enrolls, h.Nodes.ListNodeEnrollments, &hubv1.ListNodeEnrollmentsRequest{}),
			into(ctx, &channels, h.Notify.ListChannels, &hubv1.ListChannelsRequest{}),
			into(ctx, &me, h.Auth.Me, &hubv1.MeRequest{}),
			func() (err error) {
				update, err = h.Hub.GetHubUpdate(ctx, &hubv1.GetHubUpdateRequest{})
				// An entry older than HubService cannot upgrade itself.
				if connect.CodeOf(err) == connect.CodeUnimplemented {
					tooOld, err = true, nil
				}
				return err
			},
		)
	}
	if err := all(loads...); err != nil {
		return err
	}
	m := f.l.m
	f.keepEntries(entries.GetEntries())
	f.post(func() { m.Entries.Set(entries.GetEntries()) })
	if resumed {
		return nil
	}
	// A node removed meanwhile goes with where the model stood in its events.
	listed := map[string]bool{}
	for _, n := range nodes.GetNodes() {
		listed[n.GetName()] = true
	}
	maps.DeleteFunc(f.cursors, func(name string, _ cursor) bool { return !listed[name] })
	f.post(func() {
		f.l.setNodes(nodes.GetNodes())
		m.Pairings.Set(pairings.GetPairings())
		m.NodeEnrollments.Set(enrolls.GetEnrollments())
		m.NotifyChannels.Set(channels.GetChannels())
		m.Me.Set(me.GetDevice())
		if tooOld {
			m.HubUpdate.Set(nil)
			m.HubTooOld.Set(true)
			m.UpgradingTo.Set("")
		} else {
			m.PutHubUpdate(update.GetUpdate(), true)
		}
	})
	return nil
}

// nodeState is what a node's reload got.
type nodeState struct {
	agents     *nodev1.ListAgentsResponse
	workspaces *nodev1.ListWorkspacesResponse
	sessions   *nodev1.ListSessionsResponse
	terminals  *nodev1.ListTerminalsResponse
	tabs       *nodev1.ListTabsResponse
	tasks      *nodev1.ListTasksResponse
	settings   *nodev1.GetSettingsResponse
	limits     *nodev1.GetRateLimitsResponse
}

// nodeHello reloads a node that could not replay its events, or whose last
// reload failed; of one that replays them, it loads the watched timelines
// the model lacks. A node that fails to reload stays behind, and the stream
// goes on for the others.
func (f *follower) nodeHello(ctx context.Context, id string, resumed bool) {
	if resumed && !f.behind[id] {
		f.post(func() { f.l.loadMissing(id) })
		return
	}
	f.behind[id] = true
	c := f.l.Node(id)
	var s nodeState
	err := all(
		into(ctx, &s.agents, c.Agents.ListAgents, &nodev1.ListAgentsRequest{}),
		into(ctx, &s.workspaces, c.Workspaces.ListWorkspaces, &nodev1.ListWorkspacesRequest{}),
		into(ctx, &s.sessions, c.Sessions.ListSessions, &nodev1.ListSessionsRequest{}),
		into(ctx, &s.terminals, c.Terminals.ListTerminals, &nodev1.ListTerminalsRequest{}),
		into(ctx, &s.tabs, c.Browser.ListTabs, &nodev1.ListTabsRequest{}),
		into(ctx, &s.tasks, c.Sessions.ListTasks, &nodev1.ListTasksRequest{ActiveOnly: true}),
		into(ctx, &s.settings, c.System.GetSettings, &nodev1.GetSettingsRequest{}),
		into(ctx, &s.limits, c.Usage.GetRateLimits, &nodev1.GetRateLimitsRequest{}),
	)
	if err != nil {
		f.post(func() { f.l.nodeFailed(id, err) })
		return
	}
	delete(f.behind, id)
	f.post(func() { f.l.nodeReloaded(id, &s) })
}

// all runs loads at once and returns the error of the first of them, in
// their order, that failed.
func all(loads ...func() error) error {
	errs := make([]error, len(loads))
	var wg sync.WaitGroup
	for i, load := range loads {
		wg.Go(func() { errs[i] = load() })
	}
	wg.Wait()
	return cmp.Or(errs...)
}

// into is a load of all's that calls rpc with req and keeps the answer in
// res.
func into[Req, Res any](ctx context.Context, res **Res, rpc func(context.Context, *Req) (*Res, error), req *Req) func() error {
	return func() (err error) {
		*res, err = rpc(ctx, req)
		return err
	}
}

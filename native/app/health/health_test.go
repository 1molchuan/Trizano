package health_test

// The rules of lib/health.ts, as behaviors 21 to 23 of the machines page
// (native/app/machines/machines_test.go) list them.

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/health"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

type rig struct {
	tt  *ui.Tester
	m   *state.App
	act state.Actions
	h   *health.Health
}

// newRig makes a window over the sample data, whose view adds what view
// makes with the telemetry of its model.
func newRig(t *testing.T, view func(r *rig)) *rig {
	r := &rig{}
	r.tt = ui.NewTester(func() {
		r.m = state.New()
		r.act = fixture.NewInstant(r.m)
		r.h = health.For(r.m, r.act)
		view(r)
	}, 400, 300)
	t.Cleanup(r.tt.Close)
	r.tt.Frame()
	return r
}

func (r *rig) node(id string) *state.Node {
	for _, n := range r.m.Nodes.Peek() {
		if n.ID == id {
			return n
		}
	}
	panic(id)
}

// details says what each WatchHealth the node was asked asked for: the
// detail or not.
func details(sys *fixture.System) []bool {
	var out []bool
	for _, w := range sys.Watches {
		out = append(out, w.Detail)
	}
	return out
}

func same[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func asked(t *testing.T, sys *fixture.System, want ...bool) {
	t.Helper()
	got := details(sys)
	if len(got) != len(want) {
		t.Fatalf("asked %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("asked %v, want %v", got, want)
		}
	}
}

// 21. However many views watch a machine it has one stream, which asks for
// the detail while one of them wants it and ends as the last one goes.
func TestOneStreamPerMachine(t *testing.T) {
	light, detailed := ui.NewSignal(0), ui.NewSignal(false)
	var e *health.Entry
	r := newRig(t, func(r *rig) {
		mac := r.m.Nodes.Peek()[0]
		e = r.h.Entry(mac.ID)
		for i := range 3 {
			ui.Show(func() bool { return light.Get() > i }, func() { r.h.Watch(mac, false) })
		}
		ui.Show(detailed, func() { r.h.Watch(mac, true) })
	})
	sys := fixture.SystemOf(r.act, "mac-mini")
	asked(t, sys)
	light.Set(3)
	r.tt.Frame()
	asked(t, sys, false)
	same(t, "streaming", e.Streaming.Peek(), true)
	if !proto.Equal(e.Health.Peek(), sys.Health) || len(e.History.Peek()) != len(sys.History) || e.Detail.Peek() != nil {
		t.Errorf("health %v, %d samples, detail %v", e.Health.Peek(), len(e.History.Peek()), e.Detail.Peek())
	}
	detailed.Set(true)
	r.tt.Frame()
	asked(t, sys, false, true)
	if !proto.Equal(e.Detail.Peek(), sys.Detail) {
		t.Errorf("detail %v", e.Detail.Peek())
	}
	light.Set(0)
	r.tt.Frame()
	asked(t, sys, false, true)
	same(t, "streaming with the detail watched", e.Streaming.Peek(), true)
	detailed.Set(false)
	r.tt.Frame()
	same(t, "streaming with none watching", e.Streaming.Peek(), false)
	light.Set(1)
	r.tt.Frame()
	asked(t, sys, false, true, false)
}

// 22. A machine's stream ends as it goes offline, and starts again as it
// comes back.
func TestStreamFollowsTheMachineOnline(t *testing.T) {
	var e *health.Entry
	r := newRig(t, func(r *rig) { e = r.h.Watch(r.node("vps"), true) })
	sys := fixture.SystemOf(r.act, "vps")
	asked(t, sys, true)
	vps := r.node("vps")
	set := func(st hubv1.NodeState) {
		info := proto.Clone(vps.Info.Peek()).(*hubv1.Node)
		info.State = st
		vps.Info.Set(info)
		r.tt.Frame()
	}
	set(hubv1.NodeState_NODE_STATE_OFFLINE)
	same(t, "streaming offline", e.Streaming.Peek(), false)
	asked(t, sys, true)
	set(hubv1.NodeState_NODE_STATE_ONLINE)
	same(t, "streaming online", e.Streaming.Peek(), true)
	asked(t, sys, true, true)
}

// 23. A poll asks at once and every 30 s while the window shows, at once as
// it shows again, and not while a stream feeds the machine.
func TestPollsEvery30sUnlessStreamed(t *testing.T) {
	stream := ui.NewSignal(false)
	var e *health.Entry
	r := newRig(t, func(r *rig) {
		mac := r.m.Nodes.Peek()[0]
		e = r.h.Poll(mac)
		r.h.Poll(mac)
		ui.Show(stream, func() { r.h.Watch(mac, false) })
	})
	sys := fixture.SystemOf(r.act, "mac-mini")
	same(t, "asked at once", sys.Polls, 1)
	if !proto.Equal(e.Health.Peek(), sys.Health) {
		t.Errorf("health %v", e.Health.Peek())
	}
	r.tt.Advance(29 * time.Second)
	same(t, "asked before 30 s", sys.Polls, 1)
	r.tt.Advance(time.Second)
	same(t, "asked at 30 s", sys.Polls, 2)
	r.tt.SetWindowHidden(true)
	r.tt.Advance(time.Minute)
	same(t, "asked hidden", sys.Polls, 2)
	r.tt.SetWindowHidden(false)
	same(t, "asked shown again", sys.Polls, 3)
	stream.Set(true)
	r.tt.Advance(time.Minute)
	same(t, "asked streamed", sys.Polls, 3)
	stream.Set(false)
	r.tt.Advance(30 * time.Second)
	same(t, "asked after the stream", sys.Polls, 4)
	if u := r.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

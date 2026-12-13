package details

// What the details do (web/src/state/itemDetails.ts and its test), each
// tested below:
//
//  1. Past 32 items or 4 MiB of a session, the least recently used go
//     (TestEvictsLeastRecentlyUsed).
//  2. Views asking for an item's whole while it loads wait for the same
//     call (TestJoinsTheLoadUnderWay).
//  3. An item the node sends again drops its whole; but a tool shown open
//     while it ran keeps what it streamed when that is the whole its brief
//     form cut, with no call (TestDropsButKeepsWhatStreamed).
//  4. A reset of the model forgets every whole, as the next view asks
//     (TestForgetsOnReset).

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

var key = state.SessionKey{Node: "mac-mini", Session: "s1"}

// node is the fixture's actions with the node's events told to the hook,
// the calls of scopes held until release, and the loads counted.
type node struct {
	state.Actions
	hook  func(string, *nodev1.Event)
	held  []func()
	loads int
}

func (n *node) OnNodeEvent(fn func(string, *nodev1.Event)) func() {
	n.hook = fn
	return func() {}
}

func (n *node) Scope() state.Scope { return scope{n.Actions.Scope(), n} }

func (n *node) release() {
	h := n.held
	n.held = nil
	for _, f := range h {
		f()
	}
}

type scope struct {
	state.Scope
	n *node
}

func (s scope) Do(fn func(context.Context) error, done func(error)) func() {
	s.n.held = append(s.n.held, func() { s.Scope.Do(fn, done) })
	return func() {}
}

func (n *node) Node(id string) *state.NodeClients {
	c := *n.Actions.Node(id)
	c.Sessions = counted{c.Sessions, n}
	return &c
}

type counted struct {
	nodev1connect.SessionServiceClient
	n *node
}

func (c counted) GetItemDetails(ctx context.Context, req *nodev1.GetItemDetailsRequest) (*nodev1.GetItemDetailsResponse, error) {
	c.n.loads++
	return c.SessionServiceClient.GetItemDetails(ctx, req)
}

// run shows a view holding the items of the shell calls of s1 open, as
// they are when it starts.
func run(t *testing.T) (*ui.Tester, *state.App, *node, *Details, []*Handle) {
	var m *state.App
	n := &node{}
	var d *Details
	var hs []*Handle
	tt := ui.NewTester(func() {
		m = state.New()
		n.Actions = fixture.NewInstant(m)
		d = For(m, n)
		tl := m.Timeline(key)
		ui.Show(tl.Loaded, func() {
			for _, it := range tl.Items.Peek() {
				if it.Value.Peek().GetTool().GetShell() != nil {
					hs = append(hs, d.Open(key, it))
				}
			}
		})
		ui.OnCleanup(n.Watch(key))
	}, 400, 300)
	tt.Frame()
	tt.Frame()
	t.Cleanup(tt.Close)
	return tt, m, n, d, hs
}

func tool(id string, size int) *nodev1.Item {
	return &nodev1.Item{Id: id, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Output: strings.Repeat("a", size)}}}
}

func TestEvictsLeastRecentlyUsed(t *testing.T) {
	_, _, _, d, _ := run(t)
	r := func(id string) ref { return ref{key, id} }
	for i := range MaxItems {
		d.put(r(fmt.Sprint("i", i)), tool(fmt.Sprint("i", i), 16))
	}
	// Touched, i0 is used more recently than i1.
	d.cached(r("i0"))
	d.put(r("extra"), tool("extra", 16))
	if d.cached(r("i1")) != nil || d.cached(r("i0")) == nil || d.cached(r("extra")) == nil {
		t.Error("the count did not evict the least recently used")
	}
	other := state.SessionKey{Node: "mac-mini", Session: "s2"}
	half := MaxBytes / 2
	d.put(ref{other, "a"}, tool("a", half))
	d.put(ref{other, "b"}, tool("b", half))
	d.cached(ref{other, "a"})
	d.put(ref{other, "c"}, tool("c", half))
	if d.cached(ref{other, "b"}) != nil || d.cached(ref{other, "a"}) == nil || d.cached(ref{other, "c"}) == nil {
		t.Error("the bytes did not evict the least recently used")
	}
}

func TestJoinsTheLoadUnderWay(t *testing.T) {
	tt, _, n, _, hs := run(t)
	var got []string
	done := func(it *nodev1.Item, err error) { got = append(got, fmt.Sprint(len(it.GetTool().GetOutput()), err)) }
	hs[0].Fetch(done)
	hs[0].Fetch(done)
	if d := hs[0].Detail.Peek(); !d.Loading || len(n.held) != 1 {
		t.Fatalf("detail %+v, %d calls held", d, len(n.held))
	}
	n.release()
	tt.Frame()
	if n.loads != 1 || len(got) != 2 || got[0] != got[1] || hs[0].Detail.Peek().Item.GetTool().GetOutputTotalBytes() != 0 {
		t.Errorf("%d loads, got %q, detail %+v", n.loads, got, hs[0].Detail.Peek())
	}
	// Kept, it answers at once.
	hs[0].Fetch(done)
	if n.loads != 1 || len(got) != 3 {
		t.Errorf("%d loads, got %q", n.loads, got)
	}
}

func TestDropsButKeepsWhatStreamed(t *testing.T) {
	tt, m, n, d, hs := run(t)
	items := m.Timeline(key).Items.Peek()
	var running, done *state.Item
	for _, it := range items {
		if it.ID == hs[0].r.item {
			done = it
		}
	}
	// A call that runs, open, streaming its output.
	running = state.NewItem(&nodev1.Item{Id: "run", Turn: "t3", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
		Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "make"}},
	}}})
	var h *Handle
	tt2 := ui.NewTester(func() { h = d.Open(key, running) }, 100, 100)
	defer tt2.Close()
	whole := "start\n" + strings.Repeat("line\n", 100) + "end\n"
	running.Text.Set(whole)
	n.hook(key.Node, &nodev1.Event{Kind: &nodev1.Event_Delta{Delta: &nodev1.ItemDelta{Session: "sessions/" + key.Session, Item: "run", Text: whole}}})

	// It ends in brief, which cut no more than what streamed.
	brief := &nodev1.Item{Id: "run", Turn: "t3", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
		Output: "start\n", OutputTail: "end\n", OutputTotalBytes: int64(len(whole)),
		Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "make"}},
	}}}
	running.Value.Set(brief)
	running.Text.Set("start\n")
	// And the other call, loaded, is sent again.
	hs[0].Fetch(nil)
	n.release()
	tt.Frame()
	if hs[0].Detail.Peek().Item == nil {
		t.Fatal("the whole did not load")
	}
	n.hook(key.Node, &nodev1.Event{Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{Session: "sessions/" + key.Session, Upsert: []*nodev1.Item{brief, done.Value.Peek()}}}})
	tt.Frame()
	if got := h.Detail.Peek().Item.GetTool(); got.GetOutput() != whole || got.GetOutputTotalBytes() != 0 || n.loads != 1 {
		t.Errorf("kept %q (%d of brief), %d loads", got.GetOutput(), got.GetOutputTotalBytes(), n.loads)
	}
	if hs[0].Detail.Peek() != (Detail{}) {
		t.Errorf("the other kept %+v", hs[0].Detail.Peek())
	}
}

func TestForgetsOnReset(t *testing.T) {
	tt, m, n, d, hs := run(t)
	hs[0].Fetch(nil)
	n.release()
	tt.Frame()
	if hs[0].Detail.Peek().Item == nil {
		t.Fatal("the whole did not load")
	}
	m.Reset()
	tt.Frame()
	// What asks next finds nothing kept: the whole loads again.
	hs[0].Fetch(nil)
	if d := hs[0].Detail.Peek(); d.Item != nil || !d.Loading || len(n.held) != 1 {
		t.Errorf("detail %+v, %d calls", d, len(n.held))
	}
	if len(d.caches) != 0 {
		t.Errorf("caches %v", d.caches)
	}
}

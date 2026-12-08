package discussion

// The tree of a discussion, in its dialog and folded to its card:
//
//  1. The dialog opens over the page with the tree fitted to its canvas, its
//     title and the count of stages and entries, and a legend; "放大", "缩小"
//     and "适配画布" zoom by a quarter, and fit again, the scale shown in
//     percent (TestGraphZoom).
//  2. The wheel pans the canvas, Ctrl or Cmd with it zooms about the pointer,
//     and a pinch zooms about its middle (TestGraphWheelAndPinch).
//  3. A press that moves past five DIPs drags the canvas and clicks nothing; a
//     press that stays clicks (TestGraphDrag).
//  4. With a mouse a click on a node of an entry closes the dialog and jumps to
//     it in the timeline; on a node of a session only, opens the session; the
//     pill "子会话 ↗" of a node opens its session; a node of neither does
//     nothing (TestGraphClicks).
//  5. With a finger a tap chooses a node, whose whole title, and what it can do,
//     the bar under the canvas shows; "取消选中" and a tap on the canvas let it
//     go; the pills of the nodes are not drawn (TestGraphTouch).
//  6. Escape, "关闭" and a press outside close the dialog; in a narrow window
//     the dialog fills the window (TestGraphCloses).
//  7. The nodes tell their states: a winner and a failure carry badges, the
//     legend names each state (TestGraphStates).
//  8. The card folds the tree to its stages, the one at work marked and those
//     not reached dashed, its artifacts, and a loading or an error; its button
//     opens the tree, and an artifact opens its file when the card can open
//     files (TestCard).

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// openTree opens the sample tree with a jump into the timeline.
func (r *rig) openTree(g *nodev1.DiscussionGraph) {
	r.t.Helper()
	ui.Untrack(func() int {
		OpenGraph(r.c, g, Target{Node: "mac-mini", Jump: func(item string) { r.jumps = append(r.jumps, item) }})
		return 0
	})
	r.tt.Frame()
	r.tt.Frame()
}

// canvas is where the tree is drawn, in the window.
func (r *rig) canvas() ui.Rect {
	r.t.Helper()
	rect, ok := r.tt.Find("讨论树画布")
	if !ok {
		r.t.Fatalf("no canvas; texts %q", r.tt.Texts())
	}
	return rect
}

// node is where a node is drawn, by its title.
func (r *rig) rectOf(title string) ui.Rect {
	r.t.Helper()
	rect, ok := r.tt.Find(title)
	if !ok {
		r.t.Fatalf("no node %q; texts %q", title, r.tt.Texts())
	}
	return rect
}

func mid(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

func near(a, b, eps float32) bool { return float32(math.Abs(float64(a-b))) <= eps }

// percent is the zoom the button of the canvas shows.
func (r *rig) percent() string {
	r.t.Helper()
	for _, t := range r.tt.Texts() {
		var n int
		if _, err := fmt.Sscanf(t, "%d%%", &n); err == nil && t == fmt.Sprintf("%d%%", n) {
			return t
		}
	}
	r.t.Fatalf("no zoom; texts %q", r.tt.Texts())
	return ""
}

func TestGraphZoom(t *testing.T) {
	r := newRig(t, 1200, 900, nil)
	r.openTree(fixture.Graph)
	r.has("讨论树", true)
	r.has("3 个阶段 · 5 条发言", true)
	for _, text := range []string{"进行中 / 高亮", "未到达", "胜出", "失败", "淘汰", "点击节点跳转发言 · 滚轮/拖动平移 · Ctrl/⌘+滚轮缩放", "要不要把时间线换成原生列表？"} {
		r.has(text, true)
	}
	c := r.canvas()
	fitted := fit(fixture.Graph, c.W, c.H)
	want := fmt.Sprintf("%d%%", int(math.Round(float64(fitted.scale)*100)))
	if got := r.percent(); got != want {
		t.Fatalf("fitted at %s, want %s", got, want)
	}
	// The topic sits where the fit puts it.
	if n := r.rectOf("要不要把时间线换成原生列表？"); !near(n.X, c.X+fitted.tx+0*fitted.scale, 1.5) || !near(n.W, 200*fitted.scale, 1.5) {
		t.Errorf("topic at %+v, canvas %+v, fit %+v", n, c, fitted)
	}
	r.click("放大")
	if got, w := r.percent(), fmt.Sprintf("%d%%", int(math.Round(float64(fitted.scale*zoomStep)*100))); got != w {
		t.Errorf("zoomed in to %s, want %s", got, w)
	}
	r.click("缩小")
	r.click("缩小")
	if got, w := r.percent(), fmt.Sprintf("%d%%", int(math.Round(float64(fitted.scale/zoomStep)*100))); got != w {
		t.Errorf("zoomed out to %s, want %s", got, w)
	}
	for range 12 {
		r.click("缩小")
	}
	if got := r.percent(); got != "25%" {
		t.Errorf("the least is %s", got)
	}
	r.click("适配画布")
	if got := r.percent(); got != want {
		t.Errorf("fitted again at %s, want %s", got, want)
	}
}

func TestGraphWheelAndPinch(t *testing.T) {
	r := newRig(t, 1200, 900, nil)
	r.openTree(fixture.Graph)
	c := r.canvas()
	before := r.rectOf("独立盲答")
	r.tt.Wheel(mid(c), 0, 30, true, 0)
	if after := r.rectOf("独立盲答"); !near(after.Y, before.Y-30, 1) || !near(after.X, before.X, 1) {
		t.Errorf("wheel: %+v -> %+v", before, after)
	}
	r.tt.Wheel(mid(c), 30, 0, true, 0)
	if after := r.rectOf("独立盲答"); !near(after.X, before.X-30, 1) {
		t.Errorf("sideways: %+v -> %+v", before, after)
	}
	// Shift turns the wheel sideways.
	r.tt.Wheel(mid(c), 0, 20, true, ui.Shift)
	if after := r.rectOf("独立盲答"); !near(after.X, before.X-50, 1) {
		t.Errorf("shift: %+v -> %+v", before, after)
	}
	r.click("适配画布")
	was := r.rectOf("独立盲答")
	// Ctrl and the wheel zoom about the pointer, which stays on what it is over.
	p := ui.Point{X: was.X + was.W/2, Y: was.Y + was.H/2}
	r.tt.Wheel(p, 0, -100, true, ui.Ctrl)
	zoomed := r.rectOf("独立盲答")
	if zoomed.W <= was.W*1.2 || !near(mid(zoomed).X, p.X, 1.5) || !near(mid(zoomed).Y, p.Y, 1.5) {
		t.Errorf("ctrl+wheel: %+v -> %+v about %+v", was, zoomed, p)
	}
	r.tt.Pinch(p, 0.5)
	pinched := r.rectOf("独立盲答")
	if !near(pinched.W, zoomed.W*0.5, 1.5) || !near(mid(pinched).X, p.X, 1.5) {
		t.Errorf("pinch: %+v -> %+v", zoomed, pinched)
	}
}

func TestGraphDrag(t *testing.T) {
	r := newRig(t, 1200, 900, nil)
	r.openTree(fixture.Graph)
	n := r.rectOf("独立盲答")
	from := mid(n)
	// A drag moves the canvas, and is no click on the node it began on.
	r.tt.Drag(from, ui.Point{X: from.X + 40, Y: from.Y + 25})
	if after := r.rectOf("独立盲答"); !near(after.X, n.X+40, 1.5) || !near(after.Y, n.Y+25, 1.5) {
		t.Errorf("drag: %+v -> %+v", n, after)
	}
	// A tremble of the hand is a click.
	e := r.rectOf("架构师")
	r.tt.Drag(mid(e), ui.Point{X: mid(e).X + 3, Y: mid(e).Y})
	if len(r.jumps) != 1 || r.jumps[0] != "item-1" {
		t.Errorf("jumps %v", r.jumps)
	}
}

func TestGraphClicks(t *testing.T) {
	r := newRig(t, 1200, 900, nil)
	r.openTree(fixture.Graph)
	// A stage is nothing to go to.
	r.tt.ClickAt(mid(r.rectOf("交叉质询")))
	r.tt.Frame()
	if len(r.jumps) != 0 || !r.labelled("讨论树画布") {
		t.Fatalf("jumps %v", r.jumps)
	}
	r.tt.ClickAt(mid(r.rectOf("架构师（质询）")))
	r.tt.Frame()
	if len(r.jumps) != 1 || r.jumps[0] != "item-3" || r.labelled("讨论树画布") {
		t.Fatalf("jumps %v, open %v", r.jumps, r.labelled("讨论树画布"))
	}
	// The pill of a node with a session opens it.
	r.openTree(fixture.Graph)
	n := r.rectOf("架构师")
	sc := n.W / 220
	r.tt.ClickAt(ui.Point{X: n.X + n.W - 30*sc, Y: n.Y + n.H - 13*sc})
	r.tt.Frame()
	if got := r.n.Current(); got != nav.SessionOf(state.KeyOf("mac-mini", "sessions/p1")) || r.labelled("讨论树画布") {
		t.Errorf("at %v", got)
	}
	r.has("子会话 ↗", false)
}

func TestGraphTouch(t *testing.T) {
	r := newRig(t, 1200, 900, nil)
	r.tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse})
	r.openTree(fixture.Graph)
	r.has("子会话 ↗", false)
	r.has("点击节点查看操作 · 拖动平移 · 双指缩放", true)
	r.tt.ClickAt(mid(r.rectOf("架构师")))
	r.tt.Frame()
	if len(r.jumps) != 0 {
		t.Fatalf("a tap jumped: %v", r.jumps)
	}
	for _, text := range []string{"赞成，先做时间线", "跳到发言", "打开子会话"} {
		r.has(text, true)
	}
	// A node with nothing to go to shows its title, and no buttons.
	r.tt.ClickAt(mid(r.rectOf("交叉质询")))
	r.tt.Frame()
	r.has("跳到发言", false)
	r.click("取消选中")
	if r.labelled("所选节点") {
		t.Error("the node stays chosen")
	}
	r.tt.ClickAt(mid(r.rectOf("架构师")))
	r.tt.Frame()
	r.click("跳到发言")
	if len(r.jumps) != 1 || r.jumps[0] != "item-1" || r.labelled("讨论树画布") {
		t.Errorf("jumps %v", r.jumps)
	}
	r.openTree(fixture.Graph)
	r.tt.ClickAt(mid(r.rectOf("架构师")))
	r.tt.Frame()
	r.click("打开子会话")
	if got := r.n.Current(); got != nav.SessionOf(state.KeyOf("mac-mini", "sessions/p1")) {
		t.Errorf("at %v", got)
	}
	// A tap on the canvas lets the node go.
	r.openTree(fixture.Graph)
	r.tt.ClickAt(mid(r.rectOf("架构师")))
	r.tt.Frame()
	c := r.canvas()
	r.tt.ClickAt(ui.Point{X: c.X + 5, Y: c.Y + c.H - 5})
	r.tt.Frame()
	if r.labelled("所选节点") {
		t.Error("the node stays chosen")
	}
}

func TestGraphCloses(t *testing.T) {
	r := newRig(t, 1200, 900, nil)
	for _, how := range []func(){
		func() { r.tt.Key(0, ui.KeyEscape) },
		func() { r.click("关闭") },
		func() { r.tt.ClickAt(ui.Point{X: 10, Y: 10}) },
	} {
		r.openTree(fixture.Graph)
		how()
		r.tt.Frame()
		if r.labelled("讨论树画布") {
			t.Error("still open")
		}
	}
	r = newRig(t, 390, 844, nil)
	r.openTree(fixture.Graph)
	if c := r.canvas(); !near(c.X, 0, 0.5) || !near(c.W, 390, 0.5) {
		t.Errorf("canvas %+v in a narrow window", c)
	}
	r.has("3 个阶段 · 5 条发言", false)
	r.has("点击节点跳转发言 · 滚轮/拖动平移 · Ctrl/⌘+滚轮缩放", false)
}

func TestGraphStates(t *testing.T) {
	r := newRig(t, 1200, 900, nil)
	r.openTree(fixture.Graph)
	r.has("胜出", true)
	r.has("失败", true)
	r.has("需要你决定", true)
	r.has("三位评审", true)
	if !r.labelled("所选节点") && r.labelled("取消选中") {
		t.Error("a bar shows with a mouse")
	}
}

func TestCard(t *testing.T) {
	var card *ui.Signal[*Card]
	var trees, files []string
	r := newRig(t, 800, 700, func(r *rig) {
		r.bare = true
		card = ui.NewSignalFunc[*Card](&Card{}, nil)
		r.extra = func() { ui.DynamicOn(card.Get, func(c *Card) { c.Show() }) }
	})
	set := func(c Card) {
		ui.Untrack(func() int { card.Set(&c); return 0 })
		r.tt.Frame()
	}
	g := &nodev1.DiscussionGraph{Stages: []string{"独立盲答", "交叉质询", "主席总结"}, ActiveStage: 1, EntryCount: 4, Artifacts: []string{"/data/docs/INDEX.md"}}
	base := Card{Graph: g, Title: "讨论树", Button: "查看讨论树", Open: func(*nodev1.DiscussionGraph) { trees = append(trees, "open") }}
	set(base)
	for _, text := range []string{"讨论树", "3 个阶段 · 4 条发言", "独立盲答", "交叉质询", "主席总结", "产出：", "INDEX.md"} {
		r.has(text, true)
	}
	// The artifacts only name the files, where the card cannot open them.
	if r.labelled("/data/docs/INDEX.md") {
		t.Error("an artifact opens nothing, and takes clicks")
	}
	r.click("查看讨论树")
	if len(trees) != 1 {
		t.Errorf("trees %v", trees)
	}
	base.OpenFile = func(path string) { files = append(files, path) }
	set(base)
	r.click("/data/docs/INDEX.md")
	if len(files) != 1 || files[0] != "/data/docs/INDEX.md" {
		t.Errorf("files %v", files)
	}
	// The flow preview's card: a note, loading, then a failure that takes the graph's place.
	set(Card{Title: "流程预览", Note: "示意，实际以讨论为准", Loading: true, Button: "查看流程图"})
	r.has("正在生成流程预览…", true)
	r.has("示意，实际以讨论为准", true)
	r.has("查看流程图", false)
	set(Card{Graph: g, Error: "流程脚本出错", Title: "流程预览", Button: "查看流程图"})
	r.has("流程脚本出错", true)
	r.has("独立盲答", false)
	r.has("查看流程图", false)
	set(Card{Title: "讨论树"})
	r.has("讨论树", true)
	r.has("正在生成流程预览…", false)
}

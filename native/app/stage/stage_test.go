package stage

// The split stage and the panes beside each session, as a user sees them:
//
//  1. Going to a session's route shows it in the focused pane; focusing
//     another pane goes to its route (TestRouteAndFocusedPaneFollowEachOther).
//  2. split.right splits the focused pane with a draft of a new session and
//     focuses it, which goes Home; split.close closes it; a fourth pane is the
//     most (TestSplitShortcutsSplitAndCloseUpToFour).
//  3. The pane's "分屏与面板" menu splits it down and closes it, closing
//     disabled with one pane; a stage under 900 shows the focused pane alone,
//     without the menu (TestSplitMenuAndNarrowStage).
//  4. Dragging the line between two panes moves it, each side keeping its
//     least, and the split keeps the ratio as the drag ends; an arrow key moves
//     it 16 (TestDraggingTheLineResizes).
//  5. A session's row dropped on the right of a pane splits it with the
//     session, nothing changing before the drop; dropped in the middle, the
//     pane shows it instead (TestDroppingASessionSplitsOrReplaces).
//  6. A session deleted, or a node gone, takes its panes away, and the
//     model's reset leaves one draft (TestDeletedSessionAndResetForgetPanes).
//  7. A session not there shows a spinner while connecting, then
//     "找不到这个会话" with a way home (TestMissingSession).
//  8. A change of a session shown remakes no pane (TestSessionChangeRemakesNoPane).
//  9. The work rail's toggle opens the "新标签页" launcher with no panes, sends
//     the panes away and back with some, the toggle moving into the rightmost
//     column's header while they dock (TestAreaToggleOpensLauncherAndParks).
// 10. A pane's tab shows it, its button or a middle click closes it, its menu
//     maximizes it (TestPaneTabsSwitchAndClose).
// 11. A maximized pane covers the chat; "还原" and Escape restore it, Escape in
//     the focused pane only (TestMaximizeAndEscape).
// 12. "拆分到右侧新列" makes a second column; too narrow for both, one floats
//     over the chat, and a press beside it sends it away
//     (TestColumnsDockOrFloat).
// 13. Dragging a column's line widens it, which the layout keeps
//     (TestDraggingAColumnWidensIt).
// 14. A terminal switched away from stays mounted for three minutes, then
//     goes (TestRetainedPaneStaysMountedForAWhile).
// 15. The panes' shortcuts act on the focused pane of a split
//     (TestPaneShortcutsActOnTheFocusedPane).
// 16. The launcher searches the workspace's files, Enter opening the one
//     chosen in the files pane; a URL offers the browser; a card opens its pane
//     (TestLauncherSearchesAndOpens).
// 16a. The launcher lists the workspace's scripts, each tagged with where it
//     comes from and running when clicked, and the knowledge card tells the
//     notes and the todos (TestLauncherListsScriptsAndKnowledge).
// 17. On a phone a pane shows alone in a full-screen sheet, which "返回" leaves;
//     the header's menu opens panes (TestPhoneShowsOnePaneInASheet).
// 18. On a phone a swipe right pulls the sidebar out, following the finger,
//     and let go past half it stays; a swipe left pulls the panes out; one from
//     the screen's edge does nothing (TestSwipesPullTheDrawers).
// 19. On a phone the session tabs hold the parent and the children; closing
//     the current tab goes to its neighbour, "清空其他" leaves it alone
//     (TestPhoneSessionTabs).
// 20. On a laptop panes coming fold the sidebar away, and it comes back as
//     they go (TestPanesFoldTheSidebarOnALaptop).
// 21. Entering a split of several panes sends a session's panes away
//     (TestEnteringASplitSendsPanesAway).
// 23. A dev server whose name is too long for its row shows it cut short,
//     the workspace beside it still showing (TestLauncherLongServerNameKeepsWorkspace).
// 24. A maximized Git pane viewing the session's own work tree has the
//     composer float over it, the pane leaving room for it at the end of
//     its views; viewing another work tree or restored, the composer is
//     the chat's again (TestMaximizedGitPaneFloatsTheComposer).

import (
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// longServer is a dev server's name too long for its row.
const longServer = "a-development-server-with-a-name-far-too-long-to-fit-in-its-row-of-the-launcher-at-all"

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "stage-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var (
	s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}
	s2 = state.SessionKey{Node: "mac-mini", Session: "s2"}
	s3 = state.SessionKey{Node: "mac-mini", Session: "s3"}
)

const scope1 = "mac-mini/sessions/s1"

// spy is the sample actions, which tell the views that keep state of their
// own of the nodes' events as a test says.
type spy struct {
	state.Actions
	events  []func(string, *nodev1.Event)
	reloads []func(string, bool)
}

func (sp *spy) OnNodeEvent(fn func(string, *nodev1.Event)) func() {
	sp.events = append(sp.events, fn)
	return func() {}
}

func (sp *spy) OnNodeReloaded(fn func(string, bool)) func() {
	sp.reloads = append(sp.reloads, fn)
	return func() {}
}

func (sp *spy) event(node string, ev *nodev1.Event) {
	for _, fn := range sp.events {
		fn(node, ev)
	}
}

func (sp *spy) reloaded(node string, gone bool) {
	for _, fn := range sp.reloads {
		fn(node, gone)
	}
}

// rig is the stage over the sample data, with hooks standing for the views of
// other packages.
type rig struct {
	t    *testing.T
	tt   *ui.Tester
	m    *state.App
	n    *nav.Nav
	sp   *layout.Split
	ps   *layout.Panes
	open *ui.Signal[bool]
	// drawer is the phone's sidebar drawer, and urls what the launcher sent
	// the browser.
	drawer *ui.Signal[bool]
	urls   []string
	// ran counts the runs of the launcher's script.
	ran int
	spy *spy
}

func newRig(t *testing.T, w, h float32, extra func()) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey} {
			st.Local.Remove(k)
		}
		st.Session.Remove(tabsKey)
		st.Session.Remove(dismissedKey)
		r.m, r.n = state.New(), nav.Use()
		r.spy = &spy{Actions: fixture.NewInstant(r.m)}
		act := r.spy
		r.sp, r.ps = layout.UseSplit(), panes.Use()
		r.open, r.drawer = ui.NewSignal(true), ui.NewSignal(false)
		Keep(r.m, act)
		hooks := Hooks{
			Hooks: panes.Hooks{
				Sidebar: panes.Sidebar{
					Away: func() bool { return !r.open.Get() }, Open: r.open.Get, Fold: r.open.Set, Drawer: r.drawer.Set,
					Trigger: func() { ui.Button("显示侧栏").OnClick(func() { r.open.Set(true) }) },
				},
				Pill:      func(se *state.Session) { ui.Text("状态") },
				OpenURL:   func(_ panes.Props, url string) { r.urls = append(r.urls, url) },
				Knowledge: func(panes.Props) func() string { return func() string { return "2 笔记 · 1 项目待办" } },
				Servers: func(panes.Props) func() []panes.Server {
					return func() []panes.Server { return []panes.Server{{Name: longServer, Port: 5173, Secondary: "trizano"}} }
				},
				Scripts: func(panes.Props) []panes.Script {
					return []panes.Script{{Name: "跑测试", Command: "go test ./...", Source: "仓库", Icon: icon.Play, Run: func() { r.ran++ }}}
				},
			},
			Header: func(key state.SessionKey, pane *Pane, trailing func()) {
				ui.Row().Style(s.Height(theme.TopBar)).Children(func() {
					ui.Text("头部 " + key.Session)
					ui.Spacer()
					trailing()
				})
			},
			Timeline:   func(key state.SessionKey) { ui.Text("时间线 " + key.Session).Style(s.Grow(1)) },
			Composer:   func(key state.SessionKey) { ui.Text("输入框") },
			NewSession: func(_ layout.Hints, pane *Pane, _ func(state.SessionKey)) { ui.Text("新建会话"); Menu(pane) },
		}
		r.n.View(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				extra()
				View(r.m, act, hooks)
			})
		})
		ui.Show(r.drawer, func() {
			panes.Drawer(panes.Left, "侧栏", s.Width(300), func() { r.drawer.Set(false) }, func() { ui.Text("会话列表") })
		})
		keys.Root()
		overlay.Root()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := r.tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		r.tt.Close()
	})
	return r
}

func (r *rig) go_(key state.SessionKey) {
	r.n.Go(nav.SessionOf(key))
	r.tt.Frame()
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

func (r *rig) at(want string) {
	r.t.Helper()
	if got := r.n.Current().String(); got != want {
		r.t.Fatalf("at %q, want %q", got, want)
	}
}

func (r *rig) has(text string, want bool) {
	r.t.Helper()
	if r.tt.HasText(text) != want {
		r.t.Fatalf("%q shown: %v, want %v; texts %q", text, !want, want, r.tt.Texts())
	}
}

// shows reports whether text shows, which a pane maximized over it hides.
func (r *rig) shows(text string) bool {
	_, ok := r.tt.AccessNamed(text)
	return ok
}

func (r *rig) find(label string) ui.Rect {
	r.t.Helper()
	b, ok := r.tt.Find(label)
	if !ok {
		r.t.Fatalf("no %q in %q", label, r.tt.Texts())
	}
	return b
}

func center(b ui.Rect) ui.Point { return ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2} }

func (r *rig) leaves() int { return layout.CountLeaves(r.sp.Root.Peek()) }

func TestRouteAndFocusedPaneFollowEachOther(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.has("时间线 s1", true)
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.tt.Frame()
	r.at("/s/mac-mini/s2")
	r.tt.ClickAt(center(r.find("时间线 s1")))
	r.tt.Frame()
	r.at("/s/mac-mini/s1")
	r.go_(s3)
	if got := r.sp.FocusedContent().SessionKey(); got != s3 || !r.tt.HasText("时间线 s2") {
		t.Fatalf("focused %v; texts %q", got, r.tt.Texts())
	}
	// A session open in another pane is focused there.
	r.go_(s2)
	if r.leaves() != 2 || r.sp.FocusedContent().SessionKey() != s2 {
		t.Errorf("leaves %d, focused %v", r.leaves(), r.sp.FocusedContent())
	}
}

func TestSplitShortcutsSplitAndCloseUpToFour(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.tt.Key(ui.Cmd|ui.Alt, ui.KeyD)
	r.tt.Frame()
	if r.leaves() != 2 {
		t.Fatalf("leaves %d after split.right", r.leaves())
	}
	r.at("/")
	r.has("新建会话", true)
	r.tt.Key(ui.Cmd|ui.Alt|ui.Shift, ui.KeyD)
	r.tt.Key(ui.Cmd|ui.Alt|ui.Shift, ui.KeyD)
	r.tt.Key(ui.Cmd|ui.Alt, ui.KeyD)
	if r.leaves() != layout.MaxPanes {
		t.Fatalf("leaves %d, want the most", r.leaves())
	}
	r.tt.Key(ui.Cmd|ui.Alt, ui.KeyX)
	r.tt.Frame()
	if r.leaves() != 3 {
		t.Errorf("leaves %d after split.close", r.leaves())
	}
}

func TestSplitMenuAndNarrowStage(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.click("分屏与面板")
	r.click("向下分屏")
	if r.leaves() != 2 || r.sp.Root.Peek().Dir != layout.Col {
		t.Fatalf("tree %+v", r.sp.Root.Peek())
	}
	r.click("分屏与面板")
	r.click("关闭面板")
	if r.leaves() != 1 {
		t.Fatalf("leaves %d after closing", r.leaves())
	}
	r.click("分屏与面板")
	if !r.tt.HasText("关闭面板") {
		t.Fatalf("menu: %q", r.tt.Texts())
	}
	r.tt.Key(0, ui.KeyEscape)
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.tt.Resize(800, 900)
	r.has("时间线 s2", true)
	r.has("时间线 s1", false)
	r.has("分屏与面板", false)
}

func TestDraggingTheLineResizes(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.tt.Frame()
	line := center(r.find("调整左右分屏比例"))
	r.tt.Press(line, 0)
	r.tt.MoveTo(ui.Point{X: line.X + 200, Y: line.Y})
	if r.sp.Root.Peek().Ratio != 0.5 {
		t.Fatal("the ratio is kept before the drag ends")
	}
	r.tt.Release(ui.Point{X: line.X + 200, Y: line.Y})
	if got := r.sp.Root.Peek().Ratio; got < 0.62 || got > 0.63 {
		t.Fatalf("ratio %v after a drag of 200 in 1600", got)
	}
	// Past the right pane's least it stops.
	line = center(r.find("调整左右分屏比例"))
	r.tt.Drag(line, ui.Point{X: 1590, Y: line.Y})
	if got := r.sp.Root.Peek().Ratio; got > 1-float64(layout.MinPaneWidth)/1599+1e-9 {
		t.Errorf("ratio %v leaves the right pane under its least", got)
	}
	before := r.sp.Root.Peek().Ratio
	if err := r.tt.Focus("调整左右分屏比例"); err != nil {
		t.Fatal(err)
	}
	r.tt.Key(0, ui.KeyLeft)
	if got := before - r.sp.Root.Peek().Ratio; got < 0.0099 || got > 0.0101 {
		t.Errorf("an arrow moved it by %v", got)
	}
}

func TestDroppingASessionSplitsOrReplaces(t *testing.T) {
	r := newRig(t, 1600, 900, func() {
		ui.Row().Style(s.Gap(40)).Children(func() {
			ui.Text("拖动 s3").Drag(dnd.Session{Key: s3})
			ui.Text("拖动 s2").Drag(dnd.Session{Key: s2})
		})
	})
	r.go_(s1)
	drag := func(label string, to ui.Point) {
		from := center(r.find(label))
		r.tt.Press(from, 0)
		r.tt.MoveTo(ui.Point{X: from.X + 20, Y: from.Y + 20})
		r.tt.MoveTo(to)
	}
	pane := r.find("分屏窗格")
	right := ui.Point{X: pane.X + pane.W - 20, Y: pane.Y + pane.H/2}
	drag("拖动 s3", right)
	if r.leaves() != 1 {
		t.Fatal("split before the drop")
	}
	r.tt.Release(right)
	r.tt.Frame()
	root := r.sp.Root.Peek()
	if r.leaves() != 2 || root.Dir != layout.Row || root.B.Content.SessionKey() != s3 {
		t.Fatalf("tree %+v", root)
	}
	r.at("/s/mac-mini/s3")
	left := center(r.find("时间线 s1"))
	drag("拖动 s2", left)
	r.tt.Release(left)
	r.tt.Frame()
	if root := r.sp.Root.Peek(); r.leaves() != 2 || root.A.Content.SessionKey() != s2 {
		t.Errorf("tree %+v", root)
	}
}

func TestDeletedSessionAndResetForgetPanes(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.sp.OpenBeside("vps", "sessions/s5")
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.tt.Frame()
	r.spy.event("mac-mini", &nodev1.Event{Kind: &nodev1.Event_SessionRemoved{SessionRemoved: &nodev1.SessionRemoved{Name: "sessions/s2"}}})
	r.spy.reloaded("vps", true)
	r.tt.Frame()
	if r.leaves() != 1 || r.sp.FocusedContent().SessionKey() != s1 {
		t.Fatalf("after the deletions: %+v", r.sp.Root.Peek())
	}
	r.m.Reset()
	r.tt.Frame()
	if r.leaves() != 1 || r.sp.FocusedContent().Kind != layout.KindNew {
		t.Errorf("after the reset: %+v", r.sp.Root.Peek())
	}
}

func TestMissingSession(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(state.SessionKey{Node: "mac-mini", Session: "gone"})
	r.has("找不到这个会话", true)
	r.click("返回首页")
	r.at("/")
	r.m.Stream.Set(state.Reconnecting)
	r.go_(state.SessionKey{Node: "mac-mini", Session: "gone"})
	r.has("找不到这个会话", false)
	r.has("加载中", true)
}

func TestSessionChangeRemakesNoPane(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.tt.Frame()
	se := r.m.Session(s2)
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	info.Title = "改了标题"
	before := r.tt.Stats()
	se.Info.Set(info)
	r.tt.Frame()
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
}

func TestAreaToggleOpensLauncherAndParks(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.click("打开右侧面板")
	r.has("新标签页", true)
	r.has("快速打开", true)
	r.click("收起右侧面板")
	r.has("快速打开", false)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	// Docked, the rightmost column's header holds the toggle, the chat's none.
	if b := r.find("收起右侧面板"); b.X < 1000 {
		t.Fatalf("the toggle at %v", b)
	}
	r.click("收起右侧面板")
	r.has("文件", false)
	r.click("展开右侧面板")
	r.has("文件", true)
}

func TestPaneTabsSwitchAndClose(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Terminal)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	r.click("终端")
	if l := r.ps.Layout(scope1); l.Columns[0].Active != layout.Terminal {
		t.Fatalf("active %v", l.Columns[0].Active)
	}
	r.click("关闭终端")
	if layout.IsOpen(r.ps.Layout(scope1), layout.Terminal) {
		t.Fatal("the terminal stays")
	}
	files := center(r.find("文件"))
	r.tt.PressButton(files, 2, 1)
	r.tt.ReleaseButton(files, 2)
	if layout.IsOpen(r.ps.Layout(scope1), layout.Files) {
		t.Fatal("a middle click leaves the files open")
	}
	r.ps.Open(scope1, layout.Diff)
	r.tt.Frame()
	if err := r.tt.RightClick("Git"); err != nil {
		t.Fatal(err)
	}
	r.click("最大化")
	if r.ps.Layout(scope1).Maximized != layout.Diff {
		t.Errorf("maximized %q", r.ps.Layout(scope1).Maximized)
	}
}

func TestMaximizeAndEscape(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	r.click("最大化")
	if r.shows("时间线 s1") {
		t.Fatal("the chat shows under the maximized pane")
	}
	r.click("还原")
	if !r.shows("时间线 s1") {
		t.Fatal("the chat stays covered")
	}
	r.ps.Maximize(scope1, layout.Files)
	r.tt.Frame()
	r.tt.Key(0, ui.KeyEscape)
	if r.ps.Layout(scope1).Maximized != "" {
		t.Fatal("Escape restores nothing")
	}
	// In a split, Escape is the focused pane's.
	r.ps.Maximize(scope1, layout.Files)
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.ps.Maximize(scope1, layout.Files)
	r.tt.Frame()
	r.tt.Key(0, ui.KeyEscape)
	if r.ps.Layout(scope1).Maximized != layout.Files {
		t.Error("Escape in another pane restored it")
	}
}

func TestColumnsDockOrFloat(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Terminal)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	r.click("拆分到右侧新列")
	if n := len(r.ps.Layout(scope1).Columns); n != 2 {
		t.Fatalf("columns %d", n)
	}
	r.has("移到另一列", true)
	// Too narrow for two columns beside the chat, the one panes last went to
	// floats over it.
	r.tt.Resize(950, 900)
	r.tt.Frame()
	r.tt.Frame()
	if r.ps.View(scope1).Mode != layout.ModeOverlay || r.tt.HasText("终端") {
		t.Fatalf("mode %q, texts %q", r.ps.View(scope1).Mode, r.tt.Texts())
	}
	r.tt.ClickAt(ui.Point{X: 50, Y: 450})
	r.tt.Frame()
	if !r.ps.View(scope1).Away {
		t.Error("a press beside the floating column leaves it")
	}
}

func TestDraggingAColumnWidensIt(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	line := center(r.find("调整窗格列宽"))
	r.tt.Drag(line, ui.Point{X: line.X - 100, Y: line.Y})
	if got := r.ps.Layout(scope1).Columns[0].Width; got != 720+100 {
		t.Errorf("width %v, want the 45%% of 1600 and the drag", got)
	}
}

func TestRetainedPaneStaysMountedForAWhile(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Terminal)
	r.ps.Open(scope1, layout.Diff)
	r.tt.Frame()
	r.tt.Advance(panes.RetainFor - time.Second)
	before := r.tt.Stats().Made
	r.click("终端")
	if made := r.tt.Stats().Made - before; made != 0 {
		t.Fatalf("switching back made %d nodes", made)
	}
	r.click("Git")
	r.tt.Advance(panes.RetainFor + time.Second)
	before = r.tt.Stats().Made
	r.click("终端")
	if made := r.tt.Stats().Made - before; made == 0 {
		t.Error("the terminal stayed past its time")
	}
}

func TestPaneShortcutsActOnTheFocusedPane(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.tt.Key(ui.Cmd|ui.Shift, ui.KeyE)
	if !layout.IsOpen(r.ps.Layout(scope1), layout.Files) {
		t.Fatal("pane.files opens no files")
	}
	r.tt.Key(ui.Cmd|ui.Alt, ui.KeyE)
	if r.ps.Layout(scope1).Maximized != layout.Files {
		t.Fatal("pane.maximize")
	}
	r.tt.Key(ui.Cmd|ui.Alt, ui.KeyB)
	if len(r.ps.Layout(scope1).Columns) != 0 {
		t.Fatal("pane.closeAll")
	}
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.tt.Frame()
	r.tt.Key(ui.Cmd|ui.Shift, ui.KeyE)
	if layout.IsOpen(r.ps.Layout(scope1), layout.Files) || !layout.IsOpen(r.ps.Layout("mac-mini/sessions/s2"), layout.Files) {
		t.Error("the shortcut went to the pane not focused")
	}
}

func TestLauncherSearchesAndOpens(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.click("打开右侧面板")
	r.click("终端")
	if !layout.IsOpen(r.ps.Layout(scope1), layout.Terminal) {
		t.Fatal("the card opens no terminal")
	}
	r.ps.OpenLauncher(scope1)
	r.tt.Frame()
	if err := r.tt.Focus("搜索文件或输入 URL"); err != nil {
		t.Fatal(err)
	}
	r.tt.Type("sidebar")
	r.tt.Advance(time.Second)
	r.has("native/app/sidebar/sidebar.go", true)
	r.has("native/app/app.go", false)
	r.tt.Key(0, ui.KeyEnter)
	if f := r.ps.Files("mac-mini/workspaces/trizano"); f.Active != "native/app/sidebar/sidebar.go" || r.ps.Layout(scope1).Columns[0].Active != layout.Files {
		t.Fatalf("files %+v", f)
	}
	r.ps.OpenLauncher(scope1)
	r.tt.Frame()
	if err := r.tt.Focus("搜索文件或输入 URL"); err != nil {
		t.Fatal(err)
	}
	r.tt.Type("example.com")
	r.tt.Advance(time.Second)
	r.has("在浏览器中打开", true)
	r.tt.Key(0, ui.KeyEnter)
	if len(r.urls) != 1 || r.urls[0] != "https://example.com" {
		t.Errorf("urls %q", r.urls)
	}
}

func TestLauncherListsScriptsAndKnowledge(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.OpenLauncher(scope1)
	r.tt.Frame()
	r.has("工作区脚本", true)
	r.has("仓库", true)
	r.has("2 笔记 · 1 项目待办", true)
	r.click("跑测试")
	if r.ran != 1 {
		t.Errorf("the script ran %d times", r.ran)
	}
}

func TestPhoneShowsOnePaneInASheet(t *testing.T) {
	r := newRig(t, 390, 800, func() {})
	r.go_(s1)
	r.click("窗格")
	r.click("文件")
	r.has("这个窗格还在迁移中", true)
	r.click("返回")
	r.has("这个窗格还在迁移中", false)
	if !layout.IsOpen(r.ps.Layout(scope1), layout.Files) {
		t.Error("going back closed the pane")
	}
}

func TestSwipesPullTheDrawers(t *testing.T) {
	r := newRig(t, 390, 800, func() {})
	r.go_(s1)
	mid := center(r.find("时间线 s1")).Y
	// The Tester's fingers tell the window no touch (PointerEvent.Pointer):
	// the pointer of a touch does the swipes.
	r.tt.UsePointer(ui.PointerTouch, 0.5)
	// Each step of the Tester's takes 16 ms: 5 DIPs a step is slow, under
	// the fling.
	swipe := func(from, dx float32) {
		r.tt.Press(ui.Point{X: from, Y: mid}, 0)
		steps := max(dx, -dx) / 5
		for i := float32(1); i <= steps; i++ {
			r.tt.MoveTo(ui.Point{X: from + dx*i/steps, Y: mid})
		}
	}
	lift := func(x float32) {
		r.tt.Release(ui.Point{X: x, Y: mid})
		r.tt.Advance(time.Second)
	}
	swipe(100, 100)
	if !r.drawer.Peek() {
		t.Fatal("a swipe right pulls out no sidebar")
	}
	// It follows from where the swipe took hold, 10 in.
	if b := r.find("侧栏"); b.X+b.W < 89 || b.X+b.W > 91 {
		t.Fatalf("the sidebar's edge at %v, the finger 100 in", b.X+b.W)
	}
	lift(200)
	// A third out, let go slowly: it goes back.
	if r.drawer.Peek() {
		t.Fatal("the sidebar stays a third out")
	}
	swipe(50, 250)
	lift(300)
	if !r.drawer.Peek() {
		t.Fatal("the sidebar let go past half goes back")
	}
	r.drawer.Set(false)
	r.ps.Open(scope1, layout.Files)
	r.ps.SetAway(scope1, true)
	r.tt.Frame()
	swipe(340, -250)
	lift(90)
	if r.ps.View(scope1).Away {
		t.Fatal("a swipe left pulls out no panes")
	}
	r.ps.SetAway(scope1, true)
	r.tt.Frame()
	swipe(10, 200)
	lift(210)
	if r.drawer.Peek() {
		t.Error("a swipe from the screen's edge pulled the sidebar out")
	}
}

func TestPhoneSessionTabs(t *testing.T) {
	r := newRig(t, 390, 800, func() {})
	child := proto.Clone(r.m.Session(s3).Info.Peek()).(*nodev1.Session)
	child.Parent = &nodev1.SessionParent{Session: "sessions/s1"}
	r.m.Session(s3).Info.Set(child)
	r.go_(s2)
	r.go_(s1)
	for _, title := range []string{"修复时间线滚动", "原生界面原型", "整理周报", "子"} {
		r.has(title, true)
	}
	r.click("关闭标签 原生界面原型")
	r.at("/s/mac-mini/s3")
	r.has("清空其他", false)
	r.go_(s1)
	r.has("清空其他", true)
	r.click("清空其他")
	r.has("近期与关联会话", false)
}

func TestPanesFoldTheSidebarOnALaptop(t *testing.T) {
	r := newRig(t, 1280, 800, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	if r.open.Peek() {
		t.Fatal("the sidebar stays beside the panes")
	}
	r.ps.CloseAll(scope1)
	r.tt.Advance(time.Second)
	if !r.open.Peek() {
		t.Error("the sidebar stays folded")
	}
}

func TestEnteringASplitSendsPanesAway(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Files)
	r.tt.Frame()
	r.sp.OpenBeside("mac-mini", "sessions/s2")
	r.tt.Frame()
	if !r.ps.View(scope1).Away {
		t.Error("the panes stay beside a pane of a split")
	}
}

func TestLauncherLongServerNameKeepsWorkspace(t *testing.T) {
	r := newRig(t, 1000, 900, func() {})
	r.go_(s1)
	r.click("打开右侧面板")
	if label, ok := r.tt.Find("trizano"); !ok || label.W < 10 {
		t.Errorf("workspace label %v", label)
	}
}

func TestMaximizedGitPaneFloatsTheComposer(t *testing.T) {
	r := newRig(t, 1600, 900, func() {})
	r.go_(s1)
	r.ps.Open(scope1, layout.Diff)
	r.ps.Maximize(scope1, layout.Diff)
	r.tt.Frame()
	r.tt.Frame()
	if r.shows("时间线 s1") || !r.shows("输入框") {
		t.Fatalf("the chat shows %v, the composer %v", r.shows("时间线 s1"), r.shows("输入框"))
	}
	if rc, _ := r.tt.Find("输入框"); rc.Y < 700 {
		t.Errorf("the composer is at %v, not along the bottom", rc)
	}
	if r.ps.View(scope1).Float <= 0 {
		t.Error("the pane leaves no room for the composer")
	}
	// Another work tree's changes are not the session's to ask about.
	other := "/elsewhere"
	r.ps.ShowGit(scope1, layout.GitChanges, &other)
	r.tt.Frame()
	if r.shows("输入框") || r.ps.View(scope1).Float != 0 {
		t.Error("the composer floats over another work tree")
	}
	r.ps.Maximize(scope1, "")
	r.tt.Frame()
	if !r.shows("输入框") || !r.shows("时间线 s1") || r.ps.View(scope1).Float != 0 {
		t.Error("the composer did not go back to the chat")
	}
}

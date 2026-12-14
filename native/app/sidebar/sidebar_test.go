package sidebar

// The sidebar's behavior, as the web's, a test each:
//
//  1. The brand goes Home, the toggle runs the sidebar's command, the pages
//     go to their routes and the one shown is marked, the machines' entry
//     counts those online while some are not, and the search runs the
//     command palette's command.
//  2. Clicking the grouping's name folds the whole list away, keeping its
//     room; clicking it again brings it back.
//  3. The filter menu sorts by creation and groups by status, a setting
//     each, and stays open as it does; the idle group starts folded.
//  4. Hiding a status narrows the list, and the menu's reset shows it all
//     again.
//  5. Folding every folder keeps the session shown on its own line, and
//     unfolding brings the others back.
//  6. Marking all read marks the sessions that finished unseen, and the
//     entry then counts none.
//  7. A machine's name folds its workspaces, and its head then shows the
//     state of what it holds that is most urgent.
//  8. A workspace folds, and lists its first six sessions until 更多.
//  9. A row says what its session waits on (once its timeline tells),
//     that it failed, how long its turn has run, second by second, or how
//     long ago it changed, which the time setting hides.
// 10. The settings show a row's machine, workspace and branch on a second
//     line.
// 11. A delegated child hangs open under its parent while it runs, folds by
//     hand to a count, and goes as the setting hides children.
// 12. Archiving from a row's button offers to undo in the footer; with the
//     setting, the first click asks and the question goes after 3 s.
// 13. Mod+Z undoes the archive on offer, which goes after 3 s by itself.
// 14. While the sidebar is away, archiving offers the undo in a toast.
// 15. A row's menu has the web's actions; pinning puts the session on the
//     shelf, which tells its place, and unpinning takes it off.
//     The row's hover button pins and unpins as the menu does.
// 16. Renaming in place keeps what Enter ends, and Escape keeps the title.
// 17. A double click renames only the row already shown.
// 18. Deleting asks first as the setting says, or deletes at once.
// 19. A terminal's row opens it, and closing it asks while it runs, then
//     leaves its page.
// 20. An offline machine says when it was last seen, in the time format.
// 21. The footer opens the settings, says the connection is down, and
//     offers the hub's upgrade.
// 22. A row drags its session within the window.
// 23. A change in one session remakes no row.
// 24. An empty list says why, and with no machine offers to add one.
// 25. An action that fails says what and why.
// 26. While the sidebar is away, its clocks and pulses draw no frame, and as
//     it shows again its rows tell the time they would have.

import (
	"os"
	"testing"
	"time"

	connectrpc "connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sidebar-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// bench is the sidebar over the sample data, beside a page.
type bench struct {
	t     *testing.T
	tt    *ui.Tester
	c     *ui.Context
	m     *state.App
	act   state.Actions
	nav   *nav.Nav
	set   *settings.Settings
	seen  *seen.Seen
	shown *ui.Signal[bool]
	split *layout.Split
	// hooks are the hooks called, and the commands run.
	hooks []string
}

// open shows the sidebar over the samples, with fixture.Sidebar's when
// more, and with extra made beside it.
func open(t *testing.T, more bool, extra func(b *bench)) *bench {
	b := &bench{t: t}
	b.tt = ui.NewTesterWith(func() {
		theme.Use()
		// What earlier tests stored stays out of this one.
		store.Use().Local.Remove("trizano:seen:vps/s5")
		b.c, b.m, b.nav, b.set, b.seen = ui.Current(), state.New(), nav.Use(), settings.Use(), seen.Use()
		b.set.Reset()
		b.act = fixture.NewInstant(b.m)
		b.shown = ui.NewSignal(true)
		b.split = layout.UseSplit()
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(theme.SidebarWidth), s.MinHeight(0)).Children(func() {
				View(b.m, b.act, b.testHooks())
			})
			if extra != nil {
				extra(b)
			}
		})
		keys.Handle(keys.SidebarToggle, func() { b.hooks = append(b.hooks, "sidebar.toggle") })
		keys.Handle(keys.PaletteToggle, func() { b.hooks = append(b.hooks, "palette.toggle") })
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
		// The sessions' actions are the session page's.
		session.Host(b.m, b.act, session.Hooks{})
	}, 1200, 1100, ui.TesterOptions{Now: time.Now()})
	b.tt.SetLocale(theme.Locale)
	t.Cleanup(b.tt.Close)
	b.tt.Frame()
	if more {
		fixture.Sidebar(b.m, b.c.Now())
		b.tt.Frame()
	}
	return b
}

func (b *bench) testHooks() Hooks {
	note := func(name string) { b.hooks = append(b.hooks, name) }
	return Hooks{
		Shown:          b.shown.Get,
		OpenIn:         func(node, path string) { note("open " + path) },
		Knowledge:      func(node string, ws *nodev1.Workspace) { note("knowledge " + ws.GetTitle()) },
		Import:         func(node string, ws *nodev1.Workspace) { note("import " + ws.GetTitle()) },
		Scripts:        func(node string, ws *nodev1.Workspace) { note("scripts " + ws.GetTitle()) },
		TerminalWindow: func(node, terminal string) { note("window " + terminal) },
	}
}

func (b *bench) click(label string) {
	b.t.Helper()
	if err := b.tt.Click(label); err != nil {
		b.t.Fatalf("click %q: %v; texts %q", label, err, b.tt.Texts())
	}
	b.tt.Frame()
}

func (b *bench) rightClick(label string) {
	b.t.Helper()
	if err := b.tt.RightClick(label); err != nil {
		b.t.Fatalf("right click %q: %v", label, err)
	}
	b.tt.Frame()
}

func (b *bench) hover(label string) {
	b.t.Helper()
	if err := b.tt.Hover(label); err != nil {
		b.t.Fatalf("hover %q: %v", label, err)
	}
	b.tt.Frame()
}

// shows reports whether an element shows label: in sight, not folded away.
func (b *bench) shows(label string) bool {
	_, ok := b.tt.Find(label)
	return ok
}

func (b *bench) want(labels ...string) {
	b.t.Helper()
	for _, l := range labels {
		if !b.shows(l) {
			b.t.Fatalf("no %q in %q", l, b.tt.Texts())
		}
	}
}

func (b *bench) wantNo(labels ...string) {
	b.t.Helper()
	for _, l := range labels {
		if b.shows(l) {
			b.t.Fatalf("%q shows", l)
		}
	}
}

func (b *bench) at(route string) {
	b.t.Helper()
	if got := b.nav.Current().String(); got != route {
		b.t.Fatalf("at %q, want %q", got, route)
	}
}

// y is where an element shows, from the top.
func (b *bench) y(label string) float32 {
	b.t.Helper()
	r, ok := b.tt.Find(label)
	if !ok {
		b.t.Fatalf("no %q", label)
	}
	return r.Y
}

func (b *bench) session(node, id string) *state.Session {
	return b.m.Session(state.SessionKey{Node: node, Session: id})
}

func TestHeadAndPagesGoWhereTheyName(t *testing.T) {
	b := open(t, false, nil)
	b.nav.Go(nav.Route{Page: nav.Usage})
	b.click("Trizano")
	b.at("/")
	b.click("收起侧边栏")
	for _, p := range []struct{ label, route string }{{"用量统计", "/usage"}, {"机器节点", "/machines"}, {"新会话", "/"}} {
		b.click(p.label)
		b.at(p.route)
	}
	b.want("2/5")
	b.click("搜索")
	if want := []string{"sidebar.toggle", "palette.toggle"}; len(b.hooks) != 2 || b.hooks[0] != want[0] || b.hooks[1] != want[1] {
		t.Errorf("ran %q, want %q", b.hooks, want)
	}
}

func TestGroupNameFoldsTheWholeList(t *testing.T) {
	b := open(t, false, nil)
	settingsAt := b.y("设置")
	b.click("机器")
	// The rows go at once, not fading as a group (list.go).
	if b.tt.Animating() {
		t.Error("the rows fade")
	}
	// Folded away, the rows take neither the pointer nor assistive technology.
	if _, ok := b.tt.AccessNamed("原生界面原型"); ok || b.tt.Click("原生界面原型") == nil {
		t.Fatal("the rows show")
	}
	if b.y("设置") != settingsAt {
		t.Error("the footer moved")
	}
	b.click("机器")
	if _, ok := b.tt.AccessNamed("原生界面原型"); !ok {
		t.Fatal("the rows stay away")
	}
}

func TestFilterMenuSortsAndRegroups(t *testing.T) {
	b := open(t, true, nil)
	// s5, made long ago, changed last of the site's.
	if b.y("部署脚本") > b.y("旧会话 1") {
		t.Fatal("s5 is not first by activity")
	}
	b.click("筛选与分组")
	b.click("排序")
	b.click("创建时间")
	if b.set.SessionSort.Peek() != settings.SortCreated {
		t.Fatal("not sorted by creation")
	}
	b.click("分组")
	b.click("状态")
	if g := b.set.SidebarGroup.Peek(); g != settings.GroupStatus {
		t.Fatalf("grouped by %q", g)
	}
	// The menu stays open, on the groupings.
	b.want("工作区")
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	b.want("需要处理", "工作中", "空闲")
	// Idle is folded at first.
	b.wantNo("旧会话 1")
	b.click("空闲")
	// s5 is the last of nine made, past the first six.
	b.want("旧会话 5")
	b.wantNo("部署脚本")
}

func TestStatusFilterNarrowsAndResets(t *testing.T) {
	b := open(t, false, nil)
	b.click("筛选与分组")
	b.wantNo("重置")
	b.click("状态")
	b.click("需要处理")
	b.want("重置")
	b.wantNo("整理周报")
	b.click("重置")
	b.want("整理周报")
	b.wantNo("重置")
}

func TestFoldAllKeepsTheShownSession(t *testing.T) {
	b := open(t, false, nil)
	b.nav.Go(nav.SessionOf(state.SessionKey{Node: "mac-mini", Session: "s1"}))
	b.tt.Frame()
	b.click("筛选与分组")
	b.click("全部收起")
	b.want("全部展开", "原生界面原型")
	b.wantNo("修复时间线滚动", "整理周报", "部署脚本")
	b.click("全部展开")
	b.want("修复时间线滚动", "部署脚本")
}

func TestMarkAllReadMarksTheUnseen(t *testing.T) {
	b := open(t, true, nil)
	b.seen.Mark(state.SessionKey{Node: "vps", Session: "s5"}, 3)
	b.tt.Frame()
	disabled := func() bool {
		a, ok := b.tt.AccessNamed("全部标为已读")
		if !ok {
			t.Fatal("no 全部标为已读")
		}
		return a.Disabled
	}
	b.click("筛选与分组")
	if disabled() {
		t.Fatal("nothing to mark")
	}
	b.click("全部标为已读")
	if b.seen.Unseen(b.session("vps", "s5")) {
		t.Fatal("s5 stays unseen")
	}
	b.click("筛选与分组")
	if !disabled() {
		t.Error("still something to mark")
	}
}

func TestMachineFoldsAndTellsWhatItHolds(t *testing.T) {
	b := open(t, false, nil)
	b.click("Mac mini")
	b.wantNo("trizano", "原生界面原型")
	b.want("有待处理会话", "部署脚本")
	b.click("Mac mini")
	b.want("trizano", "原生界面原型")
	b.wantNo("有待处理会话")
}

func TestWorkspaceFoldsAndListsMoreThanSix(t *testing.T) {
	b := open(t, true, nil)
	b.want("旧会话 5", "更多")
	b.wantNo("旧会话 6")
	b.click("更多")
	b.want("旧会话 6", "收起")
	b.click("收起")
	b.wantNo("旧会话 6")
	b.click("site")
	b.wantNo("部署脚本", "更多")
	b.click("site")
	b.want("部署脚本")
}

func TestNavigatePastMoreScrollsSessionIntoView(t *testing.T) {
	b := open(t, true, nil)
	b.tt.Resize(1200, 480)
	b.tt.Frame()
	b.wantNo("旧会话 6")
	b.nav.Go(nav.SessionOf(b.session("vps", "o6").Key))
	b.tt.Frame()
	list, found := b.tt.Find("会话")
	line, shown := b.tt.Find("旧会话 6")
	if !found || !shown || line.Y < list.Y || line.Y+line.H > list.Y+list.H {
		t.Fatalf("session %v in list %v, found %v, shown %v", line, list, found, shown)
	}
}

func TestRowsSayWhatWaitsAndHowLong(t *testing.T) {
	b := open(t, true, nil)
	b.want("待处理", "失败", "1m 35s", "2时")
	// The clock of seconds ticks from the first running row, s2's, made a
	// frame before c1's.
	b.tt.Advance(2 * time.Second)
	b.want("1m 36s")
	// Its timeline tells it waits for an answer.
	b.act.Watch(state.SessionKey{Node: "mac-mini", Session: "s3"})
	b.tt.Frame()
	b.tt.Frame()
	b.want("待回答")
	b.wantNo("待处理")
	b.set.SidebarShowTime.Set(false)
	b.tt.Frame()
	b.wantNo("2时")
	b.want("1m 36s")
}

func TestAwayRowsDrawNothing(t *testing.T) {
	b := open(t, true, nil)
	b.want("1m 35s")
	b.shown.Set(false)
	b.tt.Frame()
	frames := b.tt.Stats().Frames
	b.tt.Advance(3 * time.Second)
	if n := b.tt.Stats().Frames - frames; n != 0 {
		t.Errorf("away for 3 s, the sidebar drew %d frames", n)
	}
	b.want("1m 35s")
	b.shown.Set(true)
	b.tt.Frame()
	b.want("1m 38s")
}

func TestRowsShowPlaceAndBranchBySetting(t *testing.T) {
	b := open(t, true, nil)
	b.wantNo("Mac mini / trizano", "feat/native")
	b.set.SidebarShowMachine.Set(true)
	b.set.SidebarShowWorkspace.Set(true)
	b.set.SidebarShowBranch.Set(true)
	b.tt.Frame()
	b.want("Mac mini / trizano", "feat/native", "VPS / site")
	b.set.SidebarShowMachine.Set(false)
	b.set.SidebarShowWorkspace.Set(false)
	b.tt.Frame()
	b.wantNo("Mac mini / trizano", "VPS / site")
	b.want("feat/native")
}

func TestPointerOnATreeDarkensItsRails(t *testing.T) {
	b := open(t, true, nil)
	b.tt.Advance(time.Second)
	// The rail down the parent's children, at the child's row.
	rail := func() (dark uint32) {
		img := b.tt.Image()
		row, _ := b.tt.Find("调研虚拟列表")
		y, left := int(row.Y)+4, int(row.X+railX(0))
		dark = 3 * 255
		for x := left - 1; x <= left+1; x++ {
			c := img.RGBAAt(x, y)
			dark = min(dark, uint32(c.R)+uint32(c.G)+uint32(c.B))
		}
		return dark
	}
	rest := rail()
	b.hover("原生界面原型")
	b.tt.Advance(time.Second)
	if warm := rail(); warm == rest {
		t.Errorf("the rail stays as it was: %d", warm)
	}
	b.hover("修复时间线滚动")
	b.tt.Advance(time.Second)
	if rail() != rest {
		t.Error("the rail stays dark off its tree")
	}
}

func TestChildrenHangUnderTheirParent(t *testing.T) {
	b := open(t, true, nil)
	if b.y("调研虚拟列表") <= b.y("原生界面原型") || b.y("调研虚拟列表") >= b.y("修复时间线滚动") {
		t.Fatal("the child is not under its parent")
	}
	b.hover("原生界面原型")
	b.click("折叠子会话")
	b.wantNo("调研虚拟列表")
	b.hover("原生界面原型")
	b.click("展开子会话")
	b.want("调研虚拟列表")
	b.set.HideChildSessions.Set(true)
	b.tt.Frame()
	b.wantNo("调研虚拟列表", "折叠子会话")
}

func TestArchiveOffersUndoInTheFooter(t *testing.T) {
	b := open(t, false, nil)
	b.hover("部署脚本")
	b.click("归档")
	b.wantNo("部署脚本")
	b.want("已归档“部署脚本”")
	b.click("撤销")
	b.want("部署脚本")
	b.wantNo("已归档“部署脚本”")

	b.set.ConfirmArchive.Set(true)
	b.tt.Frame()
	b.hover("部署脚本")
	b.click("归档")
	b.want("确认归档", "部署脚本")
	b.tt.Advance(confirmFor)
	b.wantNo("确认归档")
	b.hover("部署脚本")
	b.click("归档")
	b.click("确认归档")
	b.wantNo("部署脚本")
}

func TestUndoShortcutAndExpiry(t *testing.T) {
	b := open(t, false, nil)
	b.hover("部署脚本")
	b.click("归档")
	b.tt.Key(ui.Cmd, ui.KeyZ)
	b.tt.Frame()
	b.want("部署脚本")
	b.hover("部署脚本")
	b.click("归档")
	// The offer's time is the model's, on the wall clock.
	time.Sleep(model.UndoDuration + 100*time.Millisecond)
	b.tt.Frame()
	b.wantNo("已归档“部署脚本”")
	b.tt.Key(ui.Cmd, ui.KeyZ)
	b.tt.Frame()
	b.wantNo("部署脚本")
}

func TestArchiveOffersAToastWhileAway(t *testing.T) {
	b := open(t, false, nil)
	b.shown.Set(false)
	b.tt.Frame()
	b.rightClick("部署脚本")
	b.click("归档")
	b.want("已归档「部署脚本」")
	b.click("撤销")
	b.want("部署脚本")
}

func TestRowButtonPinsAndUnpins(t *testing.T) {
	b := open(t, false, nil)
	b.hover("部署脚本")
	b.click("置顶")
	b.want("VPS / site")
	if b.y("部署脚本") > b.y("Mac mini") {
		t.Fatal("the pinned session is not on the shelf")
	}
	b.hover("部署脚本")
	b.click("取消置顶")
	b.wantNo("VPS / site")
}

func TestRowMenuPinsAndUnpins(t *testing.T) {
	b := open(t, false, nil)
	b.rightClick("部署脚本")
	b.want("重命名", "AI 重新生成标题", "在右侧分屏打开", "置顶", "归档", "复制会话 ID", "复制工作目录", "在 VS Code 中打开", "在终端打开原版 CLI", "删除会话")
	b.click("置顶")
	b.want("置顶", "VPS / site")
	if b.y("部署脚本") > b.y("Mac mini") {
		t.Fatal("the pinned session is not on the shelf")
	}
	b.rightClick("部署脚本")
	b.click("在右侧分屏打开")
	b.rightClick("部署脚本")
	b.click("取消置顶")
	b.wantNo("VPS / site")
	if layout.FindSessionLeaf(b.split.Root.Peek(), "vps", "sessions/s5") == nil {
		t.Error("the session is in no pane of the split")
	}
}

func TestRenameInPlace(t *testing.T) {
	b := open(t, false, nil)
	b.rightClick("部署脚本")
	b.click("重命名")
	if !b.tt.Focused("会话标题") {
		t.Fatal("the field has no focus")
	}
	b.tt.Type("发布脚本")
	b.tt.Key(0, ui.KeyEnter)
	b.tt.Frame()
	b.want("发布脚本")
	b.wantNo("会话标题")
	b.rightClick("发布脚本")
	b.click("重命名")
	b.tt.Type("别的")
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	b.want("发布脚本")
	b.wantNo("别的", "会话标题")
}

func TestDoubleClickRenamesOnlyTheRowShown(t *testing.T) {
	b := open(t, false, nil)
	double := func() {
		r, ok := b.tt.Find("修复时间线滚动")
		if !ok {
			t.Fatal("no s2")
		}
		b.tt.ClickCount(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 1)
		b.tt.ClickCount(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 2)
		b.tt.Frame()
	}
	double()
	b.at("/s/mac-mini/s2")
	b.wantNo("会话标题")
	double()
	b.want("会话标题")
}

func TestDeleteAsksBySetting(t *testing.T) {
	b := open(t, false, nil)
	b.rightClick("部署脚本")
	b.click("删除会话")
	b.want("删除会话「部署脚本」？")
	b.click("删除")
	b.wantNo("部署脚本")
	b.set.ConfirmDelete.Set(false)
	b.tt.Frame()
	b.rightClick("整理周报")
	b.click("删除会话")
	b.wantNo("整理周报", "删除会话「整理周报」？")
}

func TestTerminalRowOpensAndCloses(t *testing.T) {
	b := open(t, false, nil)
	b.click("zsh")
	b.at("/t/mac-mini/t1")
	b.hover("zsh")
	b.click("关闭终端 zsh")
	b.want("关闭终端「zsh」？")
	b.click("关闭")
	b.wantNo("zsh")
	b.at("/")
}

func TestOfflineMachineSaysWhenItWasSeen(t *testing.T) {
	b := open(t, true, nil)
	b.want("离线 · 上次在线于 09:05")
	b.set.TimeFormat.Set(settings.Time12h)
	b.tt.Frame()
	b.want("离线 · 上次在线于 上午9:05")
}

// A machine whose state did not load says so on its head, where a press
// loads it again.
func TestMachineThatDidNotLoadOffersToRetry(t *testing.T) {
	b := open(t, false, nil)
	b.wantNo("加载失败 · 重试")
	n := b.m.Nodes.Peek()[0]
	n.LoadError.Set(connectrpc.NewError(connectrpc.CodeResourceExhausted, "message is larger than configured max 4194304"))
	b.tt.Frame()
	b.want("加载失败 · 重试")
	b.click("加载失败 · 重试")
	b.wantNo("加载失败 · 重试")
	if n.LoadError.Peek() != nil {
		t.Errorf("still %v", n.LoadError.Peek())
	}
}

func TestFooterOpensSettingsAndTellsTheHub(t *testing.T) {
	b := open(t, false, nil)
	b.click("设置")
	b.at("/?settings=general")
	b.wantNo("重连中…")
	b.m.Stream.Set(state.Reconnecting)
	b.m.HubUpdate.Set(&hubv1.HubUpdate{CurrentVersion: "0.13.0", AvailableVersion: "0.14.0"})
	b.tt.Frame()
	b.want("重连中…")
	b.click("Hub 可升级到 0.14.0")
	b.at("/?settings=about")
}

func TestRowDragsItsSession(t *testing.T) {
	var got state.SessionKey
	b := open(t, false, func(b *bench) {
		ui.Box().Style(s.Grow(1)).Label("落点").OnDrop(func(v dnd.Session, _ ui.Point) { got = v.Key })
	})
	from, _ := b.tt.Find("部署脚本")
	to, _ := b.tt.Find("落点")
	b.tt.Press(ui.Point{X: from.X + 8, Y: from.Y + 8}, 0)
	b.tt.MoveTo(ui.Point{X: from.X + 16, Y: from.Y + 16})
	b.tt.MoveTo(ui.Point{X: to.X + 20, Y: to.Y + 20})
	b.tt.Release(ui.Point{X: to.X + 20, Y: to.Y + 20})
	if got != (state.SessionKey{Node: "vps", Session: "s5"}) {
		t.Errorf("dropped %v", got)
	}
}

func TestOneSessionChangeRemakesNoRow(t *testing.T) {
	b := open(t, false, nil)
	se := b.session("mac-mini", "s3")
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	info.Title, info.Attention, info.State = "整理月报", false, nodev1.SessionState_SESSION_STATE_FAILED
	before := b.tt.Stats()
	se.Info.Set(info)
	b.tt.Frame()
	if made := b.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
	b.want("整理月报")
}

func TestEmptyListsSayWhy(t *testing.T) {
	b := open(t, false, nil)
	b.set.SidebarGroup.Set(settings.GroupWorkspace)
	b.tt.Frame()
	b.click("筛选与分组")
	b.click("状态")
	for _, c := range []string{"需要处理", "工作中", "未读", "空闲"} {
		b.click(c)
	}
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	b.want("没有符合筛选条件的会话")
	b.m.Nodes.Set(nil)
	b.tt.Frame()
	b.want("还没有机器")
	b.click("添加机器")
	b.at("/?settings=machines")
}

func TestFailedActionSaysWhy(t *testing.T) {
	b := open(t, false, nil)
	b.rightClick("site")
	b.click("移除工作区")
	b.click("移除")
	b.want("无法移除工作区", "工作区里还有会话")
	b.wantNo(connectrpc.CodeFailedPrecondition.String())
}

// mark tells what the mark of a top row shows, quiet or not, with the
// pointer away: the Claude mark (orange) and the dot of a session at work
// (sky, faint as it pulses) on its corner.
func (b *bench) mark(title string) (claude, working bool) {
	b.t.Helper()
	b.tt.MoveTo(ui.Point{X: 1199, Y: 1099})
	b.tt.Advance(time.Second)
	img := b.tt.Image()
	row, ok := b.tt.Find(title)
	if !ok {
		b.t.Fatalf("no %q", title)
	}
	x0, y0 := int(row.X)+inset, int(row.Y+row.H/2)-8
	for y := y0; y < y0+16; y++ {
		for x := x0; x < x0+16; x++ {
			c := img.RGBAAt(x, y)
			r, g, bl := int(c.R), int(c.G), int(c.B)
			claude = claude || r > bl+40 && r > g+25
		}
	}
	// The dot's middle: 5 in from its corner, 4 past the mark's.
	for y := y0 + 14; y <= y0+16; y++ {
		for x := x0 + 14; x <= x0+16; x++ {
			c := img.RGBAAt(x, y)
			working = working || int(c.B) > int(c.R)+50
		}
	}
	return claude, working
}

func TestFoldedParentShowsItsMarkOnATouchScreen(t *testing.T) {
	b := open(t, true, nil)
	b.tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, AnyPointer: ui.PointerCoarse, NoHover: true, NoAnyHover: true})
	b.tt.Frame()
	b.click("折叠子会话")
	b.wantNo("调研虚拟列表")
	// Folded, the parent tells by its dot that its child works.
	if claude, working := b.mark("原生界面原型"); !claude || !working {
		t.Fatalf("the folded parent's mark: Claude %v, at work %v", claude, working)
	}
	route := b.nav.Current().String()
	b.click("展开子会话")
	b.want("调研虚拟列表")
	b.at(route)
}

func TestArrowKeepsTheKeyboard(t *testing.T) {
	b := open(t, true, nil)
	if err := b.tt.Focus("折叠子会话"); err != nil {
		t.Fatal(err)
	}
	b.tt.Key(0, ui.KeyEnter)
	if b.shows("调研虚拟列表") || !b.tt.Focused("展开子会话") {
		t.Fatal("folding by the keyboard lost the arrow's focus")
	}
	b.tt.Key(0, ui.KeyEnter)
	if !b.shows("调研虚拟列表") || !b.tt.Focused("折叠子会话") {
		t.Fatal("opening by the keyboard lost the arrow's focus")
	}
}

func TestArrowTakesTheMarksPlaceForTheKeyboard(t *testing.T) {
	b := open(t, true, nil)
	if claude, _ := b.mark("原生界面原型"); !claude {
		t.Fatal("no mark at rest")
	}
	if err := b.tt.Focus("折叠子会话"); err != nil {
		t.Fatal(err)
	}
	b.tt.Advance(time.Second)
	if claude, _ := b.mark("原生界面原型"); claude {
		t.Fatal("the mark shows under the arrow that has the keyboard")
	}
}

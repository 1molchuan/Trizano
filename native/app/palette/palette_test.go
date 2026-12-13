package palette

// Behaviours of the command palette, each one test, over the fixture's sample
// data (nodes Mac mini and VPS online, 家里电脑 offline; sessions s1 to s6;
// workspaces trizano, notes, site, and photos on the offline node), with the
// window's shortcuts and layers as app.View has them:
//
//  1. mod+k opens it over any page, the field focused. Before anything is
//     typed it lists the recent sessions (at most 8, in the sidebar's sort)
//     with their machine / workspace and state, then the actions (新会话,
//     机器节点总览, 打开设置, 快捷键, the theme's), a shortcut as key caps at
//     the end of its row.                          TestOpensWithRecentSessionsAndActions
//  2. mod+k in the field, Escape and a press outside close it, the focus
//     goes back, and nothing covers the page then. TestClosesByToggleEscapeAndOutsidePress
//  3. Open, it holds the window's shortcuts (mod+b does nothing); closed,
//     they work again.                             TestHoldsTheWindowsShortcutsWhileOpen
//  4. / opens it where the focus is not in a field; typed in a field it is
//     only typed.                                  TestSlashOpensOutsideFieldsOnly
//  5. Typing finds sessions, actions, workspaces and settings, in that
//     order, empty groups left out; the characters matched are in bold;
//     the title's hits come before those of keywords and hints, and of equal
//     scores the shorter title first.              TestTypingGroupsAndRanksResults
//  6. Nothing found says 没有匹配的结果.             TestNothingFound
//  7. Enter runs the highlighted result (the first at first) after closing
//     the palette; a session's goes to its page.   TestEnterRunsTheFirstResult
//  8. Down and Up move the highlight, round at the ends; Enter runs that
//     one; the highlight scrolls into view.        TestArrowsMoveTheHighlightRoundAndScroll
//  9. Moving the pointer over a row highlights it; a click runs it.
//                                                  TestPointerHighlightsAndClickRuns
// 10. A disabled row (closing the only pane) is shown dimmed; Enter and a
//     click do nothing, the palette stays.         TestDisabledRowsDoNothing
// 11. Sessions listed are those not archived; workspaces to start a session
//     in are those of machines online, and run to Home with the machine and
//     workspace chosen.                            TestWorkspacesOfOnlineMachinesStartSessions
// 12. A settings row is titled by its page ("外观 · 主题预设", the page's own
//     title alone when they are the same) and found by its keywords; it
//     opens the settings over the page at its row, in place of the settings
//     already shown.                               TestSettingsRowsOpenSettingsOverThePage
// 13. 新会话 goes to a session in the workspace of the one shown, to Home
//     chosen with nothing off a session's page.    TestNewSessionStartsInTheWorkspaceShown
// 14. The theme's row names the other theme and sets it.
//                                                  TestThemeRowSwitchesTheTheme
// 15. With a session shown, the palette adds its search, the split's
//     actions, the panes, the pane area, the context, the file picker, what
//     the hooks give of its actions and scripts (with their source's tag);
//     off a session's page none of them.           TestSessionShownAddsItsActions
// 16. A pane's row opens it through the hook once the palette has closed;
//     the knowledge pane is found by its keywords. TestPaneRowsRunAfterClosing
// 17. Choosing 重命名 keeps the palette open as a field of the title, all
//     selected, with its help; Enter renames (the title trimmed) and closes,
//     Escape closes alone.                         TestRenamingInPlaceOfTheResults
// 18. A command's row runs the command through the window's handler.
//                                                  TestCommandRowsRunTheWindowsHandler
// 19. On the IDE's route only the IDE's commands that work show, titled
//     "menu: command", with their tags; no settings row, no split.
//                                                  TestIDERouteListsIDECommands
// 20. A session that changes (title, state) changes its row alone: nothing
//     is made again, and its state follows.         TestSessionChangeUpdatesOneRow
// 21. The session sort setting orders the recent sessions.
//                                                  TestSessionSortSettingOrdersRecentSessions
// 22. In a narrow window it is 92% of the width, and its results never take
//     more than 60% of the height.                 TestNarrowWindowBounds
// 23. A session deleted while it is open goes from the results, the
//     highlight staying on a row.                  TestDeletedSessionLeavesTheResults
// 24. A command's keys are those the user gave it, none once taken away.
//                                                  TestCommandKeysFollowTheUsersChanges

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "palette-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// env is a window with the palette, a button and a field of the page under
// it, and a log of what the hooks and handlers were asked.
type env struct {
	t   *testing.T
	tt  *ui.Tester
	m   *state.App
	n   *nav.Nav
	set *settings.Settings
	log []string
}

func (e *env) said(format string, args ...any) { e.log = append(e.log, fmt.Sprintf(format, args...)) }

// hooks log what they are asked, and give a session three actions and a
// script, and the IDE four commands.
func (e *env) hooks() Hooks {
	return Hooks{
		SessionActions: func(key state.SessionKey, rename func()) []Action {
			return []Action{
				{ID: "rename", Label: "重命名", Icon: icon.Pencil, Run: rename},
				{ID: "pin", Label: "置顶", Icon: icon.Pencil, Run: func() { e.said("pin %s", key.Session) }},
				{ID: "delete", Label: "删除会话", Icon: icon.X, Disabled: true},
			}
		},
		Rename: func(key state.SessionKey, title string) { e.said("rename %s %q", key.Session, title) },
		Scripts: func(state.SessionKey) []Script {
			return []Script{{ID: "test", Name: "test", Command: "go test ./...", Source: "仓库", Icon: icon.Play, Run: func() { e.said("script test") }}}
		},
		OpenPane: func(key state.SessionKey, kind layout.Kind) {
			e.said("pane %s %s palette=%v", key.Session, kind, e.tt.HasExactText("命令面板"))
		},
		ToggleArea:    func(key state.SessionKey) { e.said("area %s", key.Session) },
		CloseAllPanes: func(key state.SessionKey) { e.said("close panes %s", key.Session) },
		ShowContext:   func(key state.SessionKey) { e.said("context %s", key.Session) },
		IDE: func(r nav.Route) []keys.IdeCommand {
			return []keys.IdeCommand{
				{ID: "file.save", Menu: "file", Title: "保存", Keys: keys.KeysOf(keys.FileSave), Keywords: []string{"save"}, Run: func() { e.said("ide save %s", r.Workspace) }},
				{ID: "edit.undo", Menu: "edit", Title: "撤销", Disabled: true, Run: func() {}},
				{ID: "view.palette", Menu: "view", Title: "命令面板", NoPalette: true, Run: func() {}},
				{ID: "run.script:test", Menu: "run", Title: "运行 test", Hint: "go test ./...", Badge: "仓库", Run: func() { e.said("ide run test") }},
			}
		},
	}
}

// window opens the sample data at the route, w by h, with the palette, and
// the window's shortcuts and layers as app.View has them.
func window(t *testing.T, w, h float32, route string) *env {
	e := &env{t: t}
	e.tt = ui.NewTester(func() {
		// What an earlier test stored does not carry over.
		st := store.Use()
		for _, key := range []string{"trizano:theme", "trizano:settings:v1", layout.PanesStorageKey, layout.SplitStorageKey} {
			st.Local.Remove(key)
		}
		theme.Use()
		e.m, e.n, e.set = state.New(), nav.Use(), settings.Use()
		act := fixture.NewInstant(e.m)
		covered := overlay.Covered()
		ui.Text(func() string {
			if covered() {
				return "盖住"
			}
			return "未盖"
		})
		ui.Button("页面").Label("页面")
		ui.TextInput(ui.NewSignal("")).Label("备注")
		keys.Handle(keys.SidebarToggle, func() { e.said("sidebar") })
		keys.Handle(keys.SessionSearch, func() { e.said("search") })
		View(e.m, act, e.hooks())
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	t.Cleanup(e.tt.Close)
	e.tt.SetLocale(theme.Locale)
	e.tt.Frame()
	e.n.Go(nav.Parse(route))
	e.tt.Frame()
	return e
}

func (e *env) key(mods ui.Modifiers, k ui.Key) {
	e.tt.Key(mods, k)
	e.tt.Frame()
}

// open shows the palette by its shortcut.
func (e *env) open() {
	e.t.Helper()
	e.key(ui.Ctrl, ui.KeyK)
	if !e.tt.HasExactText("命令面板") {
		e.t.Fatalf("not open: %q", e.tt.Texts())
	}
}

// shown reports whether the palette is open.
func (e *env) shown() bool { return e.tt.HasExactText("命令面板") }

func (e *env) typed(text string) {
	e.tt.Type(text)
	e.tt.Frame()
}

func (e *env) at(want string) {
	e.t.Helper()
	if got := e.n.Current().String(); got != want {
		e.t.Fatalf("at %q, want %q", got, want)
	}
}

// rect is where the row or text named is.
func (e *env) rect(label string) ui.Rect {
	e.t.Helper()
	r, ok := e.tt.Find(label)
	if !ok {
		e.t.Fatalf("no %q in %q", label, e.tt.Texts())
	}
	return r
}

// order checks that the rows named show from the top down in that order.
func (e *env) order(labels ...string) {
	e.t.Helper()
	ys := make([]float32, len(labels))
	for i, l := range labels {
		ys[i] = e.rect(l).Y
	}
	if !slices.IsSorted(ys) {
		e.t.Fatalf("%q at %v", labels, ys)
	}
}

func (e *env) has(texts ...string) {
	e.t.Helper()
	for _, s := range texts {
		if !e.tt.HasText(s) {
			e.t.Errorf("no %q in %q", s, e.tt.Texts())
		}
	}
}

// group reports whether a group of results of that name shows.
func (e *env) group(name string) bool { return e.tt.HasExactText(name) }

func (e *env) lacks(texts ...string) {
	e.t.Helper()
	for _, s := range texts {
		if e.tt.HasText(s) {
			e.t.Errorf("%q in %q", s, e.tt.Texts())
		}
	}
}

func (e *env) said_(want ...string) {
	e.t.Helper()
	if !slices.Equal(e.log, want) {
		e.t.Fatalf("log %q, want %q", e.log, want)
	}
}

// session is the sample session of the node.
func (e *env) session(node, id string) *state.Session {
	return e.m.Session(state.SessionKey{Node: node, Session: id})
}

// change replaces a session's info with a copy that edit has changed.
func (e *env) change(node, id string, edit func(*nodev1.Session)) {
	se := e.session(node, id)
	info := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	edit(info)
	se.Info.Set(info)
	e.tt.Frame()
}

func TestOpensWithRecentSessionsAndActions(t *testing.T) {
	e := window(t, 1200, 800, "/machines")
	e.open()
	if !e.tt.Focused("搜索会话、操作和设置") {
		t.Fatalf("the field has not the focus")
	}
	e.has("最近会话", "操作", "原生界面原型", "Mac mini / trizano", "工作中", "待处理", "失败", "VPS / site",
		"新会话", "机器节点总览", "打开设置", "快捷键", "切换到深色", "Shift")
	e.order("原生界面原型", "修复时间线滚动", "部署脚本", "整理周报", "整理相册", "操作", "新会话", "机器节点总览", "打开设置", "快捷键", "切换到深色")
	e.lacks("会话内搜索", "向右分屏")
	if !e.tt.HasText("Ctrl") {
		t.Errorf("no key caps in %q", e.tt.Texts())
	}
}

func TestClosesByToggleEscapeAndOutsidePress(t *testing.T) {
	for name, closeIt := range map[string]func(*env){
		"toggle": func(e *env) { e.key(ui.Ctrl, ui.KeyK) },
		"escape": func(e *env) { e.key(0, ui.KeyEscape) },
		"press":  func(e *env) { e.tt.ClickAt(ui.Point{X: 20, Y: 780}); e.tt.Frame() },
	} {
		t.Run(name, func(t *testing.T) {
			e := window(t, 1200, 800, "/")
			if err := e.tt.Focus("页面"); err != nil {
				t.Fatal(err)
			}
			e.open()
			e.has("盖住")
			closeIt(e)
			if e.shown() {
				t.Fatalf("still open: %q", e.tt.Texts())
			}
			e.has("未盖")
			if !e.tt.Focused("页面") {
				t.Errorf("the focus is not back")
			}
			e.open()
		})
	}
}

func TestHoldsTheWindowsShortcutsWhileOpen(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.key(ui.Ctrl, ui.KeyB)
	e.said_("sidebar")
	e.open()
	e.key(ui.Ctrl, ui.KeyB)
	e.said_("sidebar")
	e.key(0, ui.KeyEscape)
	e.key(ui.Ctrl, ui.KeyB)
	e.said_("sidebar", "sidebar")
}

func TestSlashOpensOutsideFieldsOnly(t *testing.T) {
	e := window(t, 1200, 800, "/")
	if err := e.tt.Focus("备注"); err != nil {
		t.Fatal(err)
	}
	e.typed("/")
	if e.shown() {
		t.Fatalf("opened from a field")
	}
	if err := e.tt.Focus("页面"); err != nil {
		t.Fatal(err)
	}
	e.key(0, ui.KeySlash)
	if !e.shown() {
		t.Fatalf("not opened: %q", e.tt.Texts())
	}
}

func TestTypingGroupsAndRanksResults(t *testing.T) {
	// Tall, so that every row is made.
	e := window(t, 1200, 3200, "/machines")
	e.open()
	e.typed("设置")
	e.has("打开设置", "终端 · 字号", "关于")
	e.order("操作", "打开设置", "设置")
	if e.group("最近会话") || e.group("会话") || e.tt.HasText("原生界面原型") {
		t.Errorf("sessions in %q", e.tt.Texts())
	}
	for range 2 {
		e.key(0, ui.KeyBackspace)
	}
	e.typed("整理")
	e.order("会话", "整理周报", "整理相册")
	if e.group("操作") || e.group("最近会话") {
		t.Errorf("groups in %q", e.tt.Texts())
	}
	// Keywords and hints find a row below the titles' hits.
	for range 2 {
		e.key(0, ui.KeyBackspace)
	}
	e.typed("服务器")
	e.has("机器节点总览")
	for range 3 {
		e.key(0, ui.KeyBackspace)
	}
	e.typed("vps")
	e.order("会话", "部署脚本", "工作区", "在 site 新建会话")
	// The matched characters are in bold; equal scores put the shorter title first.
	spans := highlight("打开设置", []int{2, 3})
	if len(spans) != 2 || spans[0].Text != "打开" || spans[1].Text != "设置" || spans[1].Style == (ui.Span{}).Style {
		t.Errorf("spans %+v", spans)
	}
	items := []*item{{title: "abcd", keywords: []string{"x"}}, {title: "abc"}, {title: "z", keywords: []string{"abc"}}}
	got := search(items, "abc")
	if len(got) != 3 || got[0].title != "abc" || got[1].title != "abcd" || got[2].title != "z" {
		t.Errorf("order %v", got)
	}
}

func TestNothingFound(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	e.typed("zzqqxx")
	e.has("没有匹配的结果")
	if e.group("最近会话") || e.group("操作") {
		t.Errorf("groups in %q", e.tt.Texts())
	}
	e.key(0, ui.KeyEnter)
	if !e.shown() {
		t.Errorf("Enter closed the palette over no results")
	}
}

func TestEnterRunsTheFirstResult(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	e.typed("原生")
	e.key(0, ui.KeyEnter)
	if e.shown() {
		t.Fatalf("still open: %q", e.tt.Texts())
	}
	e.at("/s/mac-mini/s1")
}

func TestArrowsMoveTheHighlightRoundAndScroll(t *testing.T) {
	e := window(t, 1200, 800, "/machines")
	e.open()
	e.key(0, ui.KeyDown)
	e.key(0, ui.KeyEnter)
	e.at("/s/mac-mini/s2")
	e.open()
	// Up from the first goes round to the last, which scrolls into view.
	e.key(0, ui.KeyUp)
	list, last := e.rect("结果"), e.rect("运行 test")
	if last.Y+last.H > list.Y+list.H {
		t.Errorf("the last row %v is not in the list %v", last, list)
	}
	e.key(0, ui.KeyEnter)
	e.said_("script test")
	e.open()
	for range 2 {
		e.key(0, ui.KeyDown)
	}
	e.key(0, ui.KeyEnter)
	e.at("/s/vps/s5")
}

func TestPointerHighlightsAndClickRuns(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	if err := e.tt.Hover("机器节点总览"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	e.key(0, ui.KeyEnter)
	e.at("/machines")
	e.open()
	if err := e.tt.Click("部署脚本"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	e.at("/s/vps/s5")
	if e.shown() {
		t.Errorf("still open")
	}
}

func TestDisabledRowsDoNothing(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	e.typed("关闭当前面板")
	e.key(0, ui.KeyEnter)
	if !e.shown() {
		t.Fatalf("Enter on a disabled row closed the palette")
	}
	if err := e.tt.Click("关闭当前面板"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if !e.shown() {
		t.Fatalf("a click on a disabled row closed the palette")
	}
}

func TestWorkspacesOfOnlineMachinesStartSessions(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.change("vps", "s5", func(s *nodev1.Session) { s.ArchiveTime = timestamppb.Now() })
	e.open()
	e.lacks("部署脚本")
	e.typed("新建会话")
	e.has("在 trizano 新建会话", "在 notes 新建会话", "在 site 新建会话", "Mac mini", "VPS")
	e.lacks("在 photos 新建会话")
	if err := e.tt.Click("在 site 新建会话"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	e.at("/?node=vps&workspace=workspaces%2Fsite")
}

func TestSettingsRowsOpenSettingsOverThePage(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	e.open()
	e.typed("主题")
	e.has("外观 · 主题预设", "外观 · 配色方案")
	if err := e.tt.Click("外观 · 主题预设"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	e.at("/s/mac-mini/s1?row=theme&settings=appearance")
	e.open()
	e.typed("会话通知")
	e.key(0, ui.KeyEnter)
	e.at("/s/mac-mini/s1?row=notifications&settings=general")
	e.n.Back()
	e.tt.Frame()
	e.at("/s/mac-mini/s1")
	// A page's own title alone, when the row is the page.
	e.open()
	e.typed("关于")
	e.has("关于")
	e.lacks("关于 · 关于")
}

func TestNewSessionStartsInTheWorkspaceShown(t *testing.T) {
	for route, want := range map[string]string{
		"/s/vps/s5": "/?node=vps&workspace=workspaces%2Fsite",
		"/machines": "/",
	} {
		e := window(t, 1200, 800, route)
		e.open()
		if err := e.tt.Click("新会话"); err != nil {
			t.Fatal(err)
		}
		e.tt.Frame()
		e.at(want)
	}
}

func TestThemeRowSwitchesTheTheme(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	if err := e.tt.Click("切换到深色"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if theme.Current().Mode.Peek() != theme.Dark {
		t.Fatalf("mode %v", theme.Current().Mode.Peek())
	}
	e.open()
	e.has("切换到浅色")
	e.lacks("切换到深色")
	if err := e.tt.Click("切换到浅色"); err != nil {
		t.Fatal(err)
	}
	e.tt.Frame()
	if theme.Current().Mode.Peek() != theme.Light {
		t.Fatalf("mode %v", theme.Current().Mode.Peek())
	}
}

func TestSessionShownAddsItsActions(t *testing.T) {
	// Tall, so that every row is made.
	e := window(t, 1200, 3200, "/s/mac-mini/s1")
	e.open()
	e.has("会话内搜索", "向右分屏", "向下分屏", "关闭当前面板", "显示后台任务窗格", "显示终端窗格", "显示Git窗格", "显示文件窗格", "打开项目知识",
		"显示侧栏对话窗格", "显示服务窗格", "显示浏览器窗格", "显示/收起工作区", "关闭所有窗格", "显示上下文", "跳转到文件",
		"重命名", "置顶", "删除会话", "运行 test", "go test ./...", "仓库")
	e.lacks("显示设置")
	e.key(0, ui.KeyEscape)
	e.n.Go(nav.Route{Page: nav.Machines})
	e.tt.Frame()
	e.open()
	e.has("新会话")
	e.lacks("会话内搜索", "向右分屏", "显示文件窗格", "重命名", "运行 test")
}

func TestPaneRowsRunAfterClosing(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	e.open()
	e.typed("文件窗格")
	e.key(0, ui.KeyEnter)
	e.said_("pane s1 files palette=false")
	e.log = nil
	e.open()
	e.typed("记忆")
	e.has("打开项目知识")
	e.key(0, ui.KeyEnter)
	e.said_("pane s1 knowledge palette=false")
}

func TestRenamingInPlaceOfTheResults(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	e.open()
	e.typed("重命名")
	e.key(0, ui.KeyEnter)
	if !e.shown() {
		t.Fatalf("choosing rename closed the palette")
	}
	if !e.tt.Focused("会话标题") {
		t.Fatalf("the title field has not the focus: %q", e.tt.Texts())
	}
	e.has("重命名「原生界面原型」：回车保存，Esc 取消")
	e.lacks("最近会话", "操作")
	// All selected: typing replaces the title.
	e.typed("  新标题 ")
	e.key(0, ui.KeyEnter)
	e.said_(`rename s1 "新标题"`)
	if e.shown() {
		t.Fatalf("still open")
	}
	e.open()
	e.typed("重命名")
	e.key(0, ui.KeyEnter)
	e.key(0, ui.KeyEscape)
	if e.shown() {
		t.Fatalf("Escape did not close")
	}
	e.said_(`rename s1 "新标题"`)
}

func TestCommandRowsRunTheWindowsHandler(t *testing.T) {
	e := window(t, 1200, 800, "/s/mac-mini/s1")
	e.open()
	e.typed("会话内搜索")
	e.key(0, ui.KeyEnter)
	e.said_("search")
}

func TestIDERouteListsIDECommands(t *testing.T) {
	e := window(t, 1200, 800, "/ide/mac-mini/trizano")
	e.open()
	e.has("文件: 保存", "运行: 运行 test", "go test ./...", "仓库", "新会话", "机器节点总览", "切换到深色")
	e.lacks("编辑: 撤销", "查看: 命令面板", "打开设置", "快捷键", "向右分屏", "会话内搜索")
	e.typed("save")
	e.key(0, ui.KeyEnter)
	e.said_("ide save trizano")
}

func TestSessionChangeUpdatesOneRow(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	before := e.tt.Stats()
	e.change("mac-mini", "s2", func(s *nodev1.Session) { s.Title = "修好时间线" })
	if made := e.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
	e.has("修好时间线", "工作中")
	e.lacks("修复时间线滚动")
	e.change("mac-mini", "s2", func(s *nodev1.Session) { s.State = nodev1.SessionState_SESSION_STATE_IDLE })
	e.lacks("工作中")
	e.has("修好时间线", "待处理", "失败")
}

func TestSessionSortSettingOrdersRecentSessions(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.change("home", "s6", func(s *nodev1.Session) { s.CreateTime = timestamppb.New(time.Now().Add(time.Hour)) })
	e.open()
	e.order("原生界面原型", "整理相册")
	e.key(0, ui.KeyEscape)
	e.set.SessionSort.Set(settings.SortCreated)
	e.tt.Frame()
	e.open()
	e.order("整理相册", "原生界面原型")
}

func TestNarrowWindowBounds(t *testing.T) {
	e := window(t, 390, 844, "/")
	e.open()
	// It grows from 98% as it comes in.
	e.tt.Advance(time.Second)
	panel := e.rect("命令面板")
	if panel.W < 0.92*390-1 || panel.W > 0.92*390+1 || panel.Y < 0.12*844-1 || panel.Y > 0.12*844+1 {
		t.Errorf("panel %v", panel)
	}
	if list := e.rect("结果"); list.H > 0.6*844 {
		t.Errorf("list %v", list)
	}
}

func TestFadesOut(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	e.key(0, ui.KeyEscape)
	if !e.tt.Animating() {
		t.Error("the palette left without a fade")
	}
	e.tt.Advance(time.Second)
	if e.tt.Animating() || e.shown() {
		t.Errorf("the fade is not over: %q", e.tt.Texts())
	}
}

func TestDeletedSessionLeavesTheResults(t *testing.T) {
	e := window(t, 1200, 800, "/")
	e.open()
	mac := e.m.Nodes.Peek()[0]
	mac.Sessions.Set(slices.DeleteFunc(slices.Clone(mac.Sessions.Peek()), func(s *state.Session) bool { return s.Key.Session == "s1" }))
	e.tt.Frame()
	e.lacks("原生界面原型")
	e.key(0, ui.KeyEnter)
	e.at("/s/mac-mini/s2")
}

func TestCommandKeysFollowTheUsersChanges(t *testing.T) {
	e := window(t, 1200, 800, "/")
	t.Cleanup(func() { e.set.Keybindings.Set(nil) })
	shows := func(keys string) bool { _, ok := e.tt.AccessNamed(keys); return ok }
	e.open()
	e.typed("打开设置")
	if !shows("Ctrl+,") {
		t.Fatalf("no Ctrl+, in %q", e.tt.Texts())
	}
	e.set.Keybindings.Set(keys.Current().Set(keys.SettingsOpen, "mod+alt+,"))
	e.tt.Frame()
	if !shows("Ctrl+Alt+,") || shows("Ctrl+,") {
		t.Fatalf("changed: %q", e.tt.Texts())
	}
	e.set.Keybindings.Set(keys.Current().Set(keys.SettingsOpen, ""))
	e.tt.Frame()
	if shows("Ctrl+Alt+,") || !e.tt.HasExactText("打开设置") {
		t.Errorf("taken away: %q", e.tt.Texts())
	}
}

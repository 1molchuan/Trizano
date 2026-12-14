package ide

// The IDE window as a user sees it, over the fixture's workspace trizano of
// Mac mini (the pure parts are in logic_test.go):
//
//  1. Without a project the welcome page shows the three ways in and the
//     projects worked on last, the newest first; a row opens its project
//     (TestWelcome).
//  2. "打开项目" drops down the switcher: typing finds a project, Down and Enter
//     open the one the keys are on, "添加工作区…" ends the list, and Esc closes
//     it (TestProjectPicker).
//  3. "连接机器" goes to the machines page (TestWelcomeLeadsToMachines).
//  4. A narrow window has no IDE window: it says so and leads home
//     (TestPhoneHasNoIDE).
//  5. A project that is not there, once the stream is live, says so and offers
//     the switcher (TestMissingProject).
//  6. A project shows its tree, the editor's shortcuts, and the chat; the
//     activity bar's buttons switch the view, and the view shown folds away
//     when pressed again; the layout is kept (TestWorkbenchViews).
//  7. The activity bar goes to the side, or away, as the settings say, and the
//     sidebar to the right (TestLayoutSettings).
//  8. The layout buttons and their keys fold the sidebar, the terminal panel
//     and the chat away and back; the panel makes its terminal once shown
//     (TestLayoutToggles).
//  9. A handle drags the sidebar's width, which is kept; a narrow window
//     holds the sidebar to what leaves the editor its room (TestDragWidth).
// 10. The menu bar opens a menu with the commands' shortcuts and states; the
//     pointer moves to the next menu while one is open; a command runs and
//     closes it; compact folds the menus into one button, hidden takes them
//     away (TestMenuBar).
// 11. The explorer asks the path of a new file, makes it and opens it; Esc
//     cancels (TestNewFile).
// 12. Search finds the lines of the workspace's files, grouped by file; a match
//     opens its file at its line; a file's row folds its matches; an empty
//     query says how to find a file; a bad pattern shows the error
//     (TestSearch).
// 13. What awaits review is listed with its counts and opened by a click; all of
//     it is accepted, or rejected after asking (TestReviewView).
// 14. Source control lists the staged and the other changes, stages and
//     unstages, commits with the message (the push after it too), and its
//     button says what there is to push (TestSourceControl).
// 15. The branch picker lists the branches found by typing, switches, and
//     makes a new one (TestBranchPicker).
// 16. The scripts view lists the workspace's and the node's, runs one in the
//     terminal panel, and makes the scripts file from a template (TestExtensions).
// 17. The editor group shows the open files as tabs with "跟随", the path, and
//     the file; the agent changing a file takes the editor to it until a tab is
//     picked by hand (TestFollowAgent).
// 18. The status bar says the machine, the branch, what awaits review, the
//     caret, and the indentation, line ending and language of the file, each of
//     which changes it (TestStatusBar).
// 19. The back and forward arrows go through the places the caret was, which
//     moving there does not record again (TestNavigationHistory).
// 20. The chat's title menu lists the workspace's conversations and shows the
//     one picked; "新对话" shows the new chat with the recent ones to go back
//     to (TestAgentPanel).
// 21. settings.json opens as a tab of the editor: a valid document applies its
//     settings when saved, an invalid one shows the banner and changes nothing;
//     a clean tab follows the settings (TestSettingsJSON).
// 22. The mode bar validates and runs a discussion mode while its definition is
//     edited: a valid one shows its stages, a broken one its error, which a
//     click goes to (TestModeBar).
// 23. Changing one change of source control makes no row of the others anew
//     (TestChangeRowsStay).
// 25. The discussion rooms' "edit this mode" opens its file at a line in the
//     IDE window, with the mode in its bar (TestEditMode).
// 26. Their "write it with the agent" opens the IDE window with the prompt
//     in the agent panel's new chat, the panel open (TestAuthorMode).
// 24. The status bar's setting takes the bar away, and the chat's and panel's
//     settings start them open (TestBarsSettings).
// 27. The terminal panel folded away stays made for as long as a retained pane
//     does, so that showing it again makes nothing; after that it goes
//     (TestPanelLetsGoOfItsTerminals).
// 28. "关闭全部标签" asks once for the unsaved edits of all the tabs, not about
//     each, and closes them all once they are saved or given up
//     (TestCloseAllTabsAsksOnce); "全部保存" is in the file menu.
// 29. A turn's "查看改动" in the chat shows source control in the IDE window, not
//     the panes of the session (TestShowChangesInSourceControl).
// 30. The editor's commands are in the menus: the common ones in the menu, the
//     rest in submenus ("行操作", "转换", "折叠"), with the keys of MyGo's
//     table but for those the window takes (TestMenusOfTheEditorsCommands).
// 31. "全部保存" given new keys in the settings shows them in the File menu,
//     saves on them and not on its old ones; so do the language service's
//     next and previous problem, and its restart, which has keys only once
//     given some (TestChangedKeysOfAnIDECommand).
// 32. A review whose baseline HEAD has left says so even with nothing to
//     review; "重建基线" asks first what it does, and takes the disk as the
//     baseline only once confirmed (TestReviewHeadDrift).

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func (r *rig) element(name string) ui.AccessInfo {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Name == name && a.Bounds.W > 0 {
			return a
		}
	}
	r.t.Fatalf("no %q; texts %q", name, r.tt.Texts())
	return ui.AccessInfo{}
}

func (r *rig) exists(name string) bool {
	for _, a := range r.tt.AccessAll() {
		if a.Name == name && a.Bounds.W > 0 {
			return true
		}
	}
	return false
}

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.settle()
}

func (r *rig) key(k ui.Key) { r.tt.Key(0, k); r.settle() }

func (r *rig) type_(text string) { r.tt.Type(text); r.settle() }

func (r *rig) route() nav.Route { return r.n.Current() }

// focusEditor clicks into the editor showing a file.
func (r *rig) focusEditor(path string) {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Name == path && a.Bounds.W > 300 && a.Bounds.H > 300 {
			r.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
			r.settle()
			return
		}
	}
	r.t.Fatalf("no editor of %q", path)
}

func TestWelcome(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.visit(nav.Route{Page: nav.IDE})
	for _, text := range []string{"Trizano", "打开项目", "打开文件夹", "连接机器", "最近的项目", "[Mac mini]", "/Users/me/trizano"} {
		r.has(text, true)
	}
	r.has("查看全部", false)
	// The newest first: trizano's session was the latest of the samples.
	texts := r.tt.Texts()
	at := func(s string) int {
		for i, x := range texts {
			if x == s {
				return i
			}
		}
		return -1
	}
	if at("trizano") > at("site") || at("trizano") < 0 {
		t.Fatalf("order %q", texts)
	}
	r.click("trizano")
	if got := r.route(); got.Page != nav.IDE || got.Node != "mac-mini" || got.Workspace != "trizano" {
		t.Fatalf("route %+v", got)
	}
}

func TestProjectPicker(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.visit(nav.Route{Page: nav.IDE})
	r.click("打开项目")
	r.has("搜索项目或机器", true)
	r.has("添加工作区…", true)
	r.type_("site")
	r.has("[VPS]", true)
	r.has("没有匹配的项目", false)
	r.type_("zzz")
	r.has("没有匹配的项目", true)
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_("n")
	// Notes and one more: Down moves to the second, Enter opens it.
	r.key(ui.KeyDown)
	r.key(ui.KeyEnter)
	if got := r.route(); got.Page != nav.IDE || got.Workspace == "" {
		t.Fatalf("route %+v", got)
	}
	r.has("搜索项目或机器", false)
	r.visit(nav.Route{Page: nav.IDE})
	r.click("打开项目")
	r.key(ui.KeyEscape)
	r.has("搜索项目或机器", false)
}

func TestWelcomeLeadsToMachines(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.visit(nav.Route{Page: nav.IDE})
	r.click("连接机器")
	if got := r.route(); got.Page != nav.Machines {
		t.Fatalf("route %+v", got)
	}
}

func TestPhoneHasNoIDE(t *testing.T) {
	r := newRig(t, 390, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano"})
	r.has("IDE 窗口请在电脑上使用", true)
	r.has("资源管理器", false)
	r.click("返回首页")
	if got := r.route(); got.Page != nav.Home {
		t.Fatalf("route %+v", got)
	}
}

func TestMissingProject(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "nope"})
	r.has("找不到这个项目，可能已被移除，或它的机器还没连上", true)
	r.click("打开其他项目")
	r.has("搜索项目或机器", true)
}

func TestWorkbenchViews(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	for _, text := range []string{"TRIZANO", "src", "README.md", "跳转到文件", "命令面板", "保存文件", "在「trizano」中开始新对话", "文件"} {
		r.has(text, true)
	}
	r.click("搜索")
	r.has("输入内容在工作区搜索，按文件名查找请用 Ctrl+P。", true)
	r.has("搜索内容", true)
	r.click("源代码管理")
	r.has("提交说明", true)
	r.click("扩展")
	r.has("工作区脚本", true)
	r.click("待审阅")
	r.has("个文件", true)
	// The view shown folds away when pressed again.
	r.click("待审阅")
	r.has("调整主侧栏宽度", false)
	r.click("待审阅")
	r.has("调整主侧栏宽度", true)
	if v, _ := r.st.Local.Get("trizano:ide-layout:v1"); !strings.Contains(v, `"view":"review"`) || !strings.Contains(v, `"sidebar":true`) {
		t.Fatalf("stored %s", v)
	}
}

func TestLayoutSettings(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.set.IDEActivityBarLocation.Set(settings.BarDefault)
	r.openProject()
	bar := r.element("活动栏")
	if bar.Bounds.W != activityWidth || bar.Bounds.X != 0 {
		t.Fatalf("a bar at the side: %+v", bar.Bounds)
	}
	r.set.IDEActivityBarLocation.Set(settings.BarHidden)
	r.tt.Frame()
	r.has("活动栏", false)
	r.set.IDEActivityBarLocation.Set(settings.BarTop)
	r.set.IDESideBarLocation.Set(settings.SideRight)
	r.tt.Frame()
	r.settle()
	if tree, chat := r.element("文件树"), r.element("调整对话宽度"); tree.Bounds.X < chat.Bounds.X {
		t.Fatalf("the sidebar to the right of the chat: %+v %+v", tree.Bounds, chat.Bounds)
	}
}

func TestLayoutToggles(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.has("调整对话宽度", true)
	r.click("主侧栏")
	r.has("调整主侧栏宽度", false)
	r.click("主侧栏")
	r.has("调整主侧栏宽度", true)
	r.click("智能体对话")
	r.has("调整对话宽度", false)
	r.tt.Key(ui.Cmd, ui.KeyBackslash)
	r.settle()
	r.has("调整对话宽度", true)
	// The panel makes its terminal as it is shown first.
	r.has("收起面板", false)
	r.click("终端面板")
	r.has("收起面板", true)
	r.has("终端 1", true)
	r.click("收起面板")
	r.has("收起面板", false)
	r.click("终端面板")
	r.has("终端 1", true)
}

func TestDragWidth(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()
	grip := func() ui.Point {
		a := r.element("调整主侧栏宽度")
		return ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2}
	}
	from := grip()
	r.tt.Press(from, 0)
	r.tt.MoveTo(ui.Point{X: from.X + 60, Y: from.Y})
	if got, _ := r.st.Local.Get("trizano:ide-layout:v1"); strings.Contains(got, `"sidebarWidth":320`) {
		t.Fatal("the width is kept as the drag ends, not before")
	}
	r.tt.Release(ui.Point{X: from.X + 60, Y: from.Y})
	r.settle()
	if got := r.lay.SidebarWidth.Peek(); got != 320 {
		t.Fatalf("width %v after a drag of 60", got)
	}
	if got, _ := r.st.Local.Get("trizano:ide-layout:v1"); !strings.Contains(got, `"sidebarWidth":320`) {
		t.Fatalf("stored %s", got)
	}
	// Past the sidebar's greatest it stops.
	r.tt.Drag(grip(), ui.Point{X: 1390, Y: from.Y})
	r.settle()
	if got := r.lay.SidebarWidth.Peek(); got > sidebarMax || got < 600 {
		t.Fatalf("width %v", got)
	}
}

func TestMenuBar(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("文件")
	for _, text := range []string{"新建文件", "打开项目…", "打开文件夹…", "保存", "关闭当前标签", "关闭全部标签"} {
		r.has(text, true)
	}
	// With no file open, saving is not on offer; with the project open, a new file is.
	if save := r.element("保存"); save.Disabled != true {
		t.Fatalf("save %+v", save)
	}
	if nf := r.element("新建文件"); nf.Disabled {
		t.Fatal("a new file")
	}
	// The pointer moves to the next menu while one is open.
	r.tt.Hover("查看")
	r.settle()
	r.has("命令面板", true)
	r.has("资源管理器", true)
	r.has("主侧栏", true)
	r.has("自动换行", true)
	// A command runs and the menu closes: the panel opens.
	r.click("底部面板")
	r.has("收起面板", true)
	r.has("自动换行", false)
	// Folded, the menus are one button of submenus.
	r.set.IDEMenuBarVisibility.Set(settings.MenuCompact)
	r.settle()
	r.has("菜单栏", false)
	r.click("菜单")
	r.has("转到", true)
	r.set.IDEMenuBarVisibility.Set(settings.MenuHidden)
	r.settle()
	r.has("菜单", false)
}

func TestNewFile(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("新建文件")
	r.type_("src/new.go")
	r.key(ui.KeyEscape)
	if r.exists("新文件的路径") {
		t.Fatal("Esc cancels")
	}
	r.click("新建文件")
	r.tt.Type("src/new.go")
	r.key(ui.KeyEnter)
	if got := r.ps.Files(trizanoWs).Active; got != "src/new.go" {
		t.Fatalf("the new file is the open one: %q", got)
	}
	if r.exists("新文件的路径") {
		t.Fatal("the input is gone")
	}
}

func TestSearch(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("搜索")
	r.has("输入内容在工作区搜索，按文件名查找请用 Ctrl+P。", true)
	r.click("搜索内容")
	r.type_("Feature")
	r.has("正在搜索…", true)
	// The debounce is the clock's, not the window's.
	time.Sleep(searchDebounce + 100*time.Millisecond)
	r.settle()
	r.has("个文件中找到", true)
	r.has("feature.go", true)
	// A file's row folds its matches.
	n := len(r.tt.Texts())
	r.click("src/feature.go")
	if len(r.tt.Texts()) >= n {
		t.Fatal("the matches of the file fold away")
	}
	r.click("src/feature.go")
	// A match opens its file at its line.
	var match string
	for _, a := range r.tt.AccessAll() {
		if strings.HasPrefix(a.Name, "src/") && strings.Contains(a.Name, ".go:") {
			match = a.Name
			break
		}
	}
	r.click(match)
	if f := r.ps.Files(trizanoWs); f.Active == "" || f.Line == 0 {
		t.Fatalf("the file at its line: %+v", f)
	}
	// A bad pattern shows its error.
	r.click("使用正则表达式")
	r.click("搜索内容")
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_("(")
	r.key(ui.KeyEnter)
	r.has("正则表达式无效", true)
	r.click("清除搜索结果")
	r.has("输入内容在工作区搜索，按文件名查找请用 Ctrl+P。", true)
}

func TestReviewView(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("待审阅")
	r.has("2 个文件", true)
	r.has("server.go", true)
	r.click("src/server.go")
	if got := r.ps.Files(trizanoWs).Active; got != "src/server.go" {
		t.Fatalf("open %q", got)
	}
	r.click("目录审阅操作")
	r.click("还原全部 2 个文件")
	r.has("还原全部 2 个文件？", true)
	r.click("取消")
	r.has("还原全部 2 个文件？", false)
	r.click("目录审阅操作")
	r.click("保留全部 2 个文件")
	r.has("没有待审阅的改动。智能体改了文件后会列在这里。", true)
	r.has("审阅完成", true)
	r.click("撤销上次")
	r.has("本文件剩余 4 处", true)
}

func TestReviewHeadDrift(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "notes"})
	r.click("待审阅")
	r.has("没有待审阅的改动。智能体改了文件后会列在这里。", true)
	r.has("HEAD 已变化", true)
	r.click("重建基线")
	r.has("以当前磁盘内容为准，清空 0 个文件的待审阅记录。重建后将无法通过拒绝改动恢复旧基线。", true)
	r.click("取消")
	r.has("HEAD 已变化", true)
	r.click("重建基线")
	r.click("重建基线")
	r.has("HEAD 已变化", false)
}

func TestSourceControl(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("源代码管理")
	for _, text := range []string{"暂存的更改", "更改", "pane.go", "app.go", "notes.txt", "推送 ↑2", "feat/native"} {
		r.has(text, true)
	}
	// Staging a file moves it to the staged group.
	r.tt.Hover("notes.txt")
	r.click("暂存更改")
	// A commit with no message is not on offer; with one it is made.
	if c := r.element("提交"); !c.Disabled {
		t.Fatal("commit without a message")
	}
	r.click("提交说明")
	r.type_("feat: ide")
	r.click("提交")
	r.has("已创建提交", true)
	r.has("推送 ↑3", true)
	r.click("推送")
	r.has("推送成功", true)
	r.has("推送 ↑", false)
	// The commit menu has the amend.
	r.click("更多提交选项")
	r.has("修补上次提交 (Amend)", true)
	r.has("提交并推送", true)
}

func TestBranchPicker(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("源代码管理")
	r.click("切换分支")
	r.has("没有匹配的分支", false)
	r.has("feat/review", true)
	r.has("origin/main", true)
	r.type_("review")
	r.has("main", false)
	r.key(ui.KeyEnter)
	r.has("已切换分支", true)
	r.has("feat/review", true)
	r.click("切换分支")
	r.click("新建分支…")
	r.type_("feat/ide")
	r.key(ui.KeyEnter)
	r.has("已创建并切换分支", true)
}

func TestExtensions(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("扩展")
	r.has("工作区脚本", true)
	r.has("本机脚本", true)
	r.has("在节点根目录的 scripts.json 中定义，对该节点的所有工作区生效。", true)
	// A script of the workspace runs in the panel.
	r.has("尚未在 .trizano/scripts.json 中定义工作区脚本。", false)
	r.click("lint")
	if !r.lay.Panel.Peek() || r.ps.Terminal(trizanoWs) == "" {
		t.Fatalf("the script runs in the panel: %v %q", r.lay.Panel.Peek(), r.ps.Terminal(trizanoWs))
	}
	// A workspace with none offers to make the file from a template.
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "notes"})
	r.has("尚未在 .trizano/scripts.json 中定义工作区脚本。", true)
	r.click("创建 .trizano/scripts.json")
	if got := r.ps.Files("mac-mini/workspaces/notes").Active; got != ".trizano/scripts.json" {
		t.Fatalf("open %q", got)
	}
}

func TestFollowAgent(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", Session: "s1"})
	r.has("跟随", true)
	change := func(id, path string) {
		key := stateKey("s1")
		items := r.m.Timeline(key).Items.Peek()
		it := &nodev1.Item{Id: id, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Title: "Edit", Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{
			Changes: []*nodev1.FileChange{{Path: path}}}}}}}
		r.m.Timeline(key).Items.Set(append(append([]*state.Item(nil), items...), state.NewItem(it)))
		r.settle()
	}
	change("t-inactive", "src/feature.go")
	if got := r.ps.Files(trizanoWs).Active; got != "" {
		t.Fatalf("followed without opting in to %q", got)
	}
	r.click("跟随")
	change("t-a", "src/server.go")
	if got := r.ps.Files(trizanoWs).Active; got != "src/server.go" {
		t.Fatalf("followed to %q", got)
	}
	// Picking a tab by hand pauses it.
	r.ps.ShowFile(trizanoWs, "src/main.go", 0)
	r.settle()
	r.ps.SelectFile(trizanoWs, "src/server.go")
	r.settle()
	r.ps.SelectFile(trizanoWs, "src/main.go")
	r.settle()
	change("t-b", "src/feature.go")
	if got := r.ps.Files(trizanoWs).Active; got != "src/main.go" {
		t.Fatalf("paused, still %q", got)
	}
	r.click("跟随")
	change("t-c", "src/long.go")
	if got := r.ps.Files(trizanoWs).Active; got != "src/long.go" {
		t.Fatalf("followed again to %q", got)
	}
}

func TestStatusBar(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", File: "src/main.go", Line: 2})
	for _, text := range []string{"Mac mini", "feat/native", "2 个文件待审阅", "UTF-8", "LF", "Go"} {
		r.has(text, true)
	}
	r.has("行 2，列 1", true)
	r.has("智能体正在工作", false)
	// The indentation: the menu offers the two ways and three sizes.
	r.click("切换缩进")
	r.click("使用制表符缩进")
	r.has("制表符: ", true)
	r.click("切换缩进")
	r.click("缩进大小：8")
	r.has("制表符: 8", true)
	r.click("切换换行符")
	r.click("CRLF")
	r.has("CRLF", true)
	// The language: found by typing, chosen with Enter.
	r.click("切换语言模式")
	r.has("没有匹配的语言", false)
	r.type_("pyth")
	r.key(ui.KeyEnter)
	r.has("Python", true)
	r.click("切换语言模式")
	r.type_("zzzz")
	r.has("没有匹配的语言", true)
	r.key(ui.KeyEscape)
	// A language MyGo does not highlight is marked as such.
	r.click("切换语言模式")
	r.type_("perl")
	r.has("无高亮", true)
	r.key(ui.KeyEscape)
	// The caret's line goes to the go to line bar.
	r.click("转到行")
}

func TestNavigationHistory(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()
	if !r.element("返回").Disabled || !r.element("前进").Disabled {
		t.Fatal("no places to go back or forward to yet")
	}
	for _, p := range []struct {
		path string
		line int
	}{{"src/main.go", 3}, {"src/server.go", 5}, {"src/long.go", 60}} {
		r.ps.ShowFile(trizanoWs, p.path, p.line)
		r.settle()
	}
	if r.element("返回").Disabled {
		t.Fatal("back is on offer after three places")
	}
	// A file as it loads and the line it is taken to are places of their own.
	for range 2 {
		r.click("返回")
	}
	if got := r.ps.Files(trizanoWs).Active; got != "src/server.go" {
		t.Fatalf("back to %q", got)
	}
	r.click("返回")
	if got := r.ps.Files(trizanoWs).Active; got != "src/main.go" {
		t.Fatalf("back to %q", got)
	}
	if !r.element("返回").Disabled {
		t.Fatal("nothing before the first place")
	}
	// Going there did not record it again: forward still has the places.
	r.click("前进")
	if got := r.ps.Files(trizanoWs).Active; got != "src/server.go" {
		t.Fatalf("forward to %q", got)
	}
	if r.element("前进").Disabled {
		t.Fatal("forward still has a place")
	}
}

func TestAgentPanel(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", Session: "s1"})
	r.has("时间线", true)
	r.has("输入框", true)
	// The title menu lists the workspace's conversations, the current marked.
	r.click("对话")
	r.has("修复时间线滚动", true)
	r.has("当前对话", true)
	r.click("修复时间线滚动")
	if got := r.route(); got.Session != "s2" || got.Page != nav.IDE {
		t.Fatalf("route %+v", got)
	}
	// The new chat starts a conversation, offering the recent ones.
	r.click("新对话")
	r.has("在「trizano」中开始新对话", true)
	r.has("最近的对话", true)
	r.has("原生界面原型", true)
	r.click("原生界面原型")
	if got := r.route(); got.Session != "s1" {
		t.Fatalf("route %+v", got)
	}
	r.click("新对话")
	r.click("添加图片或文件")
	_ = r
}

func TestFirstMessageIncludesUnsavedQuote(t *testing.T) {
	r := newRig(t, 1500, 900)
	r.openProject()
	r.showFile("src/main.go")
	r.focusEditor("src/main.go")
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_("unsavedSnapshot123")
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.tt.Key(ui.Cmd, ui.KeyL)
	r.settle()
	r.click("消息")
	r.type_("explain")
	r.click("发送")
	r.until("a new session", func() bool { return r.route().Session != "" })
	key := state.KeyOf(r.route().Node, r.route().Session)
	text := r.m.Timeline(key).Items.Peek()[0].Value.Peek().GetUser().GetText()
	for _, part := range []string{"src/main.go", "unsavedSnapshot123", "explain"} {
		if strings.Count(text, part) != 1 {
			t.Fatalf("expected %q once in first message %q", part, text)
		}
	}
	r.click("新对话")
	if r.exists("已添加的引用与批注") {
		t.Fatal("sent quotes remained attached to the new chat")
	}
}

func TestSettingsJSON(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()
	r.click("帮助")
	r.click("打开 settings.json")
	if got := r.ps.Files(trizanoWs).Active; got != "trizano-settings://settings.json" {
		t.Fatalf("open %q", got)
	}
	r.has("本机设置", true)
	r.has("settings.json", true)
	if text, _ := editor.For(r.m).Text(trizanoWs, "trizano-settings://settings.json"); !strings.HasPrefix(text, "{\n  \"workbench.activityBar.location\": \"top\",") {
		t.Fatalf("the document: %s", text)
	}
	// A valid document applies its settings as it is saved.
	r.focusEditor("trizano-settings://settings.json")
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_(`{"editor.tabSize": 8, "ide.panelDefaultVisible": true}`)
	r.tt.Key(ui.Cmd, ui.KeyS)
	r.settle()
	if r.set.EditorTabSize.Peek() != 8 || !r.set.IDEPanelDefaultVisible.Peek() {
		t.Fatalf("applied: %v %v", r.set.EditorTabSize.Peek(), r.set.IDEPanelDefaultVisible.Peek())
	}
	// An invalid one shows the banner and changes nothing.
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_(`{"editor.tabSize": 17}`)
	r.tt.Key(ui.Cmd, ui.KeyS)
	r.settle()
	r.has("无法保存 settings.json：editor.tabSize 必须为 1 到 16 之间的整数（第 1 行，第 2 列）", true)
	if r.set.EditorTabSize.Peek() != 8 {
		t.Fatal("an invalid document changes nothing")
	}
	// A clean tab follows the settings.
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.type_("{}")
	r.tt.Key(ui.Cmd, ui.KeyS)
	r.settle()
	r.has("无法保存", false)
	r.set.EditorMinimap.Set(true)
	r.settle()
	if text, _ := editor.For(r.m).Text(trizanoWs, "trizano-settings://settings.json"); !strings.Contains(text, `"editor.minimap.enabled": true,`) {
		t.Fatalf("the document: %s", text)
	}
}

func TestModeBar(t *testing.T) {
	r := newRig(t, 1900, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", File: ".trizano/modes/triage.star"})
	r.has("✓", true)
	r.has("故障分诊", true)
	r.has("独立盲答", true)
	r.has("交叉质询", true)
	r.has("仅影响新建讨论室", true)
	r.has("查看流程图", true)
	r.click("查看流程图")
	r.has("流程预览（示意）", true)
	r.key(ui.KeyEscape)
	r.has("去建房试用", true)
	r.click("去建房试用")
	if got := r.route(); got.Page != nav.Home || got.Kind != "discussion" || got.Mode != "triage" {
		t.Fatalf("route %+v", got)
	}
	// A broken script shows its error, and a click goes to the line it names.
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", File: ".trizano/modes/broken.star"})
	r.has("⚠ .trizano/modes/broken.star:12:5: undefined: foo", true)
	r.has("查看流程图", false)
	r.click("⚠ .trizano/modes/broken.star:12:5: undefined: foo")
	if st := r.active.Status.Peek(); st == nil || st.Path != ".trizano/modes/broken.star" || st.Line != 12 || st.Column != 5 {
		t.Fatalf("the caret goes to the place named: %+v", st)
	}
	// No bar for a file that is no mode's.
	r.ps.ShowFile(trizanoWs, "src/main.go", 0)
	r.settle()
	r.has("重新试跑", false)
}

func TestChangeRowsStay(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("源代码管理")
	r.tt.Hover("notes.txt")
	before := r.tt.Stats().Made
	r.click("暂存更改")
	// One file moves between the groups: the rows of the others stay.
	if made := r.tt.Stats().Made - before; made > 60 {
		t.Fatalf("staging one file made %d nodes", made)
	}
	r.has("notes.txt", true)
	before = r.tt.Stats().Made
	git.For(r.m, r.act).Cached(git.Key{Node: "mac-mini", Workspace: "workspaces/trizano"}).Refresh()
	r.settle()
	if made := r.tt.Stats().Made - before; made != 0 {
		t.Fatalf("a refresh that finds the changes as they were made %d nodes", made)
	}
}

func TestBarsSettings(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.set.IDEStatusBarVisible.Set(false)
	r.openProject()
	r.has("状态栏", false)
	r.set.IDEStatusBarVisible.Set(true)
	r.settle()
	r.has("状态栏", true)
	// The settings start the chat and the panel open, as the run begins.
	r.has("收起面板", false)
	r.has("调整对话宽度", true)
}

func TestEditMode(t *testing.T) {
	r := newRig(t, 1900, 800)
	r.c.Post(func() { EditMode(r.n, "mac-mini", "workspaces/trizano", ".trizano/modes/triage.star", 1, "triage") })
	r.settle()
	if got := r.route(); got.Page != nav.IDE || got.File != ".trizano/modes/triage.star" || got.Mode != "triage" {
		t.Fatalf("route %+v", got)
	}
	if got := r.ps.Files(trizanoWs).Active; got != ".trizano/modes/triage.star" {
		t.Fatalf("open %q", got)
	}
	r.has("故障分诊", true)
}

func TestAuthorMode(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.lay = nil
	r.c.Post(func() {
		AuthorMode(r.st, r.n, "mac-mini", "workspaces/trizano", "写一个模式", ".trizano/discussion-modes.json")
	})
	r.settle()
	if got := r.route(); got.Page != nav.IDE || got.File != ".trizano/discussion-modes.json" || got.Session != "" {
		t.Fatalf("route %+v", got)
	}
	r.has("在「trizano」中开始新对话", true)
	var text string
	r.c.Post(func() { text = composer.UseDrafts().Of("ide-new:" + trizanoWs).Text })
	r.settle()
	if text != "写一个模式" {
		t.Fatalf("draft %q", text)
	}
}

func TestPanelLetsGoOfItsTerminals(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.click("终端面板")
	r.has("终端 1", true)
	r.click("收起面板")
	r.tt.Advance(panes.RetainFor - 10*time.Second)
	before := r.tt.Stats().Made
	r.click("终端面板")
	if made := r.tt.Stats().Made - before; made != 0 {
		t.Errorf("showing the panel again within the time made %d nodes", made)
	}
	r.click("收起面板")
	r.tt.Advance(panes.RetainFor + time.Second)
	before = r.tt.Stats().Made
	r.click("终端面板")
	if r.tt.Stats().Made == before {
		t.Error("showing the panel after the time made nothing, the terminals were kept")
	}
	r.has("终端 1", true)
}

func TestMenusOfTheEditorsCommands(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.ps.ShowFile(trizanoWs, "src/main.go", 0)
	r.settle()
	r.click("文件")
	r.has("全部保存", true)
	r.tt.Hover("编辑")
	r.settle()
	// What is common is listed, the rest is in submenus; the keys are MyGo's.
	for _, text := range []string{"查找下一个", "切换行注释", "切换块注释", "增加缩进", "行操作", "转换", "Ctrl+/", "格式化文档", "用…格式化"} {
		r.has(text, true)
	}
	r.has("向上移动行", false)
	r.click("行操作")
	for _, text := range []string{"向上移动行", "向下复制行", "删除行", "合并行", "排序行", "删除行尾空白", "Alt+↑"} {
		r.has(text, true)
	}
	// Ctrl+Shift+A is the permission mode's, and Ctrl+L the chat's quote.
	r.has("Ctrl+Shift+A", false)
	r.tt.Hover("选择")
	r.settle()
	r.has("选择整行", true)
	r.has("扩大选区", true)
	r.has("Ctrl+L", false)
	r.tt.Hover("查看")
	r.settle()
	r.click("折叠")
	r.has("全部折叠", true)
	r.has("递归折叠", true)
	r.tt.Hover("转到")
	r.settle()
	r.has("转到配对括号", true)
}

// 全部保存 given new keys: the File menu shows them, they save every file,
// and its old keys do nothing.
func TestChangedKeysOfAnIDECommand(t *testing.T) {
	r := newRig(t, 1400, 800)
	t.Cleanup(func() { r.set.Keybindings.Set(nil) })
	r.openProject()
	paths := []string{"src/main.go", "Makefile"}
	for _, path := range paths {
		r.ps.ShowFile(trizanoWs, path, 0)
		r.settle()
		for _, a := range r.tt.AccessAll() {
			if a.Role == ui.RoleTextField && a.Bounds.W > 300 && a.Bounds.H > 300 {
				r.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
				r.settle()
				break
			}
		}
		r.type_("// edited\n")
	}
	dirty := func() int {
		n := 0
		for _, path := range paths {
			if r.pool().Dirty(trizanoWs, path) {
				n++
			}
		}
		return n
	}
	r.set.Keybindings.Set(keys.Current().Set(keys.FileSaveAll, "mod+alt+shift+s"))
	r.settle()
	r.click("文件")
	if !r.tt.HasExactText("Ctrl+Alt+Shift+S") || r.tt.HasExactText("Ctrl+Alt+S") {
		t.Fatalf("the menu's keys: %q", r.tt.Texts())
	}
	r.tt.Key(0, ui.KeyEscape)
	r.settle()
	r.tt.Key(ui.Ctrl|ui.Alt, ui.KeyS)
	r.settle()
	if dirty() != 2 {
		t.Fatalf("the old keys saved: %d files left to save", dirty())
	}
	r.tt.Key(ui.Ctrl|ui.Alt|ui.Shift, ui.KeyS)
	r.settle()
	if dirty() != 0 {
		t.Errorf("the new keys left %d files to save", dirty())
	}

	// The language service's: the next and the previous problem from the
	// first line of a file with one at line 10 (the fixture's gopls errs on
	// "ERROR"), and starting the server anew, which has no keys but those
	// given.
	for _, c := range []struct {
		cmd      keys.Command
		keys     string
		old, now ui.KeyEvent
		did      func(r *rig) bool
	}{
		{keys.ProblemNext, "mod+alt+shift+n", ui.KeyEvent{Key: ui.KeyF8}, ui.KeyEvent{Mods: ui.Ctrl | ui.Alt | ui.Shift, Key: ui.KeyN}, movedFromTheTop},
		{keys.ProblemPrevious, "mod+alt+shift+p", ui.KeyEvent{Mods: ui.Shift, Key: ui.KeyF8}, ui.KeyEvent{Mods: ui.Ctrl | ui.Alt | ui.Shift, Key: ui.KeyP}, movedFromTheTop},
		{keys.LanguageRestart, "mod+alt+shift+r", ui.KeyEvent{}, ui.KeyEvent{Mods: ui.Ctrl | ui.Alt | ui.Shift, Key: ui.KeyR}, func(r *rig) bool {
			calls, _ := fixture.LanguageCalls(r.act, "mac-mini")
			return slices.Contains(calls, "restart gopls")
		}},
	} {
		r := languageRig(t, func(act state.Actions) {
			fixture.SetFile(act, "mac-mini", "workspaces/trizano", "src/main.go", "package main\n"+strings.Repeat("\n", 8)+"// ERROR\n")
		})
		t.Cleanup(func() { r.set.Keybindings.Set(nil) })
		r.openProject()
		r.showFile("src/main.go")
		r.until("gopls and the problem", func() bool { return r.tt.HasExactText("gopls") && r.exists("问题") })
		r.set.Keybindings.Set(keys.Current().Set(c.cmd, c.keys))
		press := func(k ui.KeyEvent) {
			r.focusEditor("src/main.go")
			r.active.RevealPosition(1, 1)
			r.settle()
			if k.Key != 0 {
				r.tt.Key(k.Mods, k.Key)
			}
			r.settle()
		}
		press(c.old)
		if c.did(r) {
			t.Fatalf("%s: its old keys ran it", c.cmd)
		}
		press(c.now)
		r.until(string(c.cmd)+" on its new keys", func() bool { return c.did(r) })
	}
}

// movedFromTheTop says the caret left the first line of the file shown.
func movedFromTheTop(r *rig) bool {
	st := r.active.Status.Peek()
	return st != nil && (st.Path != "src/main.go" || st.Line != 1)
}

func TestCloseAllTabsAsksOnce(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openProject()
	for _, path := range []string{"src/main.go", "Makefile"} {
		r.ps.ShowFile(trizanoWs, path, 0)
		r.settle()
		// The editor's name is its text once it holds some.
		for _, a := range r.tt.AccessAll() {
			if a.Role == ui.RoleTextField && a.Bounds.W > 300 && a.Bounds.H > 300 {
				r.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
				r.settle()
				break
			}
		}
		r.type_("// edited\n")
	}
	r.click("文件")
	r.click("关闭全部标签")
	r.has("是否保存 2 个文件的修改？", true)
	r.tt.Key(0, ui.KeyEscape)
	r.settle()
	if n := len(r.ps.Files(trizanoWs).Tabs); n != 2 {
		t.Fatalf("declined, %d tabs are left", n)
	}
	r.click("文件")
	r.click("关闭全部标签")
	r.click("全部放弃")
	if n := len(r.ps.Files(trizanoWs).Tabs); n != 0 {
		t.Errorf("%d tabs are left", n)
	}
}

func TestShowChangesInSourceControl(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", Session: "s1"})
	r.has("提交说明", false)
	r.ps.ShowChanges("mac-mini/sessions/s1", trizanoWs)
	r.settle()
	r.has("提交说明", true)
	if r.ps.CurrentPane("mac-mini/sessions/s1") == layout.Diff {
		t.Error("the session's Git pane opened")
	}
	if _, jump := r.ps.DiffJump(trizanoWs); jump {
		t.Error("the jump waits")
	}
	if r.ps.DiffScope(trizanoWs) != "session" {
		t.Errorf("the diff compares %q", r.ps.DiffScope(trizanoWs))
	}
}

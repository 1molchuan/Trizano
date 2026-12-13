package workspace_test

// What the dialogs do, as a person meets them (web/src/components/
// WorkspaceDialog.tsx, AddWorkspaceDialog.tsx and FilePicker.tsx). Each line is
// tested by the test named after it; the pure rules (paths, fuzzy matching,
// ranking, history, type-ahead and keys) are tested in logic_test.go.
//
// Directory dialog
//  1. It opens at the node's home: the title, who it is for, the path as
//     crumbs, only directories by name (a file is left out), the list focused.
//     TestDirectoryOpensAtHome
//  2. Clicking a directory goes into it; going up highlights the directory
//     it came from. TestDirectoryClickGoesInAndUpHighlightsTheWayBack
//  3. Back and forward walk the history, each disabled at its end.
//     TestBackAndForward
//  4. Clicking a crumb goes there. TestCrumbGoesThere
//  5. The filter narrows the list by the ranking, says when nothing matches,
//     and Escape clears it before it closes the dialog.
//     TestFilterNarrowsAndEscapeClearsItFirst
//  6. Arrows, Home and End move the highlight, Enter goes in, Backspace up,
//     letters find a name; typing "/" or "\" in the filter goes in and up.
//     TestKeyboardMovesAndGoes
//  7. The pencil makes the path a text box holding it: Enter goes to what is
//     typed, Escape leaves the box and not the dialog. TestEditPath
//  8. "新建文件夹" opens a form: its button waits for a name, a taken name is
//     told in a toast, a made folder is entered. TestNewFolder
//  9. "使用这个目录" makes the workspace with the title typed (or none),
//     closes the dialog and tells the caller. TestUseMakesTheWorkspace
// 10. A directory that is a workspace already shows its title, locked, and
//     opens that one. TestExistingWorkspaceIsOpened
// 11. On a Windows node "/" lists the drives, where nothing can be added.
//     TestWindowsDrives
// 12. A directory that cannot be opened is told in a toast and the list
//     stays. TestBrowseErrorIsTold
// 13. Only the last request for a directory counts.
//     TestOnlyTheLastBrowseCounts
// 14. Escape, "取消", the close button and a press outside close it; mod+Enter
//     uses the directory. TestCloseWays
// 15. In a narrow window it is a sheet, without the hint of keys.
//     TestNarrowWindowIsASheet
// 16. Moving the highlight makes no new element. TestHighlightMakesNothing
//
// Adding on a machine
// 17. With none online it says so in a toast. TestAddWithNoMachineOnline
// 18. With one online it goes straight to its directories.
//     TestAddWithOneMachineOnline
// 19. With several it asks which: offline ones are locked, and the answer
//     reaches the caller with the node. TestAddAsksWhichMachine
//
// File picker
// 20. With nothing typed it lists the open files, or asks for a name.
//     TestPickerListsOpenFiles
// 21. Typing asks the node once, after a pause, for 50 files at most;
//     directories are left out. TestPickerSearchesAfterAPause
// 22. Arrows wrap, Enter picks, mod+Enter picks for the editor.
//     TestPickerKeys
// 23. The pointer lights a file and a click picks it. TestPickerPointer
// 24. Without a match it says so, and clearing the box drops the old matches.
//     TestPickerNoMatchAndClearing
// 25. A failed search is told in a toast. TestPickerSearchFails
// 26. A workspace that is gone says so. TestPickerWorkspaceGone
// 27. mod+P, Escape and leaving the page close it.
//     TestPickerCloses
// 28. Moving the lit file makes no new element. TestPickerHighlightMakesNothing
// 29. In the window, mod+P opens it over the session's workspace, and asks to
//     open a session on any other page. TestShortcutOpensThePicker

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/workspace"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// TestMain keeps the store the window writes in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "workspace-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// rig is a window with the dialogs' host over the fixture's nodes.
type rig struct {
	t   *testing.T
	tt  *ui.Tester
	c   *ui.Context
	m   *state.App
	nav *nav.Nav
	act state.Actions
	// searches are the requests the nodes got for files, and searchFails what they answer instead.
	searches    []*nodev1.SearchFilesRequest
	searchFails error
}

// files counts the searches of a node.
type files struct {
	nodev1connect.FileServiceClient
	r *rig
}

func (f files) SearchFiles(ctx context.Context, req *nodev1.SearchFilesRequest) (*nodev1.SearchFilesResponse, error) {
	f.r.searches = append(f.r.searches, req)
	if f.r.searchFails != nil {
		return nil, f.r.searchFails
	}
	return f.FileServiceClient.SearchFiles(ctx, req)
}

type spy struct {
	state.Actions
	r *rig
}

func (s spy) Node(id string) *state.NodeClients {
	n := *s.Actions.Node(id)
	n.Files = files{n.Files, s.r}
	return &n
}

func newRig(t *testing.T, w, h float32) *rig {
	return newRigWith(t, w, h, func(a state.Actions) state.Actions { return a })
}

// newRigWith makes the actions of the dialogs by wrapping the fixture's.
func newRigWith(t *testing.T, w, h float32, wrap func(state.Actions) state.Actions) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		r.c = ui.Current()
		r.m = state.New()
		r.nav = nav.Use()
		r.act = wrap(spy{fixture.NewInstant(r.m), r})
		toast.Viewport()
		workspace.Host(r.m, r.act)
	}, w, h)
	r.tt.Frame()
	t.Cleanup(r.tt.Close)
	return r
}

func (r *rig) click(s string) {
	r.t.Helper()
	if err := r.tt.Click(s); err != nil {
		r.t.Fatal(err)
	}
}

// open is whether the directory dialog shows.
func (r *rig) open() bool {
	return r.tt.HasText("使用这个目录") || r.tt.HasText("打开该工作区")
}

func (r *rig) dir(node string, done func(string)) {
	workspace.Directory(r.c, node, done)
	r.tt.Frame()
}

// rows are the options the list shows, in order.
func (r *rig) rows() []string {
	var out []string
	for _, a := range r.tt.AccessAll() {
		if a.Role == ui.RoleListItem && a.Selectable {
			out = append(out, a.Name)
		}
	}
	return out
}

// lit is the highlighted option.
func (r *rig) lit() string {
	for _, a := range r.tt.AccessAll() {
		if a.Role == ui.RoleListItem && a.Selected {
			return a.Name
		}
	}
	return ""
}

func (r *rig) access(label string) ui.AccessInfo {
	r.t.Helper()
	a, ok := r.tt.AccessNamed(label)
	if !ok {
		r.t.Fatalf("no %q in %q", label, r.tt.Texts())
	}
	return a
}

// field is the text box named label: a label of its own may share the name.
func (r *rig) field(label string) ui.AccessInfo {
	r.t.Helper()
	a, ok := r.tt.AccessByRole(ui.RoleTextField, label)
	if !ok {
		r.t.Fatalf("no text box %q in %q", label, r.tt.Texts())
	}
	return a
}

func (r *rig) disabled(label string) bool { return r.access(label).Disabled }

func (r *rig) node(id string) *state.Node {
	for _, n := range r.m.Nodes.Peek() {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// setNode puts a node online or offline, as windows or not.
func (r *rig) setNode(id string, online bool, os string) {
	n := r.node(id)
	info := &hubv1.Node{Name: "nodes/" + id, Title: n.Info.Peek().GetTitle(), State: hubv1.NodeState_NODE_STATE_OFFLINE}
	if online {
		info.State, info.Info = hubv1.NodeState_NODE_STATE_ONLINE, &nodev1.NodeInfo{Os: os}
	}
	n.Info.Set(info)
}

func same[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func sameList(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

var home = []string{".config", "Documents", "Downloads", "Music", "notes", "projects", "trizano"}

func TestDirectoryOpensAtHome(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	for _, text := range []string{"添加工作区", "选择 Mac mini 上的一个目录，智能体会在这里工作。", "Users", "me", "使用这个目录"} {
		if !r.tt.HasExactText(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
	// readme.txt is a file.
	sameList(t, r.rows(), home)
	same(t, r.tt.Focused("子目录"), true)
	same(t, r.lit(), ".config")
	if u := r.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads %v", u)
	}
}

func TestDirectoryClickGoesInAndUpHighlightsTheWayBack(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.click("projects")
	sameList(t, r.rows(), []string{"alpha", "beta", "web-ui"})
	r.click("上一级")
	same(t, r.lit(), "projects")
	// The button has the focus; the list takes Enter.
	r.tt.Focus("子目录")
	r.tt.Key(0, ui.KeyEnter)
	sameList(t, r.rows(), []string{"alpha", "beta", "web-ui"})
}

func TestBackAndForward(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	same(t, r.disabled("后退"), true)
	same(t, r.disabled("前进"), true)
	r.click("projects")
	r.click("beta")
	same(t, r.disabled("后退"), false)
	r.click("后退")
	sameList(t, r.rows(), []string{"alpha", "beta", "web-ui"})
	same(t, r.disabled("前进"), false)
	r.click("后退")
	sameList(t, r.rows(), home)
	same(t, r.disabled("后退"), true)
	r.click("前进")
	r.click("前进")
	same(t, r.disabled("前进"), true)
	// Going somewhere else drops what was ahead.
	r.click("后退")
	r.click("后退")
	r.click("notes")
	same(t, r.disabled("前进"), true)
}

func TestCrumbGoesThere(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.click("Users")
	sameList(t, r.rows(), []string{"me"})
	r.click("/")
	sameList(t, r.rows(), []string{"srv", "tmp", "Users"})
}

func TestFilterNarrowsAndEscapeClearsItFirst(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.click("筛选子目录")
	r.tt.Type("do")
	sameList(t, r.rows(), []string{"Documents", "Downloads"})
	r.tt.Type("zz")
	sameList(t, r.rows(), nil)
	if !r.tt.HasText("没有匹配的子目录") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.tt.Key(0, ui.KeyEscape)
	same(t, r.open(), true)
	sameList(t, r.rows(), home)
	r.tt.Key(0, ui.KeyEscape)
	same(t, r.open(), false)
}

func TestKeyboardMovesAndGoes(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.tt.Key(0, ui.KeyDown)
	same(t, r.lit(), "Documents")
	r.tt.Key(0, ui.KeyEnd)
	same(t, r.lit(), "trizano")
	r.tt.Key(0, ui.KeyUp)
	same(t, r.lit(), "projects")
	r.tt.Key(0, ui.KeyHome)
	same(t, r.lit(), ".config")
	// Letters find a name from the highlighted one on.
	r.tt.Key(0, ui.KeyN)
	same(t, r.lit(), "notes")
	r.tt.Key(0, ui.KeyEnter)
	sameList(t, r.rows(), nil)
	r.tt.Key(0, ui.KeyBackspace)
	same(t, r.lit(), "notes")
	r.tt.Key(0, ui.KeyBackslash)
	sameList(t, r.rows(), []string{"me"})
	r.tt.Key(0, ui.KeyRight)
	r.tt.Key(0, ui.KeyLeft)
	same(t, r.lit(), "me")
	// The filter takes "/" and "\" as going in and up, and keeps no text.
	r.click("筛选子目录")
	r.tt.Type("/")
	sameList(t, r.rows(), home)
	r.tt.Type(`\`)
	sameList(t, r.rows(), []string{"me"})
	same(t, r.field("筛选子目录").Value, "")
}

func TestEditPath(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.click("编辑路径")
	same(t, r.tt.Focused("路径"), true)
	same(t, r.field("路径").Value, "/Users/me")
	r.tt.Type("~/projects")
	r.tt.Key(0, ui.KeyEnter)
	sameList(t, r.rows(), []string{"alpha", "beta", "web-ui"})
	same(t, r.tt.Focused("子目录"), true)
	// Escape leaves the box and not the dialog.
	r.click("编辑路径")
	r.tt.Key(0, ui.KeyEscape)
	same(t, r.open(), true)
	same(t, r.tt.Focused("子目录"), true)
	// The shortcut opens it from the list.
	r.tt.Key(ui.Cmd, ui.KeyL)
	same(t, r.tt.Focused("路径"), true)
}

func TestNewFolder(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.click("新建文件夹")
	same(t, r.disabled("新建文件夹"), true)
	same(t, r.disabled("创建"), true)
	r.tt.Type("Music")
	same(t, r.disabled("创建"), false)
	r.tt.Key(0, ui.KeyEnter)
	if !r.tt.HasText("无法新建文件夹") || !r.tt.HasText("已有同名的文件或文件夹") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.tt.Type(" Photos ")
	r.click("创建")
	// It is entered, empty, and the form is gone.
	sameList(t, r.rows(), nil)
	same(t, r.tt.HasText("Photos"), true)
	same(t, r.tt.HasText("新文件夹名称"), false)
	same(t, r.tt.Focused("子目录"), true)
	// Cancel closes the form.
	r.click("新建文件夹")
	r.click("取消")
	same(t, r.tt.HasText("新文件夹名称"), false)
}

func TestUseMakesTheWorkspace(t *testing.T) {
	r := newRig(t, 1200, 800)
	var made string
	r.dir("mac-mini", func(w string) { made = w })
	r.click("projects")
	// With no title the node names it after the directory, which the box shows.
	same(t, r.field("工作区名称").Placeholder, "projects")
	r.click("使用这个目录")
	same(t, made, "workspaces/projects")
	same(t, r.open(), false)
	r.dir("mac-mini", func(w string) { made = w })
	r.click("projects")
	r.click("web-ui")
	r.click("工作区名称")
	r.tt.Type(" 前端 ")
	r.click("使用这个目录")
	same(t, made, "workspaces/前端")
	var titles []string
	for _, w := range r.node("mac-mini").Workspaces.Peek() {
		titles = append(titles, w.GetTitle()+"="+w.GetPath())
	}
	sameList(t, titles, []string{"trizano=/Users/me/trizano", "notes=/Users/me/notes", "projects=/Users/me/projects", "前端=/Users/me/projects/web-ui"})
}

func TestExistingWorkspaceIsOpened(t *testing.T) {
	r := newRig(t, 1200, 800)
	var opened string
	r.dir("mac-mini", func(w string) { opened = w })
	r.click("notes")
	if !r.tt.HasExactText("这个目录已是工作区「notes」") || !r.tt.HasExactText("打开该工作区") {
		t.Fatalf("texts %q", r.tt.Texts())
	}
	same(t, r.field("工作区名称").Value, "notes")
	same(t, r.field("工作区名称").Disabled, true)
	r.click("打开该工作区")
	same(t, opened, "workspaces/notes")
	same(t, len(r.node("mac-mini").Workspaces.Peek()), 2)
}

func TestWindowsDrives(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.setNode("vps", true, "windows")
	r.dir("vps", func(string) {})
	for _, text := range []string{"此电脑", "C:", "Users", "me"} {
		if !r.tt.HasExactText(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
	r.click("此电脑")
	sameList(t, r.rows(), []string{"C:", "D:"})
	same(t, r.disabled("使用这个目录"), true)
	same(t, r.disabled("新建文件夹"), true)
	same(t, r.field("工作区名称").Disabled, true)
	r.click("D:")
	sameList(t, r.rows(), []string{"photos"})
	same(t, r.disabled("使用这个目录"), false)
	r.click("上一级")
	same(t, r.lit(), "D:")
}

func TestBrowseErrorIsTold(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.click("编辑路径")
	r.tt.Type("/nope")
	r.tt.Key(0, ui.KeyEnter)
	if !r.tt.HasText("无法打开目录") || !r.tt.HasText("没有这个目录：/nope") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	sameList(t, r.rows(), home)
	same(t, r.open(), true)
}

// later is a call of a scope that waits to be answered.
type later struct {
	fn   func(context.Context) error
	done func(error)
	off  bool
}

type waiting struct {
	state.Actions
	calls *[]*later
}

type scope struct {
	state.Scope
	calls *[]*later
}

func (w waiting) Scope() state.Scope { return scope{w.Actions.Scope(), w.calls} }

func (s scope) Do(fn func(context.Context) error, done func(error)) func() {
	l := &later{fn: fn, done: done}
	*s.calls = append(*s.calls, l)
	return func() { l.off = true }
}

// answer answers a call, unless it was cancelled.
func (l *later) answer() {
	if !l.off {
		l.done(l.fn(context.Background()))
	}
}

func TestOnlyTheLastBrowseCounts(t *testing.T) {
	var calls []*later
	r := newRigWith(t, 1200, 800, func(a state.Actions) state.Actions { return waiting{a, &calls} })
	r.dir("mac-mini", func(string) {})
	calls[0].answer()
	r.tt.Frame()
	r.click("projects")
	r.click("notes")
	if len(calls) != 3 || !calls[1].off || calls[2].off {
		t.Fatalf("calls %d, cancelled %v %v", len(calls), calls[1].off, calls[2].off)
	}
	// The answers come back the other way round.
	calls[2].answer()
	calls[1].answer()
	r.tt.Frame()
	sameList(t, r.rows(), nil)
	same(t, r.tt.HasExactText("notes"), true)
	same(t, r.tt.HasExactText("projects"), false)
}

func TestCloseWays(t *testing.T) {
	r := newRig(t, 1200, 800)
	var opened []string
	done := func(w string) { opened = append(opened, w) }
	r.dir("mac-mini", done)
	r.tt.Key(0, ui.KeyEscape)
	same(t, r.open(), false)
	r.dir("mac-mini", done)
	r.click("取消")
	same(t, r.open(), false)
	r.dir("mac-mini", done)
	r.click("Close")
	same(t, r.open(), false)
	r.dir("mac-mini", done)
	// A press outside the dialog.
	r.tt.ClickAt(ui.Point{X: 20, Y: 20})
	same(t, r.open(), false)
	sameList(t, opened, nil)
	// The shortcut uses the directory, from the list and from a text box.
	r.dir("mac-mini", done)
	r.click("notes")
	r.tt.Key(ui.Cmd, ui.KeyEnter)
	sameList(t, opened, []string{"workspaces/notes"})
	same(t, r.open(), false)
	r.dir("mac-mini", done)
	r.click("筛选子目录")
	r.tt.Key(ui.Cmd, ui.KeyEnter)
	same(t, len(opened), 2)
}

func TestNarrowWindowIsASheet(t *testing.T) {
	r := newRig(t, 390, 844)
	r.dir("mac-mini", func(string) {})
	if r.tt.HasText("在列表里输入字母定位") {
		t.Error("the hint of keys shows")
	}
	use, _ := r.tt.Find("使用这个目录")
	cancel, _ := r.tt.Find("取消")
	// The buttons are a column from the bottom, as wide as the sheet.
	if !(use.Y < cancel.Y) || use.W < 300 {
		t.Errorf("use %v cancel %v", use, cancel)
	}
	shut, _ := r.tt.Find("Close")
	same(t, shut.W, 44)
	// It sticks to the bottom of the window.
	if cancel.Y+cancel.H < 790 {
		t.Errorf("the sheet ends at %v", cancel.Y+cancel.H)
	}
	wide := newRig(t, 1200, 800)
	wide.dir("mac-mini", func(string) {})
	same(t, wide.tt.HasText("在列表里输入字母定位"), true)
}

func TestHighlightMakesNothing(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	before := r.tt.Stats()
	r.tt.Key(0, ui.KeyDown)
	r.tt.Key(0, ui.KeyDown)
	same(t, r.lit(), "Downloads")
	same(t, r.tt.Stats().Made-before.Made, 0)
}

func TestAddWithNoMachineOnline(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.tt.Key(0, ui.KeyEscape)
	r.setNode("mac-mini", false, "")
	r.setNode("vps", false, "")
	workspace.Add(r.c, func(string, string) { t.Error("done") })
	r.tt.Frame()
	if !r.tt.HasText("没有在线的机器") || !r.tt.HasText("请先在机器页面连接至少一台机器。") || r.open() || r.tt.HasText("选择机器") {
		t.Errorf("texts %q", r.tt.Texts())
	}
}

func TestAddWithOneMachineOnline(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.dir("mac-mini", func(string) {})
	r.tt.Key(0, ui.KeyEscape)
	r.setNode("vps", false, "")
	var node, ws string
	workspace.Add(r.c, func(n, w string) { node, ws = n, w })
	r.tt.Frame()
	same(t, r.tt.HasText("选择机器"), false)
	same(t, r.tt.HasExactText("选择 Mac mini 上的一个目录，智能体会在这里工作。"), true)
	r.click("trizano")
	r.click("打开该工作区")
	same(t, node+" "+ws, "mac-mini workspaces/trizano")
}

func TestAddAsksWhichMachine(t *testing.T) {
	r := newRig(t, 1200, 800)
	var node, ws string
	workspace.Add(r.c, func(n, w string) { node, ws = n, w })
	r.tt.Frame()
	for _, text := range []string{"选择机器", "选择要添加工作区的机器。", "Mac mini", "VPS", "家里电脑", "离线"} {
		if !r.tt.HasExactText(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
	same(t, r.disabled("家里电脑"), true)
	same(t, r.disabled("VPS"), false)
	r.click("VPS")
	same(t, r.tt.HasText("选择机器"), false)
	same(t, r.tt.HasExactText("选择 VPS 上的一个目录，智能体会在这里工作。"), true)
	r.tt.Key(ui.Cmd, ui.KeyEnter)
	same(t, node+" "+ws, "vps workspaces/me")
}

const ws = "workspaces/trizano"

func (r *rig) pick(tabs []string, picked *[]string) {
	workspace.PickFile(r.c, "mac-mini", ws, tabs, func(path string, inEditor bool) {
		*picked = append(*picked, fmt.Sprint(path, inEditor))
	})
	r.tt.Frame()
}

func (r *rig) picking() bool {
	return r.tt.HasText("按名称查找文件…") || r.tt.Focused("按名称查找文件")
}

// typeAndWait types text and lets the pause before the search pass.
func (r *rig) typeAndWait(text string) {
	r.tt.Type(text)
	r.tt.Advance(100 * time.Millisecond)
}

// The files of the fixture's workspace that have "app" in order, the
// shortest path first.
var apps = []string{"native/app/app.go", "native/app/workspace/files.go", "native/app/sidebar/sidebar.go", "native/app/workspace/dialog.go"}

func TestPickerListsOpenFiles(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.pick([]string{"README.md", "native/app/app.go"}, &picked)
	sameList(t, r.rows(), []string{"README.md", "native/app/app.go"})
	same(t, r.tt.Focused("按名称查找文件"), true)
	same(t, r.tt.HasExactText("app.go"), true)
	same(t, r.tt.HasExactText("native/app"), true)
	r.tt.Key(0, ui.KeyEscape)
	r.pick(nil, &picked)
	sameList(t, r.rows(), nil)
	same(t, r.tt.HasExactText("输入文件名查找"), true)
	if u := r.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads %v", u)
	}
}

func TestPickerSearchesAfterAPause(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.pick(nil, &picked)
	r.tt.Type("wk")
	r.tt.Advance(40 * time.Millisecond)
	r.tt.Type("p")
	r.tt.Advance(40 * time.Millisecond)
	same(t, len(r.searches), 0)
	r.tt.Advance(100 * time.Millisecond)
	// One search for what was typed, of at most 50 files; the directory that matches is left out.
	same(t, len(r.searches), 1)
	same(t, r.searches[0].GetQuery()+" "+r.searches[0].GetWorkspace(), "wkp "+ws)
	same(t, r.searches[0].GetLimit(), 50)
	sameList(t, r.rows(), []string{"native/app/workspace/files.go", "native/app/workspace/dialog.go"})
	// Spaces around the query do not count.
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.typeAndWait("  ")
	same(t, len(r.searches), 1)
}

func TestPickerKeys(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.pick(nil, &picked)
	r.typeAndWait("app")
	sameList(t, r.rows(), apps)
	same(t, r.lit(), apps[0])
	r.tt.Key(0, ui.KeyDown)
	same(t, r.lit(), apps[1])
	r.tt.Key(0, ui.KeyUp)
	r.tt.Key(0, ui.KeyUp)
	same(t, r.lit(), apps[3])
	r.tt.Key(0, ui.KeyDown)
	same(t, r.lit(), apps[0])
	r.tt.Key(0, ui.KeyDown)
	r.tt.Key(0, ui.KeyEnter)
	sameList(t, picked, []string{apps[1] + "false"})
	same(t, r.picking(), false)
	r.pick(nil, &picked)
	r.typeAndWait("app")
	r.tt.Key(ui.Cmd, ui.KeyEnter)
	sameList(t, picked, []string{apps[1] + "false", apps[0] + "true"})
}

func TestPickerPointer(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.pick(nil, &picked)
	r.typeAndWait("app")
	if err := r.tt.Hover(apps[2]); err != nil {
		t.Fatal(err)
	}
	same(t, r.lit(), apps[2])
	r.click(apps[3])
	sameList(t, picked, []string{apps[3] + "false"})
	same(t, r.picking(), false)
}

func TestPickerNoMatchAndClearing(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.pick(nil, &picked)
	r.typeAndWait("zzz")
	same(t, r.tt.HasExactText("没有匹配的文件"), true)
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.tt.Type("app")
	r.tt.Advance(100 * time.Millisecond)
	same(t, len(r.rows()), 4)
	// Clearing the box drops the matches at once, before any search runs.
	r.tt.Key(ui.Cmd, ui.KeyA)
	r.tt.Key(0, ui.KeyBackspace)
	sameList(t, r.rows(), nil)
	same(t, r.tt.HasExactText("输入文件名查找"), true)
	// Arrows and Enter with nothing listed do nothing.
	r.tt.Key(0, ui.KeyEnter)
	same(t, len(picked), 0)
	same(t, r.picking(), true)
}

func TestPickerSearchFails(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.searchFails = connect.NewError(connect.CodeUnavailable, "节点不可达")
	r.pick(nil, &picked)
	r.typeAndWait("app")
	if !r.tt.HasText("无法查找文件") || !r.tt.HasText("节点不可达") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	same(t, r.picking(), true)
}

func TestPickerWorkspaceGone(t *testing.T) {
	r := newRig(t, 1200, 800)
	workspace.PickFile(r.c, "mac-mini", "workspaces/gone", nil, nil)
	r.tt.Frame()
	same(t, r.tt.HasExactText("这个工作区已不存在，没有文件可找"), true)
	// It goes while the dialog is open too.
	r.tt.Key(0, ui.KeyEscape)
	var picked []string
	r.pick(nil, &picked)
	n := r.node("mac-mini")
	n.Workspaces.Set(n.Workspaces.Peek()[1:])
	r.tt.Frame()
	same(t, r.tt.HasExactText("这个工作区已不存在，没有文件可找"), true)
}

func TestPickerCloses(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.pick(nil, &picked)
	r.tt.Key(ui.Cmd, ui.KeyP)
	same(t, r.picking(), false)
	r.pick(nil, &picked)
	r.tt.Key(0, ui.KeyEscape)
	same(t, r.picking(), false)
	r.pick(nil, &picked)
	r.nav.Go(nav.Parse("/s/mac-mini/s1"))
	r.tt.Frame()
	same(t, r.picking(), false)
	same(t, len(picked), 0)
}

func TestPickerHighlightMakesNothing(t *testing.T) {
	var picked []string
	r := newRig(t, 1200, 800)
	r.pick(nil, &picked)
	r.typeAndWait("app")
	before := r.tt.Stats()
	r.tt.Key(0, ui.KeyDown)
	r.tt.Key(0, ui.KeyDown)
	same(t, r.lit(), apps[2])
	same(t, r.tt.Stats().Made-before.Made, 0)
}

func TestShortcutOpensThePicker(t *testing.T) {
	var m *state.App
	var n *nav.Nav
	tt := ui.NewTester(func() {
		theme.Use()
		m = state.New()
		n = nav.Use()
		app.View(m, fixture.NewInstant(m))
	}, 1200, 800)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	tt.Frame()
	// Nothing to look in on Home.
	tt.Key(ui.Cmd, ui.KeyP)
	same(t, tt.HasText("先打开一个会话或项目"), true)
	same(t, tt.HasText("按名称查找文件"), false)
	n.Go(nav.SessionOf(state.SessionKey{Node: "mac-mini", Session: "s1"}))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyP)
	same(t, tt.Focused("按名称查找文件"), true)
	tt.Type("app")
	tt.Advance(100 * time.Millisecond)
	tt.Key(0, ui.KeyEnter)
	// The file opens in the session's files pane, as a tab.
	same(t, tt.HasText("打开的文件"), true)
	// It is the workspace of the session: s5 is the VPS's, which has no files of the fixture's.
	n.Go(nav.SessionOf(state.SessionKey{Node: "vps", Session: "s5"}))
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Type("app")
	tt.Advance(100 * time.Millisecond)
	same(t, tt.HasExactText("没有匹配的文件"), true)
}

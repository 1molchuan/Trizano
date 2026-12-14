package filespane

// The files pane as a user sees it, over the fixture's workspace trizano of
// Mac mini:
//
//  1. With no file open the pane says to choose one, the path row names the
//     workspace, and the tree lists the top folders first, then the files,
//     the ignored folder dimmed (TestEmptyPaneShowsTheTree).
//  2. A click on a folder's row opens it, listing its entries, and another
//     closes it; the collapse-all button closes every one
//     (TestFoldersOpenAndClose).
//  3. In the tree Down and Up move the cursor, Right opens a folder and
//     then goes into it, Left closes it or goes out, and Enter opens the
//     file under the cursor as a tab of its own (TestTreeKeys).
//  4. A click on a file opens it in the preview tab (italic); a click on
//     another file takes that tab's place; a double click pins it
//     (TestPreviewTabIsReplacedUntilPinned).
//  5. A click on a tab shows its file; its close button, or a middle click,
//     closes it, and the next tab shows (TestTabsSwitchAndClose).
//  6. A tab's menu closes the others or those to its right, and copies the
//     file's path (TestTabMenu).
//  7. A file with unsaved edits shows a dot in its tab; closing it asks first,
//     keeps it when cancelled, drops the edits when they are given up
//     (TestUnsavedTabAsksBeforeClosing) and saves them, then closes, when asked
//     to (TestClosingAnUnsavedTabCanSaveItFirst); a file that cannot be saved
//     stays open, with what went wrong
//     (TestATabThatCannotBeSavedStaysOpenAndSaysSo). Closing several tabs
//     asks once for all of them (TestClosingSeveralTabsAsksOnceForAllTheirEdits,
//     TestClosingSeveralTabsCanSaveThemAll); the setting of closing unsaved
//     tabs answers the question before it is asked
//     (TestSettingAnswersTheQuestionOfClosingUnsavedTabs); "全部保存"'s keys
//     save every file with unsaved edits (TestSaveAllSavesEveryFileWithUnsavedEdits).
//  8. The path row's segments show their folder in the tree; past three
//     segments the middle folds into "…", whose menu lists them
//     (TestBreadcrumb).
//  9. A code file shows as numbered lines, the line asked for marked; "编辑"
//     puts it in the editor, where a change is kept in the tab's dot
//     (TestCodePreviewThenEdit).
// 10. A Markdown file shows rendered, its relative link opens the file it
//     names, and "源码" shows its text as code and "预览" back
//     (TestMarkdownPreview).
// 11. An image shows fitted into the pane; a click opens it large
//     (TestImagePreview).
// 12. A binary file says it cannot be previewed and offers its download; one
//     outside the workspace offers its path to copy (TestBinaryFiles).
// 13. A file too long to read whole shows in the large file viewer, with its
//     size and where it is, and "结尾" and "开头" go to its ends; a number
//     of percent goes to that place (TestLargeFile).
// 14. A file outside the workspace opens read only, the path row naming
//     what it is; one the node refuses tells why, with ways out
//     (TestExternalFiles).
// 15. The tree's menu on a file offers the editor, the path, the relative
//     path and the download; on a folder, the upload as well
//     (TestTreeMenu).
// 16. The "more" menu's wrapping changes the setting, the tree's side moves
//     the tree, and refresh lists the folders again (TestMoreMenu).
// 17. The tree's button hides and shows it, and in a narrow pane it floats over
//     the file until it is chosen from (TestTreeToggleAndNarrow).
// 18. A file uploaded shows in its folder, which opens, and says so
//     (TestUpload).
// 19. A script that takes the open file shows as "运行", which runs it in a
//     terminal of the pane; mod+r does too (TestRunButton).
// 20. A session ending its turn lists the folders and reads the file again
//     (TestTurnEndRefreshes).
// 21. A phone shows no editor: no "编辑" button, the file read only
//     (TestPhoneHasNoEditor).
// 22. A session's path opens as Open says: in the workspace, the workspace
//     itself as the tree, outside it read once, refused with a way out
//     (TestOpen).
// 23. Choosing another file, or a refresh that finds the tree as it was,
//     makes no row of the tree anew (TestTreeRowsStay).
// 24. The settings of the code font size and wrapping restyle the preview
//     (TestCodeSettings).
// 25. The tabs fade out at an end with more tabs scrolled away past it
//     (TestTabsFadeOutWhereMoreAreScrolledAway).
// 26. A Word file renders natively on desktop without needing a web view,
//     and keeps the fallback action in its toolbar (TestDocxWithoutWebView).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "filespane-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const trizanoWs = "mac-mini/workspaces/trizano"

var s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}

// rig is a session's page of the stage over the sample data, with the files pane.
type rig struct {
	t      *testing.T
	tt     *ui.Tester
	m      *state.App
	act    state.Actions
	n      *nav.Nav
	ps     *layout.Panes
	set    *settings.Settings
	f      *Files
	opened []string
	// noEditor says no editor is there to open files in, as in a browser.
	noEditor bool
	// ide stands for the IDE window's panel: the workspace, and no session.
	ide panes.Props
}

func newRig(t *testing.T, w, h float32) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey} {
			st.Local.Remove(k)
		}
		r.set = settings.Use()
		r.set.CodeWrap.Set(false)
		r.set.CodeFontSize.Set(13)
		r.m, r.n, r.ps = state.New(), nav.Use(), panes.Use()
		r.act = fixture.NewInstant(r.m)
		r.ide = panes.Props{M: r.m, Act: r.act, Scope: "ide:" + trizanoWs, Key: state.SessionKey{Node: "mac-mini"},
			Workspace: ui.NewMemo(func() *nodev1.Workspace { return r.m.Nodes.Peek()[0].Workspaces.Peek()[0] })}
		scripts.Keep(r.m, r.act)
		editor.Host(r.m, r.act, editor.Hooks{ReloadScripts: func(string, string) {}, Dirty: func(bool) {}})
		r.f = Host(r.m, r.act, Hooks{
			OpenIn: func(node, path string, line int, dir bool) { r.opened = append(r.opened, path) },
			Editor: func() (string, func(float32) ui.Element) {
				return "VS Code", func(float32) ui.Element { return ui.Box() }
			},
			CanOpenIn: func() bool { return !r.noEditor },
		})
		stage.Keep(r.m, r.act)
		r.n.View(func() {
			stage.View(r.m, r.act, stage.Hooks{
				Hooks: panes.Hooks{
					Sidebar: panes.Sidebar{Away: func() bool { return false }, Open: func() bool { return true }, Fold: func(bool) {}, Drawer: func(bool) {}, Trigger: func() {}},
					Pill:    func(*state.Session) {}, OpenURL: func(panes.Props, string) {},
				},
				Header: func(key state.SessionKey, _ *stage.Pane, trailing func()) {
					ui.Row().Style(s.Height(theme.TopBar)).Children(func() { trailing() })
				},
				Timeline: func(key state.SessionKey) {
					ui.OnCleanup(r.act.Watch(key))
					ui.Box().Style(s.Grow(1))
				},
				Composer:   func(key state.SessionKey) {},
				NewSession: func(layout.Hints, *stage.Pane, func(state.SessionKey)) {},
			})
		})
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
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

// open shows the session with its files pane, maximized so that it is wide.
func (r *rig) open(files ...string) {
	r.n.Go(nav.SessionOf(s1))
	r.tt.Frame()
	r.ps.Open(scopeOf(s1), layout.Files)
	r.ps.ToggleMaximized(scopeOf(s1))
	for _, p := range files {
		r.ps.OpenFile(scopeOf(s1), trizanoWs, p, 0)
	}
	r.settle()
}

func (r *rig) settle() { r.tt.Advance(time.Second) }

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.settle()
}

func (r *rig) has(text string, want bool) {
	r.t.Helper()
	if r.tt.HasText(text) != want {
		r.t.Fatalf("%q shown: %v, want %v; texts %q", text, !want, want, r.tt.Texts())
	}
}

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

// tab is the tab of a file, not the tree's row of it.
func (r *rig) tab(name string) ui.AccessInfo {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Name == name && a.Role == ui.RoleTab {
			return a
		}
	}
	r.t.Fatalf("no tab %q", name)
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

func centre(a ui.AccessInfo) ui.Point {
	return ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2}
}

func (r *rig) clickAt(a ui.AccessInfo) { r.tt.ClickAt(centre(a)); r.settle() }

// focusTree puts the focus in the tree by a click below its rows, which the
// sample workspace's folders and files do not reach.
func (r *rig) focusTree() {
	a := r.element("文件树")
	r.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H - 4})
	r.settle()
}

func (r *rig) double(name string) {
	r.tt.ClickCount(centre(r.element(name)), 2)
	r.settle()
}

func (r *rig) files() layout.FilesState { return r.ps.Files(trizanoWs) }

func (r *rig) key(k ui.Key) { r.tt.Key(0, k); r.settle() }

func TestEmptyPaneShowsTheTree(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.has("在文件树里选择一个文件。", true)
	r.has("trizano", true)
	var names []string
	for _, a := range r.tt.AccessAll() {
		if a.Role == ui.RoleTreeItem && a.Bounds.W > 0 {
			names = append(names, a.Name)
		}
	}
	want := []string{".trizano", ".vscode", "assets", "big", "bin", "docs", "empty", "logs", "node_modules", "src", "Makefile", "README.md", "logo.png"}
	if strings.Join(names, ",") != strings.Join(want[:10], ",")+",logo.png,Makefile,README.md" {
		t.Fatalf("rows %q", names)
	}
}

func TestFoldersOpenAndClose(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.click("src")
	for _, p := range []string{"src/main.go", "src/util", "src/long.go"} {
		r.element(p)
	}
	r.click("src")
	if r.exists("src/main.go") {
		t.Fatal("src stays open")
	}
	r.click("src")
	r.click("docs")
	r.element("docs/guide.md")
	r.click("全部折叠")
	if r.exists("src/main.go") || r.exists("docs/guide.md") {
		t.Fatal("collapse all leaves folders open")
	}
}

func TestTreeKeys(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.focusTree()
	v := r.f.of(trizanoWs)
	r.key(ui.KeyDown)
	r.key(ui.KeyDown)
	r.key(ui.KeyDown)
	if got := v.cursor.Peek(); got != "assets" {
		t.Fatalf("cursor %q", got)
	}
	for range 7 {
		r.key(ui.KeyDown)
	}
	if got := v.cursor.Peek(); got != "src" {
		t.Fatalf("cursor %q", got)
	}
	r.key(ui.KeyRight)
	r.element("src/main.go")
	r.key(ui.KeyRight)
	if got := v.cursor.Peek(); got != "src/util" {
		t.Fatalf("cursor %q after Right on an open folder", got)
	}
	r.key(ui.KeyLeft)
	if got := v.cursor.Peek(); got != "src" {
		t.Fatalf("cursor %q after Left", got)
	}
	r.key(ui.KeyLeft)
	if r.exists("src/main.go") {
		t.Fatal("Left leaves src open")
	}
	r.key(ui.KeyRight)
	r.key(ui.KeyDown)
	r.key(ui.KeyDown)
	r.key(ui.KeyDown)
	r.key(ui.KeyDown)
	r.key(ui.KeyEnter)
	if f := r.files(); f.Active != "src/main.go" || f.Preview != "" {
		t.Fatalf("files %+v", f)
	}
}

func TestPreviewTabIsReplacedUntilPinned(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.click("src")
	r.click("src/main.go")
	if f := r.files(); f.Active != "src/main.go" || f.Preview != "src/main.go" {
		t.Fatalf("files %+v", f)
	}
	r.click("src/server.go")
	if f := r.files(); len(f.Tabs) != 1 || f.Active != "src/server.go" || f.Preview != "src/server.go" {
		t.Fatalf("files %+v", f)
	}
	r.double("src/server.go")
	if f := r.files(); f.Preview != "" {
		t.Fatalf("files %+v", f)
	}
	r.click("src/feature.go")
	if f := r.files(); len(f.Tabs) != 2 {
		t.Fatalf("files %+v", f)
	}
}

func TestTabsSwitchAndClose(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/main.go", "src/server.go", "README.md")
	r.click("main.go")
	if r.files().Active != "src/main.go" {
		t.Fatalf("files %+v", r.files())
	}
	r.click("关闭 main.go")
	if f := r.files(); f.Active != "src/server.go" || len(f.Tabs) != 2 {
		t.Fatalf("files %+v", f)
	}
	at := centre(r.tab("README.md"))
	r.tt.PressButton(at, 2, 1)
	r.tt.ReleaseButton(at, 2)
	r.settle()
	if f := r.files(); len(f.Tabs) != 1 {
		t.Fatalf("files %+v", f)
	}
}

func TestTabMenu(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/main.go", "src/server.go", "README.md")
	if err := r.tt.RightClick("server.go"); err != nil {
		t.Fatal(err)
	}
	r.click("关闭右侧")
	if f := r.files(); len(f.Tabs) != 2 {
		t.Fatalf("files %+v", f)
	}
	if err := r.tt.RightClick("server.go"); err != nil {
		t.Fatal(err)
	}
	r.click("复制相对路径")
	if r.tt.Clipboard() != "src/server.go" {
		t.Fatalf("clipboard %q", r.tt.Clipboard())
	}
	if err := r.tt.RightClick("main.go"); err != nil {
		t.Fatal(err)
	}
	r.click("关闭其他")
	if f := r.files(); len(f.Tabs) != 1 || f.Tabs[0] != "src/main.go" {
		t.Fatalf("files %+v", f)
	}
}

// edited opens a file in the editor with a line typed into it: its tab has
// unsaved edits.
func (r *rig) edited(path string) {
	r.t.Helper()
	r.ps.OpenFile(scopeOf(s1), trizanoWs, path, 0)
	r.settle()
	r.click("在编辑器中编辑")
	if err := r.tt.Focus(path); err != nil {
		r.t.Fatal(err)
	}
	r.tt.Type("// edited\n")
	r.settle()
}

// onDisk is a file of the workspace as the node holds it.
func (r *rig) onDisk(path string) string {
	text, _ := fixture.File(r.act, "mac-mini", "workspaces/trizano", path)
	return text
}

func TestUnsavedTabAsksBeforeClosing(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.edited("src/main.go")
	if rect, ok := r.tt.Find("未保存"); !ok || rect.W == 0 {
		t.Fatalf("no dot: %v %v", rect, ok)
	}
	r.click("关闭 main.go")
	r.has("是否保存对「main.go」的修改？", true)
	r.tt.Key(0, ui.KeyEscape)
	r.settle()
	r.has("是否保存对「main.go」的修改？", false)
	if len(r.files().Tabs) != 1 {
		t.Fatal("cancelled, the tab closed")
	}
	r.click("关闭 main.go")
	r.click("放弃")
	if len(r.files().Tabs) != 0 {
		t.Fatalf("files %+v", r.files())
	}
	if strings.Contains(r.onDisk("src/main.go"), "edited") {
		t.Fatal("the edit was saved")
	}
}

func TestClosingAnUnsavedTabCanSaveItFirst(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.edited("src/main.go")
	r.click("关闭 main.go")
	r.click("保存")
	if len(r.files().Tabs) != 0 || !strings.Contains(r.onDisk("src/main.go"), "edited") {
		t.Fatalf("files %+v, disk %q", r.files(), r.onDisk("src/main.go"))
	}
}

func TestATabThatCannotBeSavedStaysOpenAndSaysSo(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.edited("src/main.go")
	fixture.SetFile(r.act, "mac-mini", "workspaces/trizano", "src/main.go", "changed elsewhere\n")
	r.settle()
	r.click("关闭 main.go")
	r.click("保存")
	r.has("「main.go」未能保存", true)
	if len(r.files().Tabs) != 1 || r.files().Active != "src/main.go" || r.onDisk("src/main.go") != "changed elsewhere\n" {
		t.Fatalf("files %+v, disk %q", r.files(), r.onDisk("src/main.go"))
	}
}

// editedThree opens three files, the first two with unsaved edits.
func (r *rig) editedThree() {
	r.edited("src/main.go")
	r.edited("src/long.go")
	r.ps.OpenFile(scopeOf(s1), trizanoWs, "README.md", 0)
	r.settle()
}

func TestClosingSeveralTabsAsksOnceForAllTheirEdits(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.editedThree()
	if err := r.tt.RightClick("README.md"); err != nil {
		t.Fatal(err)
	}
	r.click("关闭其他")
	r.has("是否保存 2 个文件的修改？", true)
	r.has("src/main.go", true)
	r.has("src/long.go", true)
	r.tt.Key(0, ui.KeyEscape)
	r.settle()
	if len(r.files().Tabs) != 3 {
		t.Fatalf("cancelled, files %+v", r.files())
	}
	if err := r.tt.RightClick("README.md"); err != nil {
		t.Fatal(err)
	}
	r.click("关闭其他")
	r.click("全部放弃")
	if f := r.files(); len(f.Tabs) != 1 || f.Tabs[0] != "README.md" || strings.Contains(r.onDisk("src/main.go"), "edited") {
		t.Fatalf("files %+v", f)
	}
}

func TestClosingSeveralTabsCanSaveThemAll(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.editedThree()
	if err := r.tt.RightClick("README.md"); err != nil {
		t.Fatal(err)
	}
	r.click("关闭其他")
	r.click("全部保存")
	if f := r.files(); len(f.Tabs) != 1 || !strings.Contains(r.onDisk("src/main.go"), "edited") || !strings.Contains(r.onDisk("src/long.go"), "edited") {
		t.Fatalf("files %+v", f)
	}
}

func TestSettingAnswersTheQuestionOfClosingUnsavedTabs(t *testing.T) {
	for _, c := range []struct {
		way   settings.CloseUnsaved
		saved bool
	}{{settings.CloseSave, true}, {settings.CloseDiscard, false}} {
		r := newRig(t, 1400, 800)
		r.open()
		r.set.IDECloseUnsaved.Set(c.way)
		t.Cleanup(func() { r.set.IDECloseUnsaved.Set(settings.CloseAsk) })
		r.edited("src/main.go")
		r.click("关闭 main.go")
		r.has("是否保存对「main.go」的修改？", false)
		if len(r.files().Tabs) != 0 || strings.Contains(r.onDisk("src/main.go"), "edited") != c.saved {
			t.Fatalf("%s: files %+v, disk %q", c.way, r.files(), r.onDisk("src/main.go"))
		}
	}
}

func TestSaveAllSavesEveryFileWithUnsavedEdits(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.editedThree()
	r.tt.Key(ui.Ctrl|ui.Alt, ui.KeyS)
	r.settle()
	if !strings.Contains(r.onDisk("src/main.go"), "edited") || !strings.Contains(r.onDisk("src/long.go"), "edited") || r.tt.HasText("未保存") {
		t.Fatalf("disk %q, %q", r.onDisk("src/main.go"), r.onDisk("src/long.go"))
	}
	if len(r.files().Tabs) != 3 {
		t.Fatalf("files %+v", r.files())
	}
}

func TestBreadcrumb(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/util/helpers.go")
	r.click("src")
	if got := r.f.of(trizanoWs).cursor.Peek(); got != "src" {
		t.Fatalf("cursor %q", got)
	}
	r.ps.OpenFile(scopeOf(s1), trizanoWs, "node_modules/left-pad/index.js", 0)
	r.settle()
	r.ps.OpenFile(scopeOf(s1), trizanoWs, "a/b/c/d.txt", 0)
	r.settle()
	r.click("显示省略的文件夹")
	r.element("b")
	r.element("c")
}

func TestCodePreviewThenEdit(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.ps.OpenFile(scopeOf(s1), trizanoWs, "src/long.go", 150)
	r.settle()
	if !r.exists("src/long.go") {
		t.Fatalf("no preview: %q", r.tt.Texts())
	}
	if r.ps.FileEditMode(trizanoWs, "src/long.go") {
		t.Fatal("opened in the editor")
	}
	r.click("在编辑器中编辑")
	if !r.ps.FileEditMode(trizanoWs, "src/long.go") || r.exists("在编辑器中编辑") {
		t.Fatalf("not in the editor: %q", r.tt.Texts())
	}
}

func TestMarkdownPreview(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("README.md")
	r.has("一台常开的 hub 统一管理多台机器上的编码智能体。", true)
	link, ok := r.tt.Find("详见 使用指南，代码在 src/main.go。")
	if !ok {
		t.Fatalf("no link: %q", r.tt.Texts())
	}
	// The link is the words after "详见 ".
	r.tt.ClickAt(ui.Point{X: link.X + 70, Y: link.Y + link.H/2})
	r.settle()
	if r.files().Active != "docs/guide.md" {
		t.Fatalf("files %+v", r.files())
	}
	r.click("README.md")
	r.click("切换到源码")
	r.has("一台常开的 hub 统一管理多台机器上的编码智能体。", false)
	r.element("README.md")
	r.click("切换到渲染预览")
	r.has("一台常开的 hub 统一管理多台机器上的编码智能体。", true)
}

func TestImagePreview(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("docs/shot.png")
	r.click("全尺寸预览")
	r.element("图片预览")
	r.click("关闭预览")
	if r.exists("图片预览") {
		t.Fatal("the lightbox stays")
	}
}

func TestBinaryFiles(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("bin/tool.bin")
	r.has("无法预览此文件。", true)
	r.element("下载")
	// A PDF outside the workspace has its path to copy, where the web view is not there.
	r.ps.OpenFile(scopeOf(s1), trizanoWs, "/Users/me/report.pdf", 0)
	r.settle()
	r.has("无法预览此文件。", true)
	r.click("复制路径")
	if r.tt.Clipboard() != "/Users/me/report.pdf" {
		t.Fatalf("clipboard %q", r.tt.Clipboard())
	}
}

func TestLargeFile(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("logs/huge.log")
	r.has("文件较大，只读查看", true)
	r.has("约 0%", true)
	r.click("结尾")
	r.has("跟随中", true)
	r.has("约 100%", true)
	r.click("开头")
	r.has("约 0%", true)
	r.has("跟随中", false)
	r.clickAt(r.element("跳转到百分比"))
	r.tt.Type("50")
	r.click("跳转")
	if !r.tt.HasText("约 49%") && !r.tt.HasText("约 50%") && !r.tt.HasText("约 51%") {
		t.Fatalf("not at the middle: %q", r.tt.Texts())
	}
}

func TestExternalFiles(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.f.Open(s1, "/Users/me/.claude/CLAUDE.md", 0)
	r.settle()
	if r.files().Active != "/Users/me/.claude/CLAUDE.md" {
		t.Fatalf("files %+v", r.files())
	}
	r.has("外部文件", true)
	r.has("全局约定", true)
	if r.exists("在编辑器中编辑") || r.exists("下载") {
		t.Fatal("an external file offers to edit or download")
	}
	r.f.Open(s1, "/Users/me/.ssh/config", 0)
	r.settle()
	r.has("无法预览这个文件", true)
	r.has("在 VS Code 中打开", true)
	r.click("复制路径")
	if !strings.Contains(r.tt.Clipboard(), "/Users/me/.ssh/config") {
		t.Fatalf("clipboard %q", r.tt.Clipboard())
	}
	if r.files().Active != "/Users/me/.claude/CLAUDE.md" {
		t.Fatalf("files %+v", r.files())
	}
}

func TestTreeMenu(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.rightClick("README.md")
	r.has("上传文件到此目录", false)
	r.choose("复制路径", "复制路径")
	if r.tt.Clipboard() != "/Users/me/trizano/README.md" {
		t.Fatalf("clipboard %q", r.tt.Clipboard())
	}
	r.rightClick("README.md")
	r.choose("打开方式", "在 VS Code 中打开")
	if len(r.opened) != 1 || r.opened[0] != "/Users/me/trizano/README.md" {
		t.Fatalf("opened %q", r.opened)
	}
	r.rightClick("docs")
	r.has("上传文件到此目录", true)
	r.has("下载", false)
}

func TestMoreMenu(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/main.go")
	r.click("更多文件操作")
	r.click("自动换行")
	if !r.set.CodeWrap.Peek() {
		t.Fatal("wrapping stays off")
	}
	r.click("文件树位置")
	r.click("左侧")
	if r.files().TreeSide != layout.TreeLeft {
		t.Fatalf("files %+v", r.files())
	}
	before := r.f.of(trizanoWs).version.Peek()
	r.click("刷新")
	if r.f.of(trizanoWs).version.Peek() != before+1 {
		t.Fatal("no refresh")
	}
}

func TestTreeToggleAndNarrow(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/main.go")
	r.click("隐藏文件树")
	if r.files().Tree || r.exists("文件树") {
		t.Fatalf("files %+v", r.files())
	}
	r.click("显示文件树")
	r.element("文件树")

	// A narrow pane has the tree over the file, and puts it away as a file is chosen.
	n := newRig(t, 420, 800)
	n.open("src/main.go")
	if n.exists("文件树") {
		t.Fatal("the tree shows beside the file")
	}
	n.click("显示文件树")
	n.element("文件树")
	n.click("src")
	n.click("src/server.go")
	if n.exists("文件树") || n.files().Active != "src/server.go" {
		t.Fatalf("files %+v", n.files())
	}
}

func TestUpload(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.f.upload("mac-mini", trizanoWs, "workspaces/trizano", "docs", []local{{name: "new.txt", data: []byte("hi")}})
	r.settle()
	r.has("已上传 new.txt", true)
	r.has("目录：docs", true)
	r.element("docs/new.txt")
	if got := r.f.of(trizanoWs).cursor.Peek(); got != "docs/new.txt" {
		t.Fatalf("cursor %q", got)
	}
	if text, ok := fixture.File(r.act, "mac-mini", "workspaces/trizano", "docs/new.txt"); !ok || text != "hi" {
		t.Fatalf("stored %q %v", text, ok)
	}
}

// withFileScripts gives the workspace the scripts that take files: two for Go, one for Markdown.
func (r *rig) withFileScripts() {
	n := r.m.Nodes.Peek()[0]
	var out []*nodev1.Workspace
	for _, w := range n.Workspaces.Peek() {
		if w.GetName() == "workspaces/trizano" {
			w = proto.Clone(w).(*nodev1.Workspace)
			w.Scripts = append(w.Scripts,
				&nodev1.ProjectScript{Id: "go-run", Name: "go run", Command: "go run {file}", Extensions: []string{".go"}},
				&nodev1.ProjectScript{Id: "go-vet", Name: "go vet", Command: "go vet {file}", Extensions: []string{".go"}, Source: nodev1.ScriptSource_SCRIPT_SOURCE_NODE},
				&nodev1.ProjectScript{Id: "md-lint", Name: "markdownlint", Command: "markdownlint {file}", Extensions: []string{".md"}})
		}
		out = append(out, w)
	}
	n.Workspaces.Set(out)
	scripts.Of(r.m).Reload("mac-mini", "workspaces/trizano")
}

func TestRunButton(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/main.go")
	r.has("运行", false)
	r.withFileScripts()
	r.settle()
	// Two scripts take a Go file: a menu.
	r.click("运行当前文件脚本")
	r.has("go vet", true)
	r.has("本机", true)
	r.click("go run")
	if r.ps.Terminal(trizanoWs) == "" || r.ps.CurrentPane(scopeOf(s1)) != layout.Terminal {
		t.Fatalf("terminal %q, pane %q", r.ps.Terminal(trizanoWs), r.ps.CurrentPane(scopeOf(s1)))
	}
	// One takes a Markdown file: a button, and mod+r.
	r.ps.OpenFile(scopeOf(s1), trizanoWs, "README.md", 0)
	r.ps.Open(scopeOf(s1), layout.Files)
	r.settle()
	r.element("运行 markdownlint")
	before := r.ps.Terminal(trizanoWs)
	r.tt.Key(ui.Cmd, ui.KeyR)
	r.settle()
	if r.ps.Terminal(trizanoWs) == before {
		t.Fatalf("mod+r ran nothing: %q", r.ps.Terminal(trizanoWs))
	}
}

func TestTurnEndRefreshes(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	se := r.m.Session(s1)
	running := proto.Clone(se.Info.Peek()).(*nodev1.Session)
	running.State = nodev1.SessionState_SESSION_STATE_RUNNING
	se.Info.Set(running)
	r.settle()
	before := r.f.of(trizanoWs).version.Peek()
	idle := proto.Clone(running).(*nodev1.Session)
	idle.State = nodev1.SessionState_SESSION_STATE_IDLE
	se.Info.Set(idle)
	r.settle()
	if r.f.of(trizanoWs).version.Peek() != before+1 {
		t.Fatalf("version %d, was %d", r.f.of(trizanoWs).version.Peek(), before)
	}
}

func TestPhoneHasNoEditor(t *testing.T) {
	r := newRig(t, 390, 800)
	r.open("src/main.go")
	if r.exists("在编辑器中编辑") {
		t.Fatalf("a phone offers the editor: %q", r.tt.Texts())
	}
	if r.ps.FileEditMode(trizanoWs, "src/main.go") {
		t.Fatal("in the editor")
	}
}

func TestOpen(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.n.Go(nav.SessionOf(s1))
	r.tt.Frame()
	r.f.Open(s1, "/Users/me/trizano/src/main.go", 12)
	if f := r.files(); f.Active != "src/main.go" || f.Line != 12 {
		t.Fatalf("files %+v", f)
	}
	r.ps.CloseFile(trizanoWs, "src/main.go")
	r.f.Open(s1, "/Users/me/trizano", 0)
	r.f.Open(s1, "./", 0)
	if f := r.files(); len(f.Tabs) != 0 || r.ps.CurrentPane(scopeOf(s1)) != layout.Files {
		t.Fatalf("files %+v", f)
	}
	r.f.Open(s1, "  ", 0)
	r.f.Open(s1, "/Users/me/.claude/CLAUDE.md", 0)
	r.settle()
	if r.files().Active != "/Users/me/.claude/CLAUDE.md" {
		t.Fatalf("files %+v", r.files())
	}
	r.has("始终用中文回答", true)
	r.f.Open(s1, "/Users/me/.ssh/config", 0)
	r.settle()
	r.has("无法预览这个文件", true)
	if r.files().Active == "/Users/me/.ssh/config" {
		t.Fatal("a refused file opened")
	}
}

func TestTreeRowsStay(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.click("src")
	before := r.tt.Stats().Made
	r.f.refresh(trizanoWs)
	r.settle()
	r.f.setCursor(trizanoWs, "src/main.go")
	r.settle()
	if made := r.tt.Stats().Made - before; made != 0 {
		t.Fatalf("a refresh finding the tree as it was made %d nodes", made)
	}
}

func TestCodeSettings(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/long.go")
	before := r.tt.Image().Pix
	r.set.CodeFontSize.Set(20)
	r.settle()
	after := r.tt.Image().Pix
	same := len(before) == len(after)
	for i := 0; same && i < len(before); i++ {
		same = before[i] == after[i]
	}
	if same {
		t.Fatal("the font size left the preview as it was")
	}
}

func TestTabsFadeOutWhereMoreAreScrolledAway(t *testing.T) {
	r := newRig(t, 520, 800)
	r.open("src/main.go", "src/server.go", "README.md", "native/app/app.go", "native/state/state.go", "native/app/sidebar/sidebar.go")
	// The last tab shows, the first ones away to the left: a hovered tab at
	// that end fades into the pane's background.
	strip := r.element("打开的文件").Bounds
	at := ui.Point{X: strip.X + 30, Y: strip.Y + 4}
	r.tt.MoveTo(at)
	r.settle()
	edge, inside := r.tt.Image().RGBAAt(int(strip.X)+1, int(strip.Y+strip.H/2)), r.tt.Image().RGBAAt(int(strip.X)+60, int(strip.Y+strip.H/2))
	if edge.R < inside.R+8 {
		t.Errorf("the left end is %v, inside it %v", edge, inside)
	}
	// With the first tab shown there is nothing away to the left.
	r.ps.SelectFile(trizanoWs, "src/main.go")
	r.settle()
	r.tt.MoveTo(at)
	r.settle()
	edge, inside = r.tt.Image().RGBAAt(int(strip.X)+1, int(strip.Y+strip.H/2)), r.tt.Image().RGBAAt(int(strip.X)+60, int(strip.Y+strip.H/2))
	if edge.R > inside.R+2 {
		t.Errorf("the left end is faded with nothing away: %v, inside it %v", edge, inside)
	}
}

func TestDocxWithoutWebView(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("docs/report.docx")
	r.has("项目周报", true)
	r.has("桌面端原生 Word 预览示例内容。", true)
	r.has("无法预览此文件。", false)
	r.element("用本机默认程序打开")
}

func TestOpenForTheIDEPanel(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.tt.Frame()
	leave := r.ps.ShowIDE(trizanoWs, r.ide.Scope)
	defer leave()
	r.f.OpenFor(r.ide, "/Users/me/.claude/CLAUDE.md", 0)
	r.settle()
	if r.files().Active != "/Users/me/.claude/CLAUDE.md" {
		t.Fatalf("files %+v", r.files())
	}
	r.f.OpenFor(r.ide, "/Users/me/trizano/src/main.go", 12)
	if f := r.files(); f.Active != "src/main.go" || f.Line != 12 {
		t.Fatalf("files %+v", f)
	}
}

func TestOpenInTerminal(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.click("src")
	// A folder opens its own, a file the folder it is in, the tree's top the workspace's.
	for _, c := range []struct{ row, dir string }{{"docs", "docs"}, {"src/main.go", "src"}, {"README.md", ""}} {
		r.rightClick(c.row)
		r.choose("打开方式", "在终端中打开")
		shown := r.ps.Terminal(trizanoWs)
		if shown == "" || r.ps.CurrentPane(scopeOf(s1)) != layout.Terminal || fixture.StartedIn(r.act, shown) != c.dir {
			t.Fatalf("%s: terminal %q started in %q, pane %q", c.row, shown, fixture.StartedIn(r.act, shown), r.ps.CurrentPane(scopeOf(s1)))
		}
		r.ps.Open(scopeOf(s1), layout.Files)
		r.settle()
	}
}

const tasksMd = "# Todo\n\n- [ ] milk\n- [x] eggs\n\n```\n- [ ] in code\n```\n"

func TestTaskBoxesOfThePreviewEditTheFile(t *testing.T) {
	r := newRig(t, 1400, 800)
	fixture.SetFile(r.act, "mac-mini", "workspaces/trizano", "TODO.md", tasksMd)
	r.open("TODO.md")
	r.has("milk", true)
	r.click("milk")
	r.click("eggs")
	want := "# Todo\n\n- [x] milk\n- [ ] eggs\n\n```\n- [ ] in code\n```\n"
	text, dirty := editor.For(r.m).DirtyText(trizanoWs, "TODO.md")
	if !dirty || text != want || r.onDisk("TODO.md") != tasksMd {
		t.Fatalf("buffer %q dirty %v, disk %q", text, dirty, r.onDisk("TODO.md"))
	}
	// The preview shows the edit, which a file a person typed in is as unsaved as.
	if f := r.files(); f.Active != "TODO.md" {
		t.Fatalf("files %+v", f)
	}
	r.click("milk")
	if text, _ := editor.For(r.m).DirtyText(trizanoWs, "TODO.md"); !strings.Contains(text, "- [ ] milk") {
		t.Fatalf("unchecking: %q", text)
	}
}

func TestTaskBoxesOfAFileUnderReviewAreNotControls(t *testing.T) {
	r := newRig(t, 1400, 800)
	// The agent changed the file: its baseline is what the file was.
	fixture.SetFile(r.act, "mac-mini", "workspaces/trizano", "README.md", tasksMd)
	sum := sha256.Sum256([]byte(tasksMd))
	_, err := r.act.Node("mac-mini").Review.SetReviewBase(context.Background(), &nodev1.SetReviewBaseRequest{
		Workspace: "workspaces/trizano", Path: "README.md", BaseText: "- [ ] old\n", ExpectedBaseSha256: hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	r.open("README.md")
	r.ps.SetMarkdownMode(trizanoWs, "README.md", layout.MarkdownRender)
	r.settle()
	r.has("milk", true)
	r.click("milk")
	if _, dirty := editor.For(r.m).DirtyText(trizanoWs, "README.md"); dirty || r.onDisk("README.md") != tasksMd {
		t.Fatal("a box under review wrote into the file")
	}
}

func TestMarkdownPreviewWidth(t *testing.T) {
	r := newRig(t, 1600, 800)
	t.Cleanup(func() { r.set.IDEMarkdownWidth.Set(r.set.IDEMarkdownWidth.Default()) })
	long := strings.TrimSpace(strings.Repeat("width ", 400))
	fixture.SetFile(r.act, "mac-mini", "workspaces/trizano", "WIDE.md", long+"\n")
	r.open("WIDE.md")
	// The text fills its box, which is the setting's width less the padding.
	for _, c := range []struct {
		name  string
		width int
		min   float32
		max   float32
	}{{"moderate", 720, 600, 720}, {"custom", 1000, 900, 1000}, {"full", 0, 1100, 1600}} {
		r.set.IDEMarkdownWidth.Set(c.width)
		r.settle()
		box, ok := r.tt.Find(long)
		if !ok || box.W < c.min || box.W > c.max {
			t.Errorf("%s: text %v wide, want %v to %v", c.name, box.W, c.min, c.max)
		}
	}
}

func TestHostingLinksInTheTreeMenu(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	if err := r.tt.RightClick("README.md"); err != nil {
		t.Fatal(err)
	}
	r.choose("复制路径", "复制 GitHub 链接")
	if got := r.tt.Clipboard(); got != "https://github.com/acme/trizano/blob/feat/native/README.md" {
		t.Fatalf("copied %q", got)
	}
	// A folder has no page of its own here.
	r.rightClick("docs")
	r.choose("打开方式")
	r.has("在 GitHub 中打开", false)
}

func TestNoHostingLinksWithoutAPlatform(t *testing.T) {
	for _, mode := range []fixture.Hosting{fixture.HostingUnknown, fixture.HostingNone, fixture.HostingOldNode} {
		r := newRig(t, 1400, 800)
		fixture.SetGitHosting(r.act, mode)
		r.open()
		r.rightClick("README.md")
		r.choose("打开方式")
		r.has("在 GitHub 中打开", false)
		r.choose("复制路径")
		r.has("复制 GitHub 链接", false)
	}
}

func TestXlsxPreview(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("assets/budget.xlsx")
	deadline := time.Now().Add(10 * time.Second)
	for !r.tt.HasText("研发预算") && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		r.tt.Frame()
	}
	r.has("研发预算", true)
	r.element("表格预览")
}

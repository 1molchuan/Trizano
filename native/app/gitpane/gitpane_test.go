package gitpane

// The Git pane, the dock and the chip, as a user sees them, over the
// fixture's repository of Mac mini's trizano:
//
//  1. The changes list the work tree's files under their headers (path,
//     change, lines), with the totals, the branch and its upstream over them
//     (TestChangesListTheWorkTree).
//  2. The scope's select shows only the staged files, and the workspace
//     keeps the choice (TestScopeChoosesWhatIsCompared).
//  3. A file's "暂存此文件" stages it and "取消暂存此文件" takes it back;
//     "全部暂存" and "全部取消" do all of them (TestStageAndUnstage).
//  4. "放弃此文件改动" asks first, with the untracked file's words, and
//     discards it once confirmed (TestDiscardAsksFirst).
//  5. A message and Ctrl/⌘+Enter commit what is staged, emptying the field
//     and saying "已创建提交"; with nothing staged, "提交" stages all
//     first; "推送 ↑N" pushes, then reads "推送" (TestCommitAndPush).
//  6. A header's fold folds its file; the menu's "全部折叠" and "全部展开"
//     fold and unfold all, as the diffCollapsed setting does
//     (TestFolding).
//  7. The file tree shows in a wide pane, in sections of the staged and the
//     unstaged files with the note of a file in both; its button hides and
//     shows it, and the filter narrows it (TestFileTree).
//  8. A file of the tree brings its diff to the top, and the tree checks
//     the file at the top (TestTreeJumpsAndMarks).
//  9. A binary file says it shows no diff, and a deleted one has no way to
//     open it (TestBinaryAndDeletedFiles).
// 10. A file's path opens it in the files pane at its first change
//     (TestPathOpensTheFile).
// 11. The menu's "并排" shows the sides side by side in a wide pane, and
//     "统一" one over the other; "忽略空白" takes the hunks' writes away;
//     the editor setting names the editor (TestSettingsRestyle).
// 12. "+ 暂存此块" stages a hunk (TestStageHunk).
// 13. A line's gutter button opens the note of the line, whose Enter hands
//     it to the annotations and Escape drops (TestNoteOnALine).
// 14. Worktrees lists each work tree with its badges and sessions, the main
//     one not removable; "查看变更" shows a linked one's changes, and
//     "回到本会话的 worktree" comes back (TestWorktrees).
// 15. Removing a work tree with changes fails until forced, the dialog
//     staying; forced, it goes from the list (TestRemoveWorktree).
// 16. The graph shows the commits with their lanes and refs; a click shows
//     a commit's changes (TestGraphOpensACommit).
// 17. Scrolling the graph to its end loads the next page
//     (TestGraphLoadsMore).
// 18. The dock's review bar counts the files awaiting review and lists
//     them; "全部拒绝" asks first, "全部接受" settles them, and the pill of
//     the session's changes shows then (TestDockReview).
// 19. The review bar's "查看" opens the first file awaiting review in the
//     files pane (TestDockOpensReview).
// 20. Without files awaiting review the pill counts the session's changed
//     files; a press opens the Git pane, and resting on it lists them, each
//     shown where it last changed (TestDockSessionChanges).
// 22. A maximized pane viewing another work tree shows the way back to the
//     session's own (TestBackWhileMaximized).
// 23. A refresh finding the status as it was makes nothing anew
//     (TestRefreshMakesNothing).
// 24. Outside a repository the changes show what awaits review and the
//     graph says so (TestOutsideARepository).
// 25. A change of the status redraws the files' headers in place: a file
//     staged keeps its row (TestStatusChangeKeepsRows).
// 26. A jump to a line of a file's diff makes the line flash for a second
//     (TestJumpToALineFlashesIt).

import (
	"os"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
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
	dir, err := os.MkdirTemp("", "gitpane-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const (
	trizanoWs = "mac-mini/workspaces/trizano"
	notesWs   = "mac-mini/workspaces/notes"
)

var (
	s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}
	s3 = state.SessionKey{Node: "mac-mini", Session: "s3"}
)

func scopeOf(k state.SessionKey) string { return k.Node + "/sessions/" + k.Session }

// rig is a session's page of the stage over the sample data, with the Git
// pane, the dock over its composer and the chip in its header.
type rig struct {
	t     *testing.T
	tt    *ui.Tester
	m     *state.App
	act   state.Actions
	n     *nav.Nav
	ps    *layout.Panes
	set   *settings.Settings
	notes []annotations.Annotation
}

func newRig(t *testing.T, w, h float32) *rig {
	r := &rig{t: t}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey, treeWidthKey} {
			st.Local.Remove(k)
		}
		r.set = settings.Use()
		r.set.DiffLayout.Set(settings.DiffUnified)
		r.set.DiffCollapsed.Set(false)
		r.set.DiffWordDiff.Set(true)
		r.set.DiffIgnoreWhitespace.Set(false)
		r.set.Editor.Set(settings.EditorVSCode)
		r.m, r.n, r.ps = state.New(), nav.Use(), panes.Use()
		r.act = fixture.NewInstant(r.m)
		Register(Hooks{
			Annotate: func(_ panes.Props, id, snippet, note string, loc *annotations.Location) {
				r.notes = append(r.notes, annotations.Annotation{ItemID: id, Quote: snippet, Note: note, Location: loc})
			},
			OpenIn: func(node, path string, line int) {},
		})
		stage.Keep(r.m, r.act)
		r.n.View(func() {
			stage.View(r.m, r.act, stage.Hooks{
				Hooks: panes.Hooks{
					Sidebar: panes.Sidebar{Away: func() bool { return false }, Open: func() bool { return true }, Fold: func(bool) {}, Drawer: func(bool) {}, Trigger: func() {}},
					Pill:    func(*state.Session) {}, OpenURL: func(panes.Props, string) {},
				},
				Header: func(key state.SessionKey, _ *stage.Pane, trailing func()) {
					ui.Row().Style(s.Height(theme.TopBar)).Children(func() {
						trailing()
					})
				},
				Timeline: func(key state.SessionKey) {
					ui.OnCleanup(r.act.Watch(key))
					ui.Box().Style(s.Grow(1))
				},
				Composer: func(key state.SessionKey) {
					shown, view := Dock(r.m, r.act, ui.Untrack(func() *state.Session { return r.m.Session(key) }))
					ui.Row().Style(s.Wrap(true), s.Gap(6), s.Margin(0, 0, 6, 0)).Hidden(func() bool { return !shown() }).Children(view)
				},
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

// open shows a session with its Git pane, maximized when asked.
func (r *rig) open(key state.SessionKey, maximized bool) {
	r.n.Go(nav.SessionOf(key))
	r.tt.Frame()
	r.ps.Open(scopeOf(key), layout.Diff)
	if maximized {
		r.ps.ToggleMaximized(scopeOf(key))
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

// in is the element named name inside the row of the element named row
// (as a file's button in its header), the first when where is nil, else
// the first whose box where likes.
func (r *rig) in(row, name string) ui.AccessInfo {
	r.t.Helper()
	b := r.element(row, nil).Bounds
	return r.element(name, func(x ui.Rect) bool { return x.Y+x.H/2 > b.Y && x.Y+x.H/2 < b.Y+b.H })
}

func (r *rig) element(name string, where func(ui.Rect) bool) ui.AccessInfo {
	r.t.Helper()
	for _, a := range r.tt.AccessAll() {
		if a.Name == name && a.Bounds.W > 0 && (where == nil || where(a.Bounds)) {
			return a
		}
	}
	r.t.Fatalf("no %q; texts %q", name, r.tt.Texts())
	return ui.AccessInfo{}
}

func (r *rig) clickAt(a ui.AccessInfo) {
	r.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W/2, Y: a.Bounds.Y + a.Bounds.H/2})
	r.settle()
}

// status is the status the fixture's work tree last answered.
func (r *rig) status(worktree string) *nodev1.GitStatus {
	return git.For(r.m, r.act).Cached(git.Key{Node: "mac-mini", Workspace: "workspaces/trizano", Worktree: worktree}).Status.Peek()
}

func (r *rig) file(path string) *nodev1.GitFile {
	for _, f := range r.status("").GetFiles() {
		if f.GetPath() == path {
			return f
		}
	}
	return nil
}

func TestChangesListTheWorkTree(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	for _, path := range []string{"native/app/gitpane/pane.go", "native/app/app.go", "native/state/state.go", "docs/old.md", "assets/logo.png", "notes.txt"} {
		r.element(path, nil)
	}
	for _, text := range []string{"未提交的全部改动", "+13", "−5", "feat/native", "↑2 ↓0", "全部暂存", "全部取消", "推送 ↑2", "@@ -12,3 +12,4 @@ import ("} {
		r.has(text, true)
	}
	if a := r.element("提交信息", nil); a.Placeholder != "提交已暂存的 2 个文件（⌘/Ctrl+Enter）…" {
		t.Fatalf("placeholder %q", a.Placeholder)
	}
}

func TestScopeChoosesWhatIsCompared(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("差异范围")
	r.has("最近的提交", true)
	r.click("已暂存")
	if got := r.ps.DiffScope(trizanoWs); got != "staged" {
		t.Fatalf("scope %q", got)
	}
	r.has("已暂存 (2)", true)
	if r.tt.HasText("notes.txt") || !r.tt.HasText("pane.go") {
		t.Fatalf("staged scope shows %q", r.tt.Texts())
	}
}

func TestStageAndUnstage(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.clickAt(r.in("native/app/app.go", "暂存此文件"))
	if r.file("native/app/app.go").GetStaged() == 0 {
		t.Fatalf("app.go not staged: %v", r.file("native/app/app.go"))
	}
	r.clickAt(r.in("native/app/app.go", "取消暂存此文件"))
	if f := r.file("native/app/app.go"); f.GetStaged() != 0 || f.GetUnstaged() == 0 {
		t.Fatalf("app.go still staged: %v", f)
	}
	r.click("全部暂存")
	r.has("全部暂存", false)
	for _, f := range r.status("").GetFiles() {
		if f.GetUnstaged() != 0 {
			t.Fatalf("%s left unstaged", f.GetPath())
		}
	}
	r.click("全部取消")
	r.has("全部取消", false)
	r.has("全部暂存", true)
}

func TestDiscardAsksFirst(t *testing.T) {
	r := newRig(t, 1600, 2400)
	r.open(s1, true)
	r.clickAt(r.in("notes.txt", "放弃此文件改动"))
	r.has("放弃「notes.txt」的未暂存改动？", true)
	r.has("该未跟踪文件将被删除，会先备份，7 天内可在“恢复已丢弃的文件”里找回。", true)
	r.click("取消")
	if r.file("notes.txt") == nil {
		t.Fatal("cancelled, yet discarded")
	}
	r.clickAt(r.in("notes.txt", "放弃此文件改动"))
	r.click("放弃改动")
	if r.file("notes.txt") != nil {
		t.Fatal("notes.txt not discarded")
	}
	r.has("notes.txt", false)
}

func TestCommitAndPush(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.tt.Focus("提交信息")
	r.tt.Type("feat: the pane")
	r.tt.Key(ui.Ctrl, ui.KeyEnter)
	r.settle()
	r.has("已创建提交", true)
	if r.file("native/app/gitpane/pane.go") != nil || r.file("native/state/state.go").GetStaged() != 0 {
		t.Fatalf("staged files left: %v", r.status("").GetFiles())
	}
	if a := r.element("提交信息", nil); a.Value != "" || a.Placeholder != "输入提交信息（将自动暂存 5 个改动）…" {
		t.Fatalf("field %q, placeholder %q", a.Value, a.Placeholder)
	}
	r.tt.Focus("提交信息")
	r.tt.Type("chore: the rest")
	r.click("提交")
	r.has("没有未提交的改动", true)
	r.has("推送 ↑4", true)
	// The toasts, over the toolbar's end, go once the pointer leaves them.
	r.tt.MoveTo(ui.Point{X: 10, Y: 600})
	r.tt.Advance(3 * time.Second)
	r.click("推送 ↑4")
	r.has("推送成功", true)
	r.has("推送", true)
	if r.status("").GetAhead() != 0 {
		t.Fatalf("ahead %d after the push", r.status("").GetAhead())
	}
}

func TestFolding(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	hunk := "@@ -12,3 +12,4 @@ import ("
	r.has(hunk, true)
	r.clickAt(r.element("折叠 native/app/app.go", nil))
	r.has(hunk, false)
	r.element("展开 native/app/app.go", nil)
	r.click("更多差异选项")
	r.click("全部展开")
	r.has(hunk, true)
	r.click("更多差异选项")
	r.click("全部折叠")
	r.has("@@", false)
	r.set.DiffCollapsed.Set(false)
	r.set.DiffCollapsed.Set(true)
	r.settle()
	r.has("@@", false)
	r.set.DiffCollapsed.Set(false)
	r.settle()
	r.has(hunk, true)
}

func TestFileTree(t *testing.T) {
	r := newRig(t, 1200, 900)
	r.open(s1, false)
	r.has("已暂存 (2)", false)
	r.ps.ToggleMaximized(scopeOf(s1))
	r.settle()
	r.has("已暂存 (2)", true)
	r.has("未暂存 (5)", true)
	r.has("同时有已暂存和未暂存改动的文件，切到“未暂存”或“已暂存”可逐块暂存或取消暂存", true)
	r.click("隐藏文件列表")
	r.has("已暂存 (2)", false)
	r.click("显示文件列表")
	r.has("已暂存 (2)", true)
	r.tt.Focus("筛选变更文件")
	r.tt.Type("old")
	r.settle()
	if _, ok := r.tt.AccessByRole(ui.RoleTreeItem, "docs/old.md"); !ok {
		t.Fatal("old.md filtered out")
	}
	if _, ok := r.tt.AccessByRole(ui.RoleTreeItem, "assets/logo.png"); ok {
		t.Fatal("logo.png left by the filter")
	}
}

func TestTreeJumpsAndMarks(t *testing.T) {
	r := newRig(t, 1600, 600)
	r.open(s1, true)
	path := "native/state/state.go"
	tree := r.element("变更文件", nil).Bounds
	r.clickAt(r.element(path, func(b ui.Rect) bool { return b.X >= tree.X }))
	head := r.element(path, func(b ui.Rect) bool { return b.X < tree.X })
	list := r.element("差异", nil).Bounds
	if head.Bounds.Y > list.Y+headHeight {
		t.Fatalf("%s's header at %v, the list at %v", path, head.Bounds, list)
	}
	for _, a := range r.tt.AccessAll() {
		// A tree's item checked reads as selected.
		if a.Role == ui.RoleTreeItem && a.Name != "" && a.Selected != (a.Name == path) {
			t.Fatalf("the tree marks %q: %v", a.Name, a.Selected)
		}
	}
}

func TestBinaryAndDeletedFiles(t *testing.T) {
	r := newRig(t, 1600, 2400)
	r.open(s1, true)
	r.has("二进制文件，无法显示差异", true)
	b := r.element("docs/old.md", nil).Bounds
	for _, a := range r.tt.AccessAll() {
		if (a.Name == "在文件窗格中打开" || a.Name == "在 VS Code 中打开") && a.Bounds.Y > b.Y-8 && a.Bounds.Y < b.Y+b.H {
			t.Fatalf("a deleted file opens: %q", a.Name)
		}
	}
}

func TestPathOpensTheFile(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, false)
	r.clickAt(r.element("native/app/app.go", nil))
	if f := r.ps.Files(trizanoWs); f.Active != "native/app/app.go" || f.Line != 13 {
		t.Fatalf("files %+v", f)
	}
	if got := r.ps.CurrentPane(scopeOf(s1)); got != layout.Files {
		t.Fatalf("pane %q", got)
	}
}

func TestSettingsRestyle(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	sides := func() int {
		n := 0
		for _, a := range r.tt.AccessAll() {
			if a.Name == "旧文本" && a.Bounds.W > 0 {
				n++
			}
		}
		return n
	}
	unified := sides()
	r.click("更多差异选项")
	r.click("并排")
	if r.set.DiffLayout.Peek() != settings.DiffSplit || sides() <= unified {
		t.Fatalf("layout %q, old sides %d then %d", r.set.DiffLayout.Peek(), unified, sides())
	}
	r.click("更多差异选项")
	r.click("统一")
	if sides() != unified {
		t.Fatalf("old sides %d unified again, %d at first", sides(), unified)
	}
	r.has("+ 暂存此块", true)
	r.click("更多差异选项")
	r.click("忽略空白")
	r.has("+ 暂存此块", false)
	before := r.tt.Stats().Made
	r.set.DiffWordDiff.Set(false)
	r.settle()
	if r.tt.Stats().Made == before {
		t.Fatal("the word diff's setting remade no viewer")
	}
	r.element("在 VS Code 中打开", nil)
	r.set.Editor.Set(settings.EditorZed)
	r.settle()
	r.element("在 Zed 中打开", nil)
}

func TestStageHunk(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("+ 暂存此块")
	if r.file("native/app/app.go").GetStaged() == 0 {
		t.Fatalf("hunk not staged: %v", r.file("native/app/app.go"))
	}
}

func TestNoteOnALine(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	line := r.element(`	"github.com/1molchuan/trizano/native/app/gitpane"`, nil).Bounds
	r.tt.MoveTo(ui.Point{X: line.X - 30, Y: line.Y + line.H/2})
	r.settle()
	r.clickAt(r.element("第 2 行", func(b ui.Rect) bool { return b.Y > line.Y-4 && b.Y < line.Y+line.H }))
	r.tt.Focus("审阅意见")
	r.tt.Type("为什么加这个导入")
	r.tt.Key(0, ui.KeyEnter)
	r.settle()
	want := annotations.Location{Node: "mac-mini", Workspace: "workspaces/trizano", Root: "/Users/me/trizano", Path: "native/app/app.go", Side: "new", StartLine: 13, EndLine: 13}
	if len(r.notes) != 1 || r.notes[0].ItemID != git.DiffAnnotationID(want.Path, 13) || *r.notes[0].Location != want ||
		r.notes[0].Quote != `	"github.com/1molchuan/trizano/native/app/gitpane"` || r.notes[0].Note != "为什么加这个导入" {
		t.Fatalf("notes %+v", r.notes)
	}
	if _, ok := r.tt.Find("审阅意见"); ok {
		t.Fatal("the note stays open")
	}
	r.tt.MoveTo(ui.Point{X: line.X - 30, Y: line.Y + line.H/2})
	r.settle()
	r.clickAt(r.element("第 2 行", func(b ui.Rect) bool { return b.Y > line.Y-4 && b.Y < line.Y+line.H }))
	r.tt.Focus("审阅意见")
	r.tt.Key(0, ui.KeyEscape)
	r.settle()
	if _, ok := r.tt.Find("审阅意见"); ok {
		t.Fatal("Escape left the note")
	}
}

func TestWorktrees(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("Worktrees")
	for _, text := range []string{"共 2 个 Worktree", "主工作区", "当前查看", "linked", "6 个未提交文件", "/Users/me/trizano-review", "原生界面原型", "修复时间线滚动"} {
		r.has(text, true)
	}
	main := r.in("feat/native", "移除")
	if !main.Disabled || main.Description != "主工作区不能移除" {
		t.Fatalf("main's remove %+v", main)
	}
	if a := r.element("回到本会话的 worktree", nil); !a.Disabled {
		t.Fatal("the own work tree can be gone back to")
	}
	r.clickAt(r.in("feat/review", "查看变更"))
	if v := r.ps.GitView(scopeOf(s1)); v.Tab != layout.GitChanges || *v.Worktree != "/Users/me/trizano-review" {
		t.Fatalf("view %+v", v)
	}
	r.element("notes.txt", nil)
	r.has("pane.go", false)
	r.click("Worktrees")
	r.click("回到本会话的 worktree")
	if v := r.ps.GitView(scopeOf(s1)); v.Tab != layout.GitChanges || *v.Worktree != "" {
		t.Fatalf("view %+v", v)
	}
}

func TestRemoveWorktree(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("Worktrees")
	r.clickAt(r.in("feat/review", "移除"))
	r.has("移除 Worktree？", true)
	r.has("当前有 1 个未提交文件，勾选后将丢弃并删除目录", true)
	r.click("移除")
	if err := r.m.Failure.Peek(); err == nil || !strings.Contains(err.Error(), "移除 worktree 时出错") {
		t.Fatalf("failure %v", err)
	}
	r.has("移除 Worktree？", true)
	r.click("强制删除未提交的改动")
	r.click("移除")
	r.has("移除 Worktree？", false)
	r.has("共 1 个 Worktree", true)
	r.has("feat/review", false)
}

func TestGraphOpensACommit(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("提交图")
	for _, text := range []string{"HEAD → feat/native", "origin/feat/native", "v0.13.0", "Merge branch 'feat/review' into feat/native"} {
		r.has(text, true)
	}
	r.click("docs: the native plan")
	v := r.ps.GitView(scopeOf(s1))
	scope := string(r.ps.DiffScope(trizanoWs))
	if v.Tab != layout.GitChanges || !strings.HasPrefix(scope, "commit:") {
		t.Fatalf("view %+v, scope %q", v, scope)
	}
	r.has(scope[7:14]+" docs: the native plan", true)
	r.element("native/app/gitpane/pane.go", nil)
}

func TestGraphLoadsMore(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("提交图")
	list := r.element("提交图", func(b ui.Rect) bool { return b.H > 100 }).Bounds
	at := ui.Point{X: list.X + list.W/2, Y: list.Y + list.H/2}
	for range 20 {
		r.tt.Scroll(at, 0, 2000)
		r.settle()
	}
	r.has("chore: older change 1", true)
	r.has("加载更多", false)
}

func TestDockReview(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, false)
	r.has("2 个文件待审阅", true)
	r.has("+15", true)
	r.click("2 个文件待审阅")
	r.element("src/feature.go", func(b ui.Rect) bool { return b.X < 880 })
	r.click("全部拒绝")
	r.has("拒绝全部 2 个文件的待审阅改动？", true)
	r.click("取消")
	r.has("2 个文件待审阅", true)
	r.click("全部接受")
	r.has("待审阅", false)
	r.has("2 个文件变更", true)
}

func TestDockOpensReview(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.n.Go(nav.SessionOf(s1))
	r.settle()
	r.click("查看")
	// The first file awaiting review opens in the files pane, whose editor reviews it.
	if f := r.ps.Files(trizanoWs); f.Active != "src/feature.go" || r.ps.CurrentPane(scopeOf(s1)) != layout.Files {
		t.Fatalf("files %+v, pane %q", f, r.ps.CurrentPane(scopeOf(s1)))
	}
}

func TestDockSessionChanges(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.n.Go(nav.SessionOf(s3))
	r.settle()
	r.has("2 个文件变更", true)
	r.has("+1202", true)
	r.click("在Git 窗格查看全部 2 个文件的改动")
	if r.ps.DiffScope(notesWs) != "all" || r.ps.CurrentPane(scopeOf(s3)) != layout.Diff {
		t.Fatalf("scope %q, pane %q", r.ps.DiffScope(notesWs), r.ps.CurrentPane(scopeOf(s3)))
	}
	r.tt.Hover("在Git 窗格查看全部 2 个文件的改动")
	r.settle()
	r.has("点击文件查看它的差异", true)
	r.click("native/fixture/fixture.go")
	if j, ok := r.ps.TimelineJump(scopeOf(s3)); !ok || j.ItemID == "" {
		t.Fatalf("jump %+v", j)
	}
}

func TestBackWhileMaximized(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.has("正在查看其他 worktree", false)
	review := "/Users/me/trizano-review"
	r.ps.ShowGit(scopeOf(s1), layout.GitChanges, &review)
	r.settle()
	r.has("正在查看其他 worktree", true)
	r.click("回到本会话的 worktree")
	r.has("正在查看其他 worktree", false)
	if v := r.ps.GitView(scopeOf(s1)); *v.Worktree != "" {
		t.Fatalf("view %+v", v)
	}
}

func TestRefreshMakesNothing(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	before := r.tt.Stats()
	r.click("刷新")
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Fatalf("a refresh made %d nodes", made)
	}
}

func TestOutsideARepository(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s3, true)
	r.has("待审阅", true)
	r.has("不在 git 仓库", true)
	r.has("没有待审阅的改动", true)
	r.click("提交图")
	r.has("当前目录不在 Git 仓库中", true)
}

func TestStatusChangeKeepsRows(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.clickAt(r.in("docs/old.md", "暂存此文件"))
	head := r.element("docs/old.md", nil)
	before := r.tt.Stats()
	r.clickAt(r.in("docs/old.md", "取消暂存此文件"))
	if got := r.element("docs/old.md", nil).Bounds; got != head.Bounds {
		t.Fatalf("the header moved from %v to %v", head.Bounds, got)
	}
	// Its header's buttons and the tree's rows that moved, some 27 nodes;
	// a file's diff made again would make hundreds.
	if made := r.tt.Stats().Made - before.Made; made > 40 {
		t.Fatalf("unstaging a file made %d nodes", made)
	}
}

func TestJumpToALineFlashesIt(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.has("跳转到的行", false)
	r.ps.ShowDiffLine(scopeOf(s1), layout.WsKey("mac-mini", "workspaces/trizano"), "native/app/app.go", 13)
	r.settle()
	flash := r.element("跳转到的行", nil).Bounds
	line := r.element(`	"github.com/1molchuan/trizano/native/app/gitpane"`, nil).Bounds
	if flash.Y > line.Y+line.H || flash.Y+flash.H < line.Y {
		t.Errorf("the flash at %v is not over the line at %v", flash, line)
	}
	r.tt.Advance(2 * time.Second)
	r.has("跳转到的行", false)
}

func TestGraphCommitMenuOpensItsPageOnThePlatform(t *testing.T) {
	r := newRig(t, 1600, 900)
	r.open(s1, true)
	r.click("提交图")
	if err := r.tt.RightClick("docs: the native plan"); err != nil {
		t.Fatal(err)
	}
	r.click("在 GitHub 中打开提交")
	urls := r.tt.OpenedURLs()
	if len(urls) != 1 || !strings.HasPrefix(urls[0], "https://github.com/acme/trizano/commit/") || len(urls[0]) != len("https://github.com/acme/trizano/commit/")+40 {
		t.Fatalf("opened %q", urls)
	}
	// Choosing is not clicking: the commit's changes did not open.
	if scope := string(r.ps.DiffScope(trizanoWs)); strings.HasPrefix(scope, "commit:") {
		t.Fatalf("scope %q", scope)
	}
}

func TestGraphCommitMenuIsAbsentWithoutAPlatform(t *testing.T) {
	for _, mode := range []fixture.Hosting{fixture.HostingUnknown, fixture.HostingNone, fixture.HostingOldNode} {
		r := newRig(t, 1600, 900)
		fixture.SetGitHosting(r.act, mode)
		r.open(s1, true)
		r.click("提交图")
		if err := r.tt.RightClick("docs: the native plan"); err != nil {
			t.Fatal(err)
		}
		r.settle()
		r.has("在 GitHub 中打开提交", false)
	}
}

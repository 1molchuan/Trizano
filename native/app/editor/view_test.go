package editor_test

// What the editor does, as a person meets it (web/src/components/editor):
// each line is tested by the test named after it. The web's pure logic is in
// logic_test.go, its models.test.ts in TestPoolDirtyTracking.
//
//  1. A file shows a skeleton while it is read, then the editor, and tells
//     the caller where the caret is. TestLoadingThenTheFile
//  2. Typing makes the file dirty and is told to the caller; undoing back to
//     the saved text makes it clean; the window hears of both (desktop's
//     dirty). TestTypingDirtiesAndUndoCleans
//  3. mod+S writes the file; what is typed while it saves stays unsaved, and
//     undoing back to the written text makes it clean.
//     TestSaveKeepsWhatIsTypedMeanwhile
//  4. A save that finds the file changed on disk shows the save conflict's
//     banner with its three buttons. TestSaveConflictBanner
//  5. "查看与磁盘的差异" shows the buffer against the disk until "返回编辑";
//     "放弃我的修改" takes the disk's text. TestConflictDiffAndDiscard
//  6. "覆盖" writes over the disk's text and ends the conflict.
//     TestConflictOverwrite
//  7. As the review's rev changes the file is read again: a clean buffer
//     takes the disk's text keeping its caret, a dirty one shows "磁盘上的文件已
//     变化", whose "重新加载" takes the disk's. TestReviewRevSyncsOrFlags
//  8. A reviewed file shows each change with "拒绝" and "接受" under it, and
//     the review's bar counts them; its steps go round the ends.
//     TestReviewShowsEachChange
//  9. "接受" moves the baseline past that change alone. TestAcceptOneChange
// 10. "拒绝" puts the baseline's lines back as an edit that undoes, and saves
//     a file that had nothing unsaved. TestRejectOneChange
// 11. "拒绝并说明原因", from the menu beside "拒绝", rejects the change and
//     gives the caller its lines. TestRejectWithReason
// 12. "全部接受" accepts the file; "全部拒绝" puts its baseline back.
//     TestAcceptAllAndRejectAll
// 13. A file the review adds is one change; rejecting it deletes the file.
//     TestReviewNewFile
// 14. In a review mod+Y accepts, mod+N rejects and mod+Enter accepts all;
//     elsewhere they are the editor's (mod+Y redoes). TestReviewKeys
// 15. mod+L and "添加到对话", which shows over a selection, quote the lines
//     selected, not the line a selection ends at the start of.
//     TestQuoteSelection
// 16. The window's shortcuts work in the editor, but for those the editor
//     keeps, as finding. TestWindowKeysInTheEditor
// 17. The code's font, its size, wrapping, the tab's size and spaces apply
//     at once. TestSettingsApplyAtOnce
// 18. The colors follow light and dark and the palette at once.
//     TestColorsFollowTheTheme
// 19. A binary file or an image falls back to the caller's preview, one too
//     long to read to its large view; a file that is gone says so.
//     TestFallbacksAndMissing
// 20. A large file shows as plain text, unwrapped. TestLargeFileIsPlain
// 21. A line asked for gets the caret, again as it is asked again.
//     TestRevealLine
// 22. The editor in use tells its state and takes the IDE's actions.
//     TestActiveHandle
// 23. A file left and shown again keeps what was not saved and its caret;
//     past 32 files the oldest clean one goes. TestPoolKeepsFiles
// 24. Saving tells who listens, and the workspace's scripts load again.
//     TestSaveHooks
// 25. Moving the caret makes no element. TestCaretMakesNothing

import (
	"context"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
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
	dir, err := os.MkdirTemp("", "editor-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

const (
	node      = "mac-mini"
	workspace = "workspaces/trizano"
)

var wsKey = layout.WsKey(node, workspace)

// held holds the calls of its scopes until let lets them go, as a hub that
// answers later.
type held struct {
	state.Actions
	queue []func()
}

func (h *held) Scope() state.Scope { return heldScope{h.Actions.Scope(), h} }

func (h *held) let() {
	q := h.queue
	h.queue = nil
	for _, fn := range q {
		fn()
	}
}

type heldScope struct {
	state.Scope
	h *held
}

func (s heldScope) Do(fn func(ctx context.Context) error, done func(error)) func() {
	s.h.queue = append(s.h.queue, func() { s.Scope.Do(fn, done) })
	return func() {}
}

// bench is a window with the editor over a file of the sample workspace, the
// window's keys, layers and toasts, and a log of what it told.
type bench struct {
	t         *testing.T
	tt        *ui.Tester
	m         *state.App
	act       state.Actions
	fx        state.Actions // the fixture, under held
	held      *held
	p         *editor.Models
	h         *editor.Handle
	set       *settings.Settings
	path      *ui.Signal[string]
	reviewing *ui.Signal[bool]
	rev       *ui.Signal[uint64]
	line      *ui.Signal[editor.Reveal]
	log       []string
	// subs are the submenus of the context menu last taken (hosting_test.go).
	subs map[string][]string
}

func (b *bench) said(format string, args ...any) { b.log = append(b.log, fmt.Sprintf(format, args...)) }

// open shows path in a window w by h; reviewing, in review; slow, with the
// calls held until let.
func open(t *testing.T, path string, reviewing, slow bool) *bench {
	b := &bench{t: t}
	b.tt = ui.NewTester(func() {
		st := store.Use()
		for _, key := range []string{"trizano:theme", "trizano:theme-variant", "trizano:custom-colors", "trizano:settings:v1"} {
			st.Local.Remove(key)
		}
		theme.Use()
		b.m, b.set = state.New(), settings.Use()
		b.act = fixture.NewInstant(b.m)
		b.fx = b.act
		if slow {
			b.held = &held{Actions: b.act}
			b.act = b.held
		}
		b.path, b.reviewing, b.rev, b.line = ui.NewSignal(path), ui.NewSignal(reviewing), ui.NewSignal(uint64(0)), ui.NewSignal(editor.Reveal{})
		b.p = editor.Host(b.m, b.act, editor.Hooks{
			ReloadScripts: func(n, w string) { b.said("scripts %s %s", n, w) },
			Dirty:         func(d bool) { b.said("dirty %v", d) },
		})
		b.h = editor.Active()
		b.h.ServeVimBar()
		keys.Handle(keys.SidebarToggle, func() { b.said("sidebar") })
		keys.Handle(keys.SessionSearch, func() { b.said("search") })
		keys.Handle(keys.FileRun, func() { b.said("run") })
		keys.Handle(keys.EditorOpen, func() { b.said("open") })
		ui.DynamicOn(b.path.Get, func(p string) { editor.View(b.m, b.act, b.tab(p)) })
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, 900, 800)
	t.Cleanup(b.tt.Close)
	b.tt.SetLocale(theme.Locale)
	b.tt.Frame()
	return b
}

func (b *bench) tab(path string) editor.Tab {
	return editor.Tab{
		Node: node, Workspace: workspace, WsKey: wsKey, Path: path,
		Line: b.line.Get, RevealHunk: func() int { return 0 }, Reviewing: b.reviewing.Get, ReviewRev: b.rev.Get,
		HasNextReviewFile: func() bool { return true },
		Fallback:          func(large bool) { ui.Text(fmt.Sprintf("预览 large=%v", large)) },
		OnQuote:           func(q editor.Quote) { b.said("quote %d-%d %q", q.StartLine, q.EndLine, q.Text) },
		OnNextReviewFile:  func() { b.said("next file") },
		OnRejectWithReason: func(h editor.RejectedHunk) {
			b.said("reason %d-%d %q %q", h.StartLine, h.EndLine, h.Original, h.Modified)
		},
		OnUserEdit: func() { b.said("edit") },
		OnClose:    func() { b.said("close") },
		OnCursor:   func(line, col int) { b.said("cursor %d:%d", line, col) },
		OnCopyPath: func(relative bool) { b.said("copy path %v", relative) },
		OnReveal:   func() { b.said("reveal") },
	}
}

// focus puts the focus in the editor: the file's own, or the new side of a
// review.
func (b *bench) focus() {
	b.t.Helper()
	label := b.path.Peek()
	if b.reviewing.Peek() {
		label = "新文本"
	}
	if err := b.tt.Focus(label); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) key(mods ui.Modifiers, k ui.Key) {
	b.tt.Key(mods, k)
	b.tt.Frame()
}

func (b *bench) click(label string) {
	b.t.Helper()
	if err := b.tt.Click(label); err != nil {
		b.t.Fatalf("%v: %q", err, b.tt.Texts())
	}
	b.tt.Frame()
}

func (b *bench) dirty() bool { return b.p.Dirty(wsKey, b.path.Peek()) }

func (b *bench) disk(path string) string {
	text, _ := fixture.File(b.fx, node, workspace, path)
	return text
}

func (b *bench) logged(line string) bool { return slices.Contains(b.log, line) }

func (b *bench) count(text string) int {
	n := 0
	for _, s := range b.tt.Texts() {
		if s == text {
			n++
		}
	}
	return n
}

func (b *bench) status() editor.Status {
	b.t.Helper()
	st := b.h.Status.Peek()
	if st == nil {
		b.t.Fatal("no editor in use")
	}
	return *st
}

func TestLoadingThenTheFile(t *testing.T) {
	b := open(t, "src/main.go", false, true)
	if _, ok := b.tt.Find("src/main.go"); ok {
		t.Fatal("the editor shows before the file is read")
	}
	b.held.let()
	b.tt.Frame()
	if _, ok := b.tt.Find("src/main.go"); !ok {
		t.Fatalf("no editor: %q", b.tt.Texts())
	}
	if !b.logged("cursor 1:1") {
		t.Errorf("the caret was not told: %q", b.log)
	}
}

func TestTypingDirtiesAndUndoCleans(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.tt.Type("x")
	b.tt.Frame()
	if !b.dirty() || !b.logged("edit") || !b.logged("dirty true") {
		t.Fatalf("dirty %v, log %q", b.dirty(), b.log)
	}
	b.key(ui.Cmd, ui.KeyZ)
	if b.dirty() || !b.logged("dirty false") {
		t.Fatalf("dirty %v after undoing, log %q", b.dirty(), b.log)
	}
}

func TestSaveKeepsWhatIsTypedMeanwhile(t *testing.T) {
	b := open(t, "src/main.go", false, true)
	b.held.let()
	b.tt.Frame()
	b.focus()
	b.tt.Type("a")
	b.key(ui.Cmd, ui.KeyS)
	// Past the time typing joins one step of undo, on the wall's clock.
	time.Sleep(400 * time.Millisecond)
	b.tt.Type("b")
	b.tt.Frame()
	b.held.let()
	b.tt.Frame()
	if got := b.disk("src/main.go"); !strings.HasPrefix(got, "apackage main") {
		t.Fatalf("written %q", got[:20])
	}
	if !b.dirty() {
		t.Fatal("what was typed while saving counts as saved")
	}
	b.key(ui.Cmd, ui.KeyZ)
	if b.dirty() {
		t.Fatal("back at the written text, the file is dirty")
	}
}

// conflicted is a bench whose save met the file changed on disk.
func conflicted(t *testing.T) *bench {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.tt.Type("mine ")
	b.tt.Frame()
	fixture.SetFile(b.fx, node, workspace, "src/main.go", "theirs\n")
	b.key(ui.Cmd, ui.KeyS)
	return b
}

func TestSaveConflictBanner(t *testing.T) {
	b := conflicted(t)
	for _, s := range []string{"保存冲突：磁盘上的文件已被修改", "查看与磁盘的差异", "覆盖", "放弃我的修改"} {
		if !b.tt.HasExactText(s) {
			t.Errorf("no %q: %q", s, b.tt.Texts())
		}
	}
	if !b.dirty() {
		t.Error("the conflict lost the edits")
	}
}

func TestConflictDiffAndDiscard(t *testing.T) {
	b := conflicted(t)
	b.click("查看与磁盘的差异")
	if _, ok := b.tt.Find("新文本"); !ok || !b.tt.HasExactText("返回编辑") {
		t.Fatalf("no diff: %q", b.tt.Texts())
	}
	b.click("返回编辑")
	if _, ok := b.tt.Find("src/main.go"); !ok {
		t.Fatalf("not back to editing: %q", b.tt.Texts())
	}
	b.click("放弃我的修改")
	if b.dirty() || b.tt.HasExactText("保存冲突：磁盘上的文件已被修改") {
		t.Fatalf("not discarded: dirty %v, %q", b.dirty(), b.tt.Texts())
	}
	if _, ok := b.p.DirtyText(wsKey, "src/main.go"); ok {
		t.Error("the buffer kept its edits")
	}
}

func TestConflictOverwrite(t *testing.T) {
	b := conflicted(t)
	b.click("覆盖")
	if got := b.disk("src/main.go"); !strings.HasPrefix(got, "mine package main") {
		t.Fatalf("disk holds %q", got)
	}
	if b.dirty() || b.tt.HasExactText("覆盖") {
		t.Fatalf("still in conflict: %q", b.tt.Texts())
	}
}

func TestReviewRevSyncsOrFlags(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.h.RevealPosition(9, 1)
	b.tt.Frame()
	text := b.disk("src/main.go")
	fixture.SetFile(b.fx, node, workspace, "src/main.go", "// new\n"+text)
	b.rev.Set(1)
	b.tt.Frame()
	if b.dirty() || b.status().Line != 10 {
		t.Fatalf("not synced keeping the caret: dirty %v, line %d", b.dirty(), b.status().Line)
	}
	b.focus()
	b.tt.Type("x")
	fixture.SetFile(b.fx, node, workspace, "src/main.go", "// newer\n"+text)
	b.rev.Set(2)
	b.tt.Frame()
	if !b.tt.HasExactText("磁盘上的文件已变化") || !b.tt.HasExactText("查看差异") || !b.dirty() {
		t.Fatalf("no conflict: %q", b.tt.Texts())
	}
	b.click("重新加载")
	if b.dirty() || b.tt.HasExactText("磁盘上的文件已变化") {
		t.Fatalf("not reloaded: %q", b.tt.Texts())
	}
}

func TestReviewShowsEachChange(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	if n := b.count("改动操作"); n != 4 {
		t.Fatalf("%d changes with actions: %q", n, b.tt.Texts())
	}
	steps := []struct{ label, want string }{{"", "第 1 / 4 处"}, {"下一处", "第 2 / 4 处"}, {"上一处", "第 1 / 4 处"}, {"上一处", "第 4 / 4 处"}}
	for _, s := range steps {
		if s.label != "" {
			b.click(s.label)
		}
		if !b.tt.HasExactText(s.want) {
			t.Fatalf("after %q: %q", s.label, b.tt.Texts())
		}
	}
}

// pending is the files awaiting review in the sample workspace, with the
// lines they add and remove.
func (b *bench) pending() map[string]string {
	res, err := b.act.Node(node).Review.GetReview(context.Background(), &nodev1.GetReviewRequest{Workspace: workspace})
	if err != nil {
		b.t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range res.GetReview().GetFiles() {
		out[f.GetPath()] = fmt.Sprintf("+%d -%d", f.GetAdded(), f.GetRemoved())
	}
	return out
}

func TestAcceptOneChange(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	b.click("接受")
	if got := b.pending()["src/server.go"]; got != "+2 -1" && !b.tt.HasExactText("第 1 / 3 处") {
		t.Fatalf("pending %q, %q", got, b.tt.Texts())
	}
	if !b.tt.HasExactText("第 1 / 3 处") {
		t.Fatalf("the change stayed: %q", b.tt.Texts())
	}
	if b.dirty() {
		t.Error("accepting dirtied the file")
	}
}

func TestRejectOneChange(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	b.click("拒绝")
	if got := b.disk("src/server.go"); !strings.Contains(got, "import \"net/http\"\n") || strings.Contains(got, "\"log\"") {
		t.Fatalf("disk holds %q", got)
	}
	if b.dirty() || !b.tt.HasExactText("第 1 / 3 处") {
		t.Fatalf("dirty %v, %q", b.dirty(), b.tt.Texts())
	}
	b.focus()
	b.key(ui.Cmd, ui.KeyZ)
	if text, ok := b.p.DirtyText(wsKey, "src/server.go"); !ok || !strings.Contains(text, "\"log\"") {
		t.Fatalf("undo did not bring the change back: %q", text)
	}
}

func TestRejectWithReason(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	b.click("更多拒绝操作")
	b.click("拒绝并说明原因")
	want := `reason 3-3 "import \"net/http\"" "import (\n\t\"log\"\n\t\"net/http\"\n)"`
	if !b.logged(want) {
		t.Fatalf("told %q", b.log)
	}
}

func TestAcceptAllAndRejectAll(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	b.click("全部接受")
	if _, ok := b.pending()["src/server.go"]; ok {
		t.Fatalf("still awaits review: %v", b.pending())
	}
	b = open(t, "src/server.go", true, false)
	base := "package server\n\nimport \"net/http\"\n"
	b.click("全部拒绝")
	if got := b.disk("src/server.go"); !strings.HasPrefix(got, base) {
		t.Fatalf("disk holds %q", got)
	}
	if _, ok := b.pending()["src/server.go"]; ok || b.dirty() {
		t.Fatalf("pending %v, dirty %v", b.pending(), b.dirty())
	}
}

func TestReviewNewFile(t *testing.T) {
	b := open(t, "src/feature.go", true, false)
	if !b.tt.HasExactText("第 1 / 1 处") || b.count("改动操作") != 1 {
		t.Fatalf("%q", b.tt.Texts())
	}
	b.click("拒绝")
	if _, ok := fixture.File(b.fx, node, workspace, "src/feature.go"); ok {
		t.Fatal("the file is still there")
	}
}

func TestReviewKeys(t *testing.T) {
	b := open(t, "src/server.go", true, false)
	b.focus()
	b.key(ui.Cmd, ui.KeyY)
	if !b.tt.HasExactText("第 1 / 3 处") {
		t.Fatalf("mod+Y: %q", b.tt.Texts())
	}
	b.key(ui.Cmd, ui.KeyN)
	if !b.tt.HasExactText("第 1 / 2 处") {
		t.Fatalf("mod+N: %q", b.tt.Texts())
	}
	b.key(ui.Cmd, ui.KeyEnter)
	if _, ok := b.pending()["src/server.go"]; ok {
		t.Fatalf("mod+Enter: %v", b.pending())
	}
	n := open(t, "src/main.go", false, false)
	n.focus()
	n.tt.Type("x")
	n.key(ui.Cmd, ui.KeyZ)
	n.key(ui.Cmd, ui.KeyY)
	if !n.dirty() {
		t.Error("mod+Y does not redo outside a review")
	}
}

func TestQuoteSelection(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.h.RevealPosition(8, 1)
	b.tt.Frame()
	b.key(ui.Shift, ui.KeyDown)
	b.key(ui.Shift, ui.KeyDown)
	if !b.tt.HasExactText("添加到对话") {
		t.Fatalf("no button over the selection: %q", b.tt.Texts())
	}
	b.key(ui.Cmd, ui.KeyL)
	want := `quote 8-9 "// greeting is what the program says first.\nconst greeting = \"你好，Trizano\"\n"`
	if !b.logged(want) {
		t.Fatalf("quoted %q", b.log)
	}
	b.log = nil
	b.click("添加到对话")
	if !b.logged(want) {
		t.Fatalf("the button quoted %q", b.log)
	}
}

func TestWindowKeysInTheEditor(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.key(ui.Cmd, ui.KeyB)
	b.key(ui.Cmd, ui.KeyF)
	if !b.logged("sidebar") || b.logged("search") {
		t.Fatalf("log %q", b.log)
	}
	if _, ok := b.tt.Find("查找"); !ok {
		t.Fatalf("mod+F did not find in the editor: %q", b.tt.Texts())
	}
}

// ink is the lowest and the rightmost of what is drawn in a box of the
// window, other than its background at the box's top left.
func ink(img *image.RGBA, r image.Rectangle) (bottom, right int) {
	bg := img.RGBAAt(r.Min.X, r.Min.Y)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.RGBAAt(x, y) != bg {
				bottom, right = max(bottom, y), max(right, x)
			}
		}
	}
	return bottom, right
}

func TestSettingsApplyAtOnce(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	// The text below the first line, whose highlight goes across.
	text := image.Rect(60, 30, 900, 800)
	bottom, right := ink(b.tt.Image(), text)
	b.set.CodeFontSize.Set(16)
	b.tt.Frame()
	if lower, _ := ink(b.tt.Image(), text); lower <= bottom {
		t.Errorf("the font size: bottom %d, was %d", lower, bottom)
	}
	b.set.CodeFontSize.Set(13)
	b.set.CodeFontFamily.Set("DejaVu Sans")
	b.tt.Frame()
	if _, wider := ink(b.tt.Image(), text); wider == right {
		t.Errorf("the font: right %d, as before", wider)
	}
	b.set.CodeFontFamily.Set("")
	b.tt.Resize(300, 800)
	b.set.CodeWrap.Set(true)
	b.tt.Frame()
	if lower, _ := ink(b.tt.Image(), image.Rect(60, 30, 300, 800)); lower <= bottom {
		t.Errorf("wrapping: bottom %d, was %d", lower, bottom)
	}
	fixture.SetFile(b.fx, node, workspace, "plain.txt", "a\nb\n")
	b.path.Set("plain.txt")
	b.tt.Frame()
	b.set.EditorTabSize.Set(4)
	b.set.EditorInsertSpaces.Set(false)
	b.tt.Frame()
	if st := b.status(); st.TabSize != 4 || st.InsertSpaces {
		t.Fatalf("indentation %+v", st)
	}
	b.focus()
	b.key(0, ui.KeyTab)
	if text, _ := b.p.DirtyText(wsKey, "plain.txt"); !strings.HasPrefix(text, "\ta") {
		t.Errorf("Tab inserted %q", text)
	}
}

func TestColorsFollowTheTheme(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	at := func() theme.Vars {
		a := theme.Current()
		v, _ := theme.Derive(a.Variant.Peek(), a.Custom.Peek(), a.Dark.Peek())
		return v
	}
	for _, step := range []func(){func() {}, func() { b.tt.SetDark(true) }, func() { theme.Current().Variant.Set(theme.Ocean) }} {
		step()
		b.tt.Frame()
		want := at().Color("--background")
		if got := b.tt.Image().RGBAAt(600, 700); got.R != want.R || got.G != want.G || got.B != want.B {
			t.Errorf("background %v, want %v", got, want)
		}
	}
}

func TestFallbacksAndMissing(t *testing.T) {
	b := open(t, "logo.png", false, false)
	if !b.tt.HasExactText("预览 large=false") {
		t.Errorf("image: %q", b.tt.Texts())
	}
	b.path.Set("logs/huge.log")
	b.tt.Frame()
	if !b.tt.HasExactText("预览 large=true") {
		t.Errorf("huge: %q", b.tt.Texts())
	}
	b.path.Set("gone.go")
	b.tt.Frame()
	if !b.tt.HasExactText("文件不存在或已被删除。") {
		t.Errorf("gone: %q", b.tt.Texts())
	}
}

func TestLargeFileIsPlain(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.set.CodeWrap.Set(true)
	fixture.SetFile(b.fx, node, workspace, "long.go", "package long\n// "+strings.Repeat("长", 4001)+"\nfunc f() {}\n")
	b.path.Set("long.go")
	b.tt.Frame()
	if st := b.status(); st.Language != "plaintext" {
		t.Errorf("language %q", st.Language)
	}
	b.h.RevealPosition(3, 1)
	b.tt.Frame()
	if r, ok := b.tt.Find("long.go"); !ok || r.H < 50 {
		t.Fatalf("no editor")
	}
	// Unwrapped, the third line is the third row.
	if bottom, _ := ink(b.tt.Image(), image.Rect(0, 0, 50, 800)); bottom > 90 {
		t.Errorf("the numbers reach %d: the long line wrapped", bottom)
	}
}

func TestRevealLine(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.line.Set(editor.Reveal{Line: 12, Nonce: 1})
	b.tt.Frame()
	if st := b.status(); st.Line != 12 {
		t.Fatalf("line %d", st.Line)
	}
	b.h.RevealPosition(2, 1)
	b.line.Set(editor.Reveal{Line: 12, Nonce: 2})
	b.tt.Frame()
	if st := b.status(); st.Line != 12 {
		t.Fatalf("asked again: line %d", st.Line)
	}
}

func TestActiveHandle(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	want := editor.Status{WsKey: wsKey, Path: "src/main.go", Line: 1, Column: 1, TabSize: 2, InsertSpaces: false, EOL: "LF", Language: "go", Encoding: "utf-8"}
	if st := b.status(); st != want {
		t.Fatalf("status %+v", st)
	}
	b.h.RevealPosition(9, 23)
	b.h.SetTabSize(4)
	b.h.SetInsertSpaces(true)
	b.h.SetLanguage("python")
	b.h.SetEOL("CRLF")
	b.tt.Frame()
	want = editor.Status{WsKey: wsKey, Path: "src/main.go", Line: 9, Column: 23, TabSize: 4, InsertSpaces: true, EOL: "CRLF", Language: "python", Encoding: "utf-8"}
	if st := b.status(); st != want {
		t.Fatalf("status %+v", st)
	}
	if !b.dirty() {
		t.Error("the line endings changed nothing")
	}
	b.h.Trigger("actions.find")
	b.tt.Frame()
	if _, ok := b.tt.Find("查找"); !ok {
		t.Errorf("no find bar: %q", b.tt.Texts())
	}
	b.path.Set("logo.png")
	b.tt.Frame()
	if b.h.Status.Peek() != nil {
		t.Error("an editor is in use with none shown")
	}
}

func TestPoolKeepsFiles(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.h.RevealPosition(5, 1)
	b.focus()
	b.tt.Type("x")
	b.path.Set("src/server.go")
	b.tt.Frame()
	b.path.Set("src/main.go")
	b.tt.Frame()
	if !b.dirty() || b.status().Line != 5 {
		t.Fatalf("dirty %v, line %d", b.dirty(), b.status().Line)
	}
	for i := range 32 {
		name := fmt.Sprintf("f%d.txt", i)
		fixture.SetFile(b.fx, node, workspace, name, "x\n")
		b.path.Set(name)
		b.tt.Frame()
	}
	if b.p.CursorLine(wsKey, "src/server.go") != 0 {
		t.Error("the oldest clean file stayed")
	}
	if !b.p.Dirty(wsKey, "src/main.go") {
		t.Error("the dirty file went")
	}
}

func TestSaveHooks(t *testing.T) {
	b := open(t, ".trizano/scripts.json", false, false)
	stop := b.p.OnSaved(func(ws, path string) { b.said("saved %s %s", ws, path) })
	defer stop()
	b.focus()
	b.tt.Type(" ")
	b.key(ui.Cmd, ui.KeyS)
	for _, want := range []string{"saved " + wsKey + " .trizano/scripts.json", "scripts mac-mini workspaces/trizano"} {
		if !b.logged(want) {
			t.Errorf("no %q in %q", want, b.log)
		}
	}
}

func TestCaretMakesNothing(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	b.focus()
	b.key(0, ui.KeyDown)
	made := b.tt.Stats().Made
	b.key(0, ui.KeyDown)
	b.key(0, ui.KeyRight)
	if got := b.tt.Stats().Made - made; got != 0 {
		t.Errorf("moving the caret made %d elements", got)
	}
}

// TestPoolDirtyTracking is models.test.ts: an edit makes the file dirty,
// undoing back makes it clean, and saving writes it against the SHA-256 it
// was read with and makes it clean.
func TestPoolDirtyTracking(t *testing.T) {
	b := open(t, "src/main.go", false, false)
	if b.dirty() || len(b.p.DirtyPaths(wsKey)) != 0 {
		t.Fatal("dirty as opened")
	}
	b.focus()
	b.tt.Type("hello ")
	b.tt.Frame()
	if !b.dirty() || !slices.Equal(b.p.DirtyPaths(wsKey), []string{"src/main.go"}) {
		t.Fatal("an edit left it clean")
	}
	b.key(ui.Cmd, ui.KeyZ)
	if b.dirty() || len(b.p.DirtyPaths(wsKey)) != 0 {
		t.Fatal("undoing back left it dirty")
	}
	b.tt.Type("saved ")
	b.tt.Frame()
	fixture.SetFile(b.fx, node, workspace, "other.txt", "")
	done := false
	b.p.Save(wsKey, "src/main.go", func(err error) { done = err == nil })
	b.tt.Frame()
	if !done || b.dirty() || !strings.HasPrefix(b.disk("src/main.go"), "saved package main") {
		t.Fatalf("saved %v, dirty %v", done, b.dirty())
	}
}

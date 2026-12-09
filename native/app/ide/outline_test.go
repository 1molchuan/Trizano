package ide

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
)

const outlineFile = "docs/outline.md"

// openOutline shows the sample Markdown file of deep headings, as source or
// rendered.
func (r *rig) openOutline(mode layout.MarkdownMode) {
	r.t.Helper()
	// A block high enough to hold every heading of the file.
	r.st.Local.Set(outlineKey, `{"open":true,"height":560}`)
	r.t.Cleanup(func() { r.st.Local.Remove(outlineKey) })
	r.openProject()
	r.ps.SetMarkdownMode(trizanoWs, outlineFile, mode)
	r.ps.ShowFile(trizanoWs, outlineFile, 0)
	r.settle()
}

// row is the outline's row of a heading, absent when it does not show.
func (r *rig) row(name string) (ui.AccessInfo, bool) {
	for _, a := range r.tt.AccessAll() {
		if a.Role == ui.RoleTreeItem && a.Name == name && a.Bounds.W > 0 {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

func (r *rig) hasRow(name string, want bool) {
	r.t.Helper()
	if _, ok := r.row(name); ok != want {
		r.t.Fatalf("row %q shown: %v, want %v; texts %q", name, ok, want, r.tt.Texts())
	}
}

func (r *rig) clickRow(name string) {
	r.t.Helper()
	a, ok := r.row(name)
	if !ok {
		r.t.Fatalf("no row %q; texts %q", name, r.tt.Texts())
	}
	// Past the fold mark at the row's start.
	r.tt.ClickAt(ui.Point{X: a.Bounds.X + a.Bounds.W - 20, Y: a.Bounds.Y + a.Bounds.H/2})
	r.settle()
}

// lineOf is the line from 1 of the first line of the editor's text that starts with prefix.
func (r *rig) lineOf(prefix string) int {
	r.t.Helper()
	for i, l := range strings.Split(r.active.Text(), "\n") {
		if strings.HasPrefix(l, prefix) {
			return i + 1
		}
	}
	r.t.Fatalf("no line %q", prefix)
	return 0
}

// reveal puts the caret on the line starting with prefix, as a handler does.
func (r *rig) reveal(prefix string) {
	line := r.lineOf(prefix)
	r.c.Post(func() { r.active.GoToLine(line) })
	r.settle()
}

func (r *rig) selectedRow() string {
	for _, a := range r.tt.AccessAll() {
		if a.Role == ui.RoleTreeItem && a.Selected && a.Bounds.W > 0 && !strings.Contains(a.Name, ".") {
			return a.Name
		}
	}
	return ""
}

func TestOutlineOfMarkdown(t *testing.T) {
	r := newRig(t, 1200, 900)
	r.openOutline(layout.MarkdownSource)
	for _, h := range []string{"架构说明", "总体设计", "进程", "hub", "事件同步", "回放窗口", "node", "路由", "授权", "附录"} {
		r.hasRow(h, true)
	}
	// Front matter, a fence and an indented block hold no headings.
	for _, h := range []string{"这一行不是标题", "这是代码里的注释", "缩进代码块里的 #"} {
		r.hasRow(h, false)
	}
	// A heading with children folds them away, by its mark.
	hub, _ := r.row("hub")
	r.tt.ClickAt(ui.Point{X: hub.Bounds.X + 8 + 3*outlineIndent + 8, Y: hub.Bounds.Y + hub.Bounds.H/2})
	r.settle()
	r.hasRow("事件同步", false)
	r.hasRow("hub", true)
	r.hasRow("node", true)
}

func TestOutlineOfOtherFiles(t *testing.T) {
	r := newRig(t, 1200, 800)
	r.openProject()
	r.has("当前文件没有大纲", true)
	r.ps.ShowFile(trizanoWs, "src/main.go", 0)
	r.settle()
	r.has("当前文件没有大纲", true)
	r.hasRow("架构说明", false)
	r.openOutline(layout.MarkdownSource)
	r.has("当前文件没有大纲", false)
	r.hasRow("架构说明", true)
}

func TestOutlineClickGoesToHeading(t *testing.T) {
	r := newRig(t, 1200, 900)
	r.openOutline(layout.MarkdownSource)
	r.clickRow("授权")
	if st := r.active.Status.Peek(); st == nil || st.Line != r.lineOf("## 授权") || st.Column != 1 {
		t.Fatalf("status %+v, want line %d", st, r.lineOf("## 授权"))
	}
	// The keyboard is the editor's: what is typed goes to the heading's line.
	r.type_("Z")
	if r.lineOf("Z## 授权") == 0 {
		t.Fatal("typed elsewhere")
	}
}

func TestOutlineFollowsCaret(t *testing.T) {
	r := newRig(t, 1200, 900)
	r.openOutline(layout.MarkdownSource)
	r.reveal("##### 事件同步")
	if got := r.selectedRow(); got != "事件同步" {
		t.Fatalf("selected %q", got)
	}
	r.reveal("## 附录")
	if got := r.selectedRow(); got != "附录" {
		t.Fatalf("selected %q", got)
	}
}

func TestOutlineFollowsEdits(t *testing.T) {
	r := newRig(t, 1200, 900)
	r.openOutline(layout.MarkdownSource)
	r.focusEditor(outlineFile)
	r.tt.Key(ui.Cmd, ui.KeyEnd)
	r.tt.Type("\n# 新增的标题\n")
	r.tt.Advance(100 * time.Millisecond)
	r.hasRow("新增的标题", false)
	r.tt.Advance(200 * time.Millisecond)
	r.hasRow("新增的标题", true)
}

func TestOutlineRemembersItsBlock(t *testing.T) {
	r := newRig(t, 1200, 900)
	r.openOutline(layout.MarkdownSource)
	// Dragging the handle up makes the block higher, and it is kept.
	grip := r.element("调整大纲高度")
	from := ui.Point{X: grip.Bounds.X + grip.Bounds.W/2, Y: grip.Bounds.Y + grip.Bounds.H/2}
	r.tt.Drag(from, ui.Point{X: from.X, Y: from.Y - 40})
	r.settle()
	if raw, _ := r.st.Local.Get(outlineKey); !strings.Contains(raw, `"height":600`) {
		t.Fatalf("stored %s", raw)
	}
	r.click("大纲")
	r.hasRow("架构说明", false)
	if raw, _ := r.st.Local.Get(outlineKey); !strings.Contains(raw, `"open":false`) {
		t.Fatalf("stored %s", raw)
	}
	// A window made again finds it folded.
	r2 := newRig(t, 1200, 900)
	r2.openProject()
	r2.hasRow("架构说明", false)
	if r2.exists("调整大纲高度") {
		t.Fatal("the handle shows with the block folded")
	}
}

func TestGoToHeading(t *testing.T) {
	r := newRig(t, 1200, 900)
	r.openOutline(layout.MarkdownSource)
	r.click("转到")
	r.click("转到文件中的标题…")
	r.has("没有匹配的标题", false)
	r.type_("hub")
	r.has("没有匹配的标题", false)
	r.key(ui.KeyEnter)
	r.settle()
	if st := r.active.Status.Peek(); st == nil || st.Line != r.lineOf("#### hub") {
		t.Fatalf("status %+v, want line %d", st, r.lineOf("#### hub"))
	}
	if !slices.Contains(r.tt.Texts(), "架构说明") {
		t.Logf("texts %q", r.tt.Texts())
	}
}

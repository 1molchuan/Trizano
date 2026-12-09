package ide

import (
	"strings"
	"testing"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/fixture"
)

// openFile shows a file of the sample workspace in the IDE.
func (r *rig) openFile(path string) {
	r.visit(nav.Route{Page: nav.IDE, Node: "mac-mini", Workspace: "trizano", File: path})
}

func (r *rig) pool() *editor.Models { return editor.For(r.m) }

// holds says whether the buffer of a file has text in it.
func (r *rig) holds(path, text string, want bool) {
	r.t.Helper()
	if got, _ := r.pool().Text(trizanoWs, path); strings.Contains(got, text) != want {
		r.t.Fatalf("%s holds %q: %v, want %v; buffer %q", path, text, !want, want, got)
	}
}

// pick chooses an encoding of one of the status bar's two groups.
func (r *rig) pick(group, label string) {
	r.t.Helper()
	r.click("选择编码")
	r.click(group)
	r.click(label)
}

func TestStatusBarEncoding(t *testing.T) {
	r := newRig(t, 1400, 800)
	for path, label := range map[string]string{"docs/legacy-gbk.txt": "GB18030", "docs/legacy-utf16.txt": "UTF-16 LE", "docs/legacy-bom.txt": "UTF-8 with BOM", "src/main.go": "UTF-8"} {
		r.openFile(path)
		if !r.exists("选择编码") || !r.tt.HasText(label) {
			t.Errorf("%s: status bar %q", path, r.tt.Texts())
		}
	}
	r.has("此文件按", false)
}

func TestReopenWithEncoding(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openFile("docs/legacy-gbk.txt")
	r.holds("docs/legacy-gbk.txt", "这是一个用 GBK 保存的旧文件。", true)
	// Clean: reopened at once, the text now what the other encoding makes
	// of the bytes, which are not all valid in it.
	r.pick("用编码重新打开", "UTF-8")
	r.holds("docs/legacy-gbk.txt", "这是一个用 GBK 保存的旧文件。", false)
	r.has("此文件按 UTF-8 解码时有无法识别的字节，保存可能丢失内容。", true)
	r.pick("用编码重新打开", "GB18030")
	r.holds("docs/legacy-gbk.txt", "这是一个用 GBK 保存的旧文件。", true)
	r.has("此文件按", false)

	// With unsaved edits: asked first; declining keeps them.
	r.focusEditor("docs/legacy-gbk.txt")
	r.type_("多出来的字")
	r.pick("用编码重新打开", "Big5")
	r.has("重新打开会丢弃未保存的修改", true)
	r.click("取消")
	r.holds("docs/legacy-gbk.txt", "多出来的字", true)
	r.has("GB18030", true)
	r.pick("用编码重新打开", "Big5")
	r.click("确定")
	r.holds("docs/legacy-gbk.txt", "多出来的字", false)
	r.has("Big5", true)
}

func TestSaveWithEncoding(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openFile("docs/legacy-gbk.txt")
	r.focusEditor("docs/legacy-gbk.txt")
	r.type_("多出来的字")
	// Latin-1 cannot hold the characters: the node's words are shown, the
	// file on disk and in the status bar stay, the edits stay unsaved.
	r.pick("用编码保存", "ISO-8859-1")
	r.has("ISO-8859-1 无法表示字符", true)
	if text, _ := fixture.File(r.act, "mac-mini", "workspaces/trizano", "docs/legacy-gbk.txt"); strings.Contains(text, "多出来的字") {
		t.Error("the file was written")
	}
	if !r.pool().Dirty(trizanoWs, "docs/legacy-gbk.txt") {
		t.Error("the file is not unsaved")
	}
	r.has("GB18030", true)
	// Big5 can: written, and now the file's.
	r.pick("用编码保存", "Big5")
	if text, _ := fixture.File(r.act, "mac-mini", "workspaces/trizano", "docs/legacy-gbk.txt"); !strings.Contains(text, "多出来的字") {
		t.Error("the file was not written")
	}
	if r.pool().Dirty(trizanoWs, "docs/legacy-gbk.txt") {
		t.Error("the file is still unsaved")
	}
	r.has("Big5", true)
}

func TestLossyBanner(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.openFile("docs/legacy-broken.txt")
	r.has("此文件按 UTF-8 解码时有无法识别的字节，保存可能丢失内容。", true)
	// The banner's button opens the status bar's menu.
	r.has("用编码重新打开", false)
	r.click("用其他编码重新打开")
	r.has("用编码重新打开", true)
}

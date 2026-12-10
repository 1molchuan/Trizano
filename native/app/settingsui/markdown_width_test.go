package settingsui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTheMarkdownWidthRowIsFound(t *testing.T) {
	e := window(t, 1200, 800, "/?settings=general")
	e.typeIn("搜索设置", "预览宽度")
	e.has("Markdown 预览宽度")
	e.click("Markdown 预览宽度")
	e.at("/?row=ide-markdown-width&settings=ide")
}

func TestMarkdownWidthChoices(t *testing.T) {
	e := window(t, 1200, 800, "/?row=ide-markdown-width&settings=ide")
	st := e.set.IDEMarkdownWidth
	if st.Peek() != 720 {
		t.Fatalf("width %d at first", st.Peek())
	}
	e.press(ui.RolePopUpButton, "Markdown 预览宽度")
	e.click("全宽")
	if st.Peek() != 0 {
		t.Fatalf("full: %d", st.Peek())
	}
	e.press(ui.RolePopUpButton, "Markdown 预览宽度")
	e.click("自定义")
	if st.Peek() != 880 {
		t.Fatalf("custom starts at %d", st.Peek())
	}
	e.typeIn("预览宽度（像素）", "1000")
	e.key(0, ui.KeyEnter)
	if st.Peek() != 1000 {
		t.Fatalf("typed 1000: %d", st.Peek())
	}
	e.press(ui.RolePopUpButton, "Markdown 预览宽度")
	e.click("适中")
	if st.Peek() != 720 {
		t.Fatalf("moderate: %d", st.Peek())
	}
}

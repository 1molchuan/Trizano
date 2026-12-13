package hosting

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/toast"
)

// Open opens the link in the system's browser, a new tab in a browser.
func Open(c *ui.Context, l Link) { c.OpenURL(l.URL) }

// Copy puts the link on the clipboard, and says so.
func Copy(c *ui.Context, l Link) {
	c.WriteClipboardThen(l.URL, func(err error) {
		if err != nil {
			toast.Show(c, toast.Toast{Title: "复制失败", Description: err.Error(), Tone: toast.Error})
			return
		}
		toast.Show(c, toast.Toast{Title: "已复制链接", Duration: 2 * time.Second})
	})
}

// The names of the menu items that go to a platform's pages, as they say
// the platform.
func OpenWords(l Link) string   { return "在 " + l.Kind.Name() + " 中打开" }
func CopyWords(l Link) string   { return "复制 " + l.Kind.Name() + " 链接" }
func CommitWords(l Link) string { return "在 " + l.Kind.Name() + " 中打开提交" }
func PullRequestWords(l Link) string {
	return "在 " + l.Kind.Name() + " 上新建" + l.PullRequestWord() + "…"
}

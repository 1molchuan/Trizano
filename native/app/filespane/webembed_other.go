//go:build !js

package filespane

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/panes"
)

// NewWebView makes a web view for the window the program shows, which a
// pane of embedded pages (a PDF's viewer, a Word document's page) puts in its
// place. The program sets it once the window exists; without it, as in
// tests, those files offer a download instead. The web view's pages come
// from the program's own scheme, tzn://localhost/, which serves its embedded
// pages and, for the hub's /nodes/, signs the requests in as the device (K2
// findings §1).
var NewWebView func() (*mygo.WebView, error)

// scheme is the address the program's pages are served at.
const scheme_ = "tzn://localhost"

// pdfViewer says a PDF can be shown: the system's web view has its own
// viewer.
func (pn *pane) pdfViewer() bool { return NewWebView != nil }

// embedURL is the address of a page of the program's own, in an embedded
// page's terms: "/embed/docx.html".
func embedURL(page string) string { return "/" + page }

// embedPage shows the page at src, a path of the program's scheme, in a web
// view, which the pane makes as it is shown and destroys as it goes: the
// same web view shows another file as src changes. A web view costs a
// process of the system's engine, so the pane makes one only for these.
func (pn *pane) embedPage(src func() string, title string) {
	v, err := NewWebView()
	if err != nil {
		panes.Empty(nil, "无法预览此文件："+err.Error(), "", nil)
		return
	}
	ui.OnCleanup(v.Destroy)
	first := true
	ui.Watch(src, func(u, _ string) {
		if first {
			first = false
			v.Page().LoadURL(scheme_ + u)
			return
		}
		v.Page().LoadURL(scheme_ + u)
	})
	ui.WebView(v).Label(title).Style(s.Grow(1), s.Width(s.Fill))
}

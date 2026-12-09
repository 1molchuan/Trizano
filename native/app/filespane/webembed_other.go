//go:build !js

package filespane

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/browserpane"
	"github.com/1molchuan/trizano/native/app/embed"
	"github.com/1molchuan/trizano/native/app/panes"
)

// pdfViewer says a PDF can be shown: the system's web view has its own
// viewer.
func (pn *pane) pdfViewer() bool { return embed.NewWebView != nil }

// webPages says the program's own pages can be shown: where it has a web
// view.
func (pn *pane) webPages() bool { return embed.NewWebView != nil }

// embedURL is the address of a page of the program's own, in an embedded
// page's terms: "/embed/docx.html".
func embedURL(page string) string { return "/" + page }

// embedPage shows the page at src, a path of the program's scheme, in a web
// view, which the pane makes as it is shown and destroys as it goes: the
// same web view shows another file as src changes. A web view costs a
// process of the system's engine, so the pane makes one only for these.
//
// A page that tells the program something (the Word page's button when it
// cannot show the file) says it with message, under id: onMessage, unless
// nil, runs on the main thread.
func (pn *pane) embedPage(src func() string, title, id string, onMessage func(message string)) {
	v, err := embed.NewWebView()
	if err != nil {
		panes.Empty(nil, "无法预览此文件："+err.Error(), "", nil)
		return
	}
	ui.OnCleanup(v.Destroy)
	if onMessage != nil {
		ui.OnCleanup(browserpane.Listen(id, func(message string) { pn.c.Post(func() { onMessage(message) }) }))
	}
	first := true
	ui.Watch(src, func(u, _ string) {
		if first {
			first = false
			v.Page().LoadURL(embed.Scheme + u)
			return
		}
		v.Page().LoadURL(embed.Scheme + u)
	})
	ui.WebView(v).Label(title).Style(s.Grow(1), s.Width(s.Fill))
}

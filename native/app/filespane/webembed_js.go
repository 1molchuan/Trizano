package filespane

import (
	"syscall/js"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/embed"
)

// pdfViewer says the browser has a viewer of its own for PDFs
// (navigator.pdfViewerEnabled), which an embedded page then shows.
func (pn *pane) pdfViewer() bool {
	return js.Global().Get("navigator").Get("pdfViewerEnabled").Truthy()
}

// webPages says the program's own pages can be shown: always in a frame.
func (pn *pane) webPages() bool { return true }

// embedURL is the address of a page of the program's own, which the hub
// serves beside the program: relative to the page the program runs in.
func embedURL(page string) string { return page }

// embedPage shows the page at src in a frame under the window's canvas (K2
// findings §3): the same frame shows another file as src changes.
//
// A page that tells the program something posts {trizano: 2, id, op} to its
// parent: onMessage, unless nil, runs for those under id.
func (pn *pane) embedPage(src func() string, title, id string, onMessage func(message string)) {
	frame := js.Global().Get("document").Call("createElement", "iframe")
	frame.Set("title", title)
	frame.Get("style").Set("border", "0")
	frame.Get("style").Set("background", "transparent")
	el := embed.Element(frame, func(w, h float32) {})
	el.Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill)).Label(title)
	ui.Watch(src, func(u, _ string) { frame.Set("src", u) })
	if onMessage != nil {
		hear := js.FuncOf(func(_ js.Value, args []js.Value) any {
			data := args[0].Get("data")
			if args[0].Get("source").Equal(frame.Get("contentWindow")) && data.Type() == js.TypeObject && data.Get("trizano").Equal(js.ValueOf(2)) && data.Get("id").String() == id {
				onMessage(data.Get("op").String())
			}
			return nil
		})
		js.Global().Call("addEventListener", "message", hear)
		ui.OnCleanup(func() {
			js.Global().Call("removeEventListener", "message", hear)
			hear.Release()
		})
	}
}

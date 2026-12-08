package filespane

import (
	"syscall/js"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// desktop and windows say what the menus offer: a browser has no program of
// the machine's to open a node's file with.
const (
	desktop = false
	windows = false
)

// openLocal is never asked of a browser, whose menus do not offer it.
func openLocal(*Files, *hubv1.Node, string, *nodev1.Workspace, string, string) {}

// mimeOf is the type of a file by its name, which a browser gives the files
// it reads (File.type); the page's own types are the browser's to say.
func mimeOf(string) string { return "" }

// pickFiles has the page's file chooser pick files for dir, as the web's
// hidden file input.
func pickFiles(pn *pane, dir string) {
	input := js.Global().Get("document").Call("createElement", "input")
	input.Set("type", "file")
	input.Set("multiple", true)
	var change js.Func
	change = js.FuncOf(func(js.Value, []js.Value) any {
		change.Release()
		list := input.Get("files")
		var files []local
		pending := list.Length()
		for i := range list.Length() {
			readFile(pn.c.Post, list.Index(i), func(l local) {
				files = append(files, l)
				if pending--; pending == 0 {
					pn.f.upload(pn.node, pn.wsKey, pn.p.Workspace.Peek().GetName(), dir, files)
				}
			})
		}
		return nil
	})
	input.Call("addEventListener", "change", change)
	input.Call("click")
}

// readFile reads a File of the page and gives it to fn through post, on the
// main thread.
func readFile(post func(func()), f js.Value, fn func(local)) {
	name, typ := f.Get("name").String(), f.Get("type").String()
	var then js.Func
	then = js.FuncOf(func(_ js.Value, a []js.Value) any {
		then.Release()
		b := make([]byte, a[0].Get("byteLength").Int())
		js.CopyBytesToGo(b, js.Global().Get("Uint8Array").New(a[0]))
		post(func() { fn(local{name: name, mimeType: typ, data: b}) })
		return nil
	})
	f.Call("arrayBuffer").Call("then", then)
}

package composer

import (
	"syscall/js"

	"github.com/egoist/mygo/ui"
)

// listenPaste takes the files of the page's paste events while focused
// says the composer has the keyboard: MyGo's browser backend reads the
// text formats alone (k1 §7), and its paste command brings the text.
func listenPaste(c *ui.Context, focused func() bool, add func([]file)) {
	fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		items := args[0].Get("clipboardData").Get("items")
		for i := range items.Length() {
			if it := items.Index(i); it.Get("kind").String() == "file" {
				readFile(c.Post, it.Call("getAsFile"), func(f file) {
					if focused() {
						add([]file{f})
					}
				})
			}
		}
		return nil
	})
	doc := js.Global().Get("document")
	doc.Call("addEventListener", "paste", fn)
	ui.OnCleanup(func() {
		doc.Call("removeEventListener", "paste", fn)
		fn.Release()
	})
}

// readFile reads a File of the page and gives it to fn through post, on
// the main thread.
func readFile(post func(func()), f js.Value, fn func(file)) {
	name, typ := f.Get("name").String(), f.Get("type").String()
	var then js.Func
	then = js.FuncOf(func(_ js.Value, a []js.Value) any {
		then.Release()
		b := make([]byte, a[0].Get("byteLength").Int())
		js.CopyBytesToGo(b, js.Global().Get("Uint8Array").New(a[0]))
		post(func() { fn(file{name: name, mimeType: typ, data: b}) })
		return nil
	})
	f.Call("arrayBuffer").Call("then", then)
}

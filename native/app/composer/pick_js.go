package composer

import "syscall/js"

// pick has the page's file chooser pick files to attach, as the web's
// hidden file input.
func (k *composer) pick() {
	input := js.Global().Get("document").Call("createElement", "input")
	input.Set("type", "file")
	input.Set("multiple", true)
	var change js.Func
	change = js.FuncOf(func(js.Value, []js.Value) any {
		change.Release()
		files := input.Get("files")
		for i := range files.Length() {
			readFile(k.scope.Post, files.Index(i), func(f file) { k.addFiles([]file{f}) })
		}
		return nil
	})
	input.Call("addEventListener", "change", change)
	input.Call("click")
}

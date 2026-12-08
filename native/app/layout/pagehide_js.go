//go:build js

package layout

import "syscall/js"

// onPageHide calls fn when the page goes away, which no later timer survives.
func onPageHide(fn func()) {
	js.Global().Call("addEventListener", "pagehide", js.FuncOf(func(js.Value, []js.Value) any {
		fn()
		return nil
	}))
}

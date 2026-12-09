//go:build js

// Package unload makes a browser ask before its page goes (beforeunload), as
// long as the editors hold unsaved edits. A desktop window asks through its
// shell, and this does nothing there.
package unload

import "syscall/js"

// leave is the handler of the page's beforeunload while files have unsaved
// edits, and tracking says it is set: closing or reloading the page then asks
// the browser's question, which the browser words itself.
var (
	leave    js.Func
	tracking bool
)

// Guard makes the browser ask before the page goes while the editors
// hold unsaved edits, and stops asking when they do not.
func Guard(dirty bool) {
	if dirty == tracking {
		return
	}
	tracking = dirty
	if !dirty {
		js.Global().Call("removeEventListener", "beforeunload", leave)
		leave.Release()
		return
	}
	leave = js.FuncOf(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		// Chrome asks only if the event's returnValue is set.
		args[0].Set("returnValue", "")
		return nil
	})
	js.Global().Call("addEventListener", "beforeunload", leave)
}

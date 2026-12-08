//go:build parity && js

package workspace

import "syscall/js"

// The parity bench (native/web/parity) opens the web client's dialogs by
// clicking where the web client has them; the sidebar of this client does
// not have them yet, so the page gets trizanoWorkspace("add"), which opens
// Add. Only builds with the tag parity have it.
func init() {
	js.Global().Set("trizanoWorkspace", js.FuncOf(func(_ js.Value, args []js.Value) any {
		kind := args[0].String()
		for c := range hosts {
			c.Post(func() {
				if kind == "add" {
					Add(c, func(string, string) {})
				}
			})
		}
		return nil
	}))
}

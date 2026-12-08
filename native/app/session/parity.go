//go:build parity && js

package session

import "syscall/js"

// The parity bench (native/web/parity) opens the web client's import of
// native sessions from the sidebar's menu of a workspace, which this
// client's sidebar does not have yet: the page gets trizanoSession("import"),
// which opens it for the workspace of the session shown. Only builds with
// the tag parity have it.
func init() {
	js.Global().Set("trizanoSession", js.FuncOf(func(_ js.Value, args []js.Value) any {
		kind := args[0].String()
		for c, h := range hosts {
			c.Post(func() {
				if kind != "import" {
					return
				}
				key := h.nav.Current().Key()
				w := workspaceOf(nodeOf(h.m, key.Node), h.m.Session(key).Info.Peek().GetWorkspace())
				ImportNative(c, key.Node, w.GetName(), w.GetTitle(), nil)
			})
		}
		return nil
	}))
}

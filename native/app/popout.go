package app

import (
	"github.com/egoist/mygo/ui"

	appshell "github.com/1molchuan/trizano/native/app/shell"
)

// openTerminal shows a terminal in a window of its own, as the web's popup of
// /t/<node>/<id>: the desktop app's shell makes the window, a browser the popup.
func openTerminal(c *ui.Context, node, terminal string) {
	if appshell.Current != nil {
		appshell.Current.OpenTerminal(node, terminal)
		return
	}
	popup(c, node, terminal)
}

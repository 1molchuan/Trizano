//go:build js

package app

import (
	"syscall/js"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/nav"
)

// popup opens the terminal's page in a window of the browser's, as the web's
// window.open of its address; the first router of the page follows the
// fragment, so it shows the page at once.
func popup(_ *ui.Context, node, terminal string) {
	to := nav.Route{Page: nav.Terminal, Node: node, Terminal: terminal}
	js.Global().Call("open", "#"+to.String(), "_blank", "popup,width=960,height=640")
}

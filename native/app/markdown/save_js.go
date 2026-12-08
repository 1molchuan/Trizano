package markdown

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
)

// Download saves what src addresses (as Preview.Src) as the browser
// downloads a page's: the hub, of the page's origin, answers its download
// address as an attachment.
func Download(c *ui.Context, act state.Actions, _, src string) {
	if src[0] == '/' {
		c.OpenURL(act.Hub().URL + src)
		return
	}
	c.OpenURL(src)
}

package filespane

import (
	"syscall/js"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// openMedia opens the media the node serves at url: the page's video element
// plays it, with the page's own sign-in.
func openMedia(pn *pane, url string, done func(p *ui.VideoPlayer, closer func(), err error)) {
	p, err := video.OpenURL(js.Global().Get("location").Get("origin").String() + url)
	done(p, func() {}, err)
}

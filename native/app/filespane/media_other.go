//go:build !js

package filespane

import (
	"context"
	"io"
	"net/http"
	"os"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// openMedia opens the media the node serves at url: the system's media
// framework plays files, not what the hub signs requests for, so the file
// is read into a temporary one first. done gets the player and what ends it.
func openMedia(pn *pane, url string, done func(p *ui.VideoPlayer, closer func(), err error)) {
	var path string
	hub := pn.p.Act.Hub()
	pn.scope.Do(func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, hub.URL+url, nil)
		if err != nil {
			return err
		}
		res, err := hub.HTTP.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		out, err := os.CreateTemp("", "trizano-media-*")
		if err != nil {
			return err
		}
		defer out.Close()
		path = out.Name()
		_, err = io.Copy(out, res.Body)
		return err
	}, func(err error) {
		if err != nil {
			done(nil, nil, err)
			return
		}
		p, err := video.Open(path)
		done(p, func() { os.Remove(path) }, err)
	})
}

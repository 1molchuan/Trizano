package filespane

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/picture"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

func toastMessage(err error) string { return toast.Message(err) }

// loadImage reads and decodes the image a node serves at url (a path of the
// hub), through the hub with the device's ticket, for c's window, shrunk to side
// on its longest side (0: as it is). The lightbox that loads it as well shares
// the one load (picture.Load).
func loadImage(ctx context.Context, c *ui.Context, act state.Actions, url string, side int) (*picture.Picture, error) {
	return picture.Load(ctx, c, url, side, func(ctx context.Context) ([]byte, error) {
		hub := act.Hub()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, hub.URL+url, nil)
		if err != nil {
			return nil, err
		}
		res, err := hub.HTTP.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s：%s", url, res.Status)
		}
		return io.ReadAll(res.Body)
	})
}

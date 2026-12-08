package filespane

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

func toastMessage(err error) string { return toast.Message(err) }

// loadImage reads and decodes the image a node serves at url (a path of the
// hub), through the hub with the device's ticket.
func loadImage(ctx context.Context, act state.Actions, url string) (ui.ImageSource, error) {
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
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(data[:min(len(data), 512)], []byte("<svg")) {
		return ui.ParseSVG(data)
	}
	return ui.DecodeBitmap(data)
}

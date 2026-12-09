//go:build !js

package picture

import (
	"bytes"
	"image"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp" // ui.DecodeBitmap decodes what package image has registered
)

func decodeBitmap(data []byte) (ui.ImageSource, error) { return ui.DecodeBitmap(data) }

// decode decodes a bitmap, no larger than side on a side where side is not 0,
// and returns its size in its file, upright.
func decode(data []byte, side int) (*ui.Bitmap, int, int, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	o := 0
	if format == "jpeg" {
		o = exifOrientation(data)
	}
	// The size upright, which is what is shown of it.
	w, h := cfg.Width, cfg.Height
	if o >= 5 {
		w, h = h, w
	}
	if side == 0 || max(w, h) <= side {
		bm, err := ui.DecodeBitmap(data)
		return bm, w, h, err
	}
	bm, err := shrink(data, format, cfg.Width, cfg.Height, o, side)
	return bm, w, h, err
}

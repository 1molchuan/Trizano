// Package picture decodes the images the client shows, whose formats are not
// known up front: an SVG, or what MyGo's bitmaps take (PNG, JPEG, GIF) and
// WebP besides. The desktop decodes WebP in Go (golang.org/x/image/webp); the
// browser's build leaves that decoder out and has the browser decode it,
// which its own image tags do as well. AVIF and HEIC decode nowhere here: the
// browser's tags show AVIF in the web client, and HEIC in Safari alone.
package picture

import (
	"bytes"
	"time"

	"github.com/egoist/mygo/ui"
)

// shownAfter is when a picture decoded has shown on its window: its first frame
// has drawn it and the GPU holds it, with room for a slow frame. One that shows
// later, or again after its texture went, is decoded again for it.
const shownAfter = 2 * time.Second

// Decode decodes the bytes of an image: an SVG, or a bitmap whose pixels in
// memory go once it has shown on c's window (ui.Bitmap.ReleasePixels), as the
// GPU keeps a copy; the CPU renderer, or a texture made again, decodes the
// bytes again. A screenshot of 2560×1440 holds 14 MB decoded, and a third more
// for the halvings it shows small with, where its PNG holds a few hundred
// kilobytes. It may run on any goroutine.
func Decode(c *ui.Context, data []byte) (ui.ImageSource, error) {
	if bytes.Contains(data[:min(len(data), 512)], []byte("<svg")) {
		return ui.ParseSVG(data)
	}
	img, err := decodeBitmap(data)
	if b, ok := img.(*ui.Bitmap); ok {
		c.Post(func() { c.After(shownAfter, b.ReleasePixels) })
	}
	return img, err
}

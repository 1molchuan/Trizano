// Package picture decodes the images the client shows, whose formats are not
// known up front: an SVG, or what MyGo's bitmaps take (PNG, JPEG, GIF) and
// WebP besides. The desktop decodes WebP in Go (golang.org/x/image/webp); the
// browser's build leaves that decoder out and has the browser decode it,
// which its own image tags do as well. AVIF and HEIC decode nowhere here: the
// browser's tags show AVIF in the web client, and HEIC in Safari alone.
package picture

import (
	"bytes"

	"github.com/egoist/mygo/ui"
)

// Decode decodes the bytes of an image: an SVG, or a bitmap.
func Decode(data []byte) (ui.ImageSource, error) {
	if bytes.Contains(data[:min(len(data), 512)], []byte("<svg")) {
		return ui.ParseSVG(data)
	}
	return decodeBitmap(data)
}

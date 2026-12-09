// Package picture decodes the images the client shows, whose formats are not
// known up front: an SVG, or what MyGo's bitmaps take (PNG, JPEG, GIF) and
// WebP besides. The desktop decodes WebP in Go (golang.org/x/image/webp); the
// browser's build leaves that decoder out and has the browser decode it,
// which its own image tags do as well. AVIF and HEIC decode nowhere here: the
// browser's tags show AVIF in the web client, and HEIC in Safari alone.
package picture

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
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

// thumbScale is the most pixels a DIP that Thumbnail keeps pixels for: a display
// at 300%, or at 200% with the font size raised by half (the window's zoom). A
// finer one would draw the thumbnail from the halving kept, a little softer.
const thumbScale = 3

// Thumbnail decodes a picture shown no larger than w×h DIPs, cropped or
// fitted. Of a bitmap far larger, it keeps only the halving of it that MyGo
// would draw it from at up to thumbScale pixels a DIP, made as MyGo makes its
// halvings, so it draws as before from a quarter of the pixels for each
// halving: of a 2880×1800 screenshot under a strip of 256×208, 1440×900. It
// halves a picture whose sides halve evenly, and one that is not a JPEG, which
// an EXIF orientation may turn; others decode as Decode does. It may run on any
// goroutine.
func Thumbnail(c *ui.Context, data []byte, w, h float32) (ui.ImageSource, error) {
	n := 0
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && format != "jpeg" {
		n = halvings(cfg.Width, cfg.Height, w, h)
	}
	if n == 0 {
		return Decode(c, data)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	px := premultiplied(img)
	for range n {
		px = halve(px)
	}
	if !px.Opaque() {
		return ui.NewBitmap(px), nil
	}
	// Opaque, its pixels are those of a PNG of it exactly: the bitmap decodes
	// that again when it needs them, and lets them go once shown, as Decode's.
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, px); err != nil {
		return nil, err
	}
	return Decode(c, buf.Bytes())
}

// halvings is how many times a picture of pw×ph pixels halves, its sides
// evenly, and still shows at w×h DIPs from no coarser a halving than MyGo
// would draw it from at thumbScale pixels a DIP: it takes the halving
// log2(shrink) rounded down (ui's Bitmap levels).
func halvings(pw, ph int, w, h float32) int {
	n := 0
	for shrink := min(float32(pw)/w, float32(ph)/h) / thumbScale; shrink >= 2 && pw%2 == 0 && ph%2 == 0; shrink /= 2 {
		n, pw, ph = n+1, pw/2, ph/2
	}
	return n
}

// premultiplied is img in premultiplied RGBA, as MyGo converts what it decodes.
func premultiplied(img image.Image) *image.RGBA {
	b := img.Bounds()
	if m, ok := img.(*image.RGBA); ok && m.Stride == 4*b.Dx() && b.Min == (image.Point{}) {
		return m
	}
	m := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(m, m.Bounds(), img, b.Min, draw.Src)
	return m
}

// halve is px, of even sides, half as large: each pixel the mean of the 2×2 it
// covers, rounded, as MyGo makes the levels it draws a bitmap smaller from.
func halve(px *image.RGBA) *image.RGBA {
	w, h := px.Rect.Dx()/2, px.Rect.Dy()/2
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		r0, r1, o := px.Pix[2*y*px.Stride:], px.Pix[(2*y+1)*px.Stride:], out.Pix[y*out.Stride:]
		for i := range 4 * w {
			j := i/4*8 + i%4
			o[i] = uint8((uint32(r0[j]) + uint32(r0[j+4]) + uint32(r1[j]) + uint32(r1[j+4]) + 2) / 4)
		}
	}
	return out
}

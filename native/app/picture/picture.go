// Package picture decodes the images the client shows, whose formats are not
// known up front: an SVG, or what MyGo's bitmaps take (PNG, JPEG, GIF) and
// WebP besides. The desktop decodes WebP in Go (golang.org/x/image/webp); the
// browser's build leaves that decoder out and has the browser decode it,
// which its own image tags do as well. AVIF and HEIC decode nowhere here: the
// browser's tags show AVIF in the web client, and HEIC in Safari alone.
package picture

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// shownAfter is when a picture decoded has shown on its window: its first frame
// has drawn it and the GPU holds it, with room for a slow frame. One that shows
// later, or again after its texture went, is decoded again for it.
const shownAfter = 2 * time.Second

// Picture is a picture decoded, and the size it has in its file: a bitmap shrunk
// to a limit on its sides (Open) is smaller than that.
type Picture struct {
	Source ui.ImageSource
	// Width and Height are the size of the picture as it is shown upright, before
	// it was shrunk.
	Width, Height int
}

// Whole is the picture of a source that was not shrunk.
func Whole(src ui.ImageSource) *Picture {
	w, h := ui.ImageSize(src)
	return &Picture{src, int(w), int(h)}
}

// Shrunk tells whether the picture was shrunk to fit its limit.
func (p *Picture) Shrunk() bool {
	w, h := ui.ImageSize(p.Source)
	return int(w) != p.Width || int(h) != p.Height
}

// Open decodes an image for being looked at large, as Decode does, but of a
// bitmap whose long side is over side it makes one whose long side is side, in
// the shape it has: how much memory it takes follows what is shown, and not the
// picture, which may be a hundred times larger (see shrink). A side of 0 is no
// limit. It may run on any goroutine.
func Open(c *ui.Context, data []byte, side int) (*Picture, error) {
	if bytes.Contains(data[:min(len(data), 512)], []byte("<svg")) {
		svg, err := ui.ParseSVG(data)
		if err != nil {
			return nil, err
		}
		return Whole(svg), nil
	}
	bm, w, h, err := decode(data, side)
	if err != nil {
		return nil, err
	}
	c.Post(func() { c.After(shownAfter, bm.ReleasePixels) })
	return &Picture{bm, w, h}, nil
}

// scaledSize is the size of a w×h picture whose long side is side, in its shape,
// as MyGo shrinks a bitmap (ui.DecodeBitmapScaled).
func scaledSize(w, h, side int) (int, int) {
	if w > h {
		return side, max(h*side/w, 1)
	}
	return max(w*side/h, 1), side
}

// flight is a picture being loaded.
type flight struct {
	done chan struct{}
	pic  *Picture
	err  error
}

// flights are the pictures being loaded now, by what loads them: the address and
// the limit of its sides.
var flights sync.Map // flightKey → *flight

type flightKey struct {
	key  string
	side int
}

// Load reads the picture that key names with fetch and opens it for side. Of any
// number of callers that ask for the same key and side while it loads, one reads
// it and decodes it: the others wait for that, each until its ctx is done. What
// is loaded is not kept: it is the caller's to keep.
func Load(ctx context.Context, c *ui.Context, key string, side int, fetch func(context.Context) ([]byte, error)) (*Picture, error) {
	got, had := flights.LoadOrStore(flightKey{key, side}, &flight{done: make(chan struct{})})
	f := got.(*flight)
	if !had {
		// Detached: it serves everyone who waits, not the caller that came first.
		go func() {
			defer flights.Delete(flightKey{key, side})
			defer close(f.done)
			data, err := fetch(context.WithoutCancel(ctx))
			if err != nil {
				f.err = err
				return
			}
			f.pic, f.err = Open(c, data, side)
		}()
	}
	select {
	case <-f.done:
		return f.pic, f.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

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
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && max(cfg.Width, cfg.Height) > thumbShrinkAbove {
		// So large that decoding it whole is what costs: of a photo of 8000×6000 a
		// thumbnail needs 1000×750, which the shrinking decode makes of a few
		// megabytes of memory where this took more than 250.
		pic, err := Open(c, data, shrunkSide(cfg.Width, cfg.Height, w, h))
		if err != nil {
			return nil, err
		}
		return pic.Source, nil
	}
	if err == nil && format != "jpeg" {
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

// thumbShrinkAbove is the long side over which a thumbnail is decoded shrunk,
// and not whole: where a picture holds more than 64 MB decoded, 4096² pixels.
const thumbShrinkAbove = 4096

// shrunkSide is the long side of the picture of pw×ph pixels that a thumbnail
// of w×h DIPs keeps: it halves it as many times as halvings would, evenly or not.
func shrunkSide(pw, ph int, w, h float32) int {
	n := int(math.Log2(float64(min(float32(pw)/w, float32(ph)/h) / thumbScale)))
	return max(pw, ph) >> max(n, 0)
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

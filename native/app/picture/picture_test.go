package picture

// A WebP, which MyGo's own decoders leave out, decodes to a bitmap of its
// size (TestWebPDecodes). A bitmap whose pixels went once it showed draws the
// same, whole and at its halvings (TestShownBitmapDrawsTheSame). A thumbnail
// of a large picture keeps a halving of it, and draws as the whole picture
// does, opaque or not, closed and open, at 1 to 3 pixels a DIP
// (TestThumbnailDrawsTheSame).

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// webp1x1 is a lossy WebP of one pixel.
const webp1x1 = "UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA"

func TestWebPDecodes(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(webp1x1)
	if err != nil {
		t.Fatal(err)
	}
	var img ui.ImageSource
	ui.NewTester(func() { img, err = Decode(ui.Current(), data) }, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := ui.ImageSize(img); w != 1 || h != 1 {
		t.Errorf("decoded %vx%v", w, h)
	}
}

func TestShownBitmapDrawsTheSame(t *testing.T) {
	pic := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for y := range 200 {
		for x := range 320 {
			pic.Set(x, y, color.NRGBA{uint8(x), uint8(y), uint8(x ^ y), uint8(128 + x%128)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, pic); err != nil {
		t.Fatal(err)
	}
	// draw shows the bitmap Decode made, or the one decoded as it was, at each
	// width, after the time Decode lets its pixels go.
	draw := func(decode func(c *ui.Context) ui.ImageSource) []*image.RGBA {
		width := ui.NewSignal[float32](320)
		tt := ui.NewTester(func() {
			img := decode(ui.Current())
			ui.Image(func() ui.ImageSource { return img }).Style(s.Width(width.Get), s.Height(func() float32 { return width.Get() * 200 / 320 }))
		}, 320, 200)
		tt.Advance(2 * shownAfter)
		var shots []*image.RGBA
		for _, w := range []float32{320, 80, 30} {
			width.Set(w)
			tt.Frame()
			shots = append(shots, tt.Image())
		}
		return shots
	}
	shown := draw(func(c *ui.Context) ui.ImageSource {
		img, err := Decode(c, buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return img
	})
	kept := draw(func(*ui.Context) ui.ImageSource {
		b, err := ui.DecodeBitmap(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return b
	})
	for i := range shown {
		if !bytes.Equal(shown[i].Pix, kept[i].Pix) {
			t.Errorf("shot %d differs from the bitmap that kept its pixels", i)
		}
	}
}

func TestThumbnailDrawsTheSame(t *testing.T) {
	for _, alpha := range []bool{false, true} {
		pic := image.NewNRGBA(image.Rect(0, 0, 1664, 1280))
		for y := range 1280 {
			for x := range 1664 {
				a := uint8(255)
				if alpha {
					a = uint8(64 + (x+y)%192)
				}
				pic.Set(x, y, color.NRGBA{uint8(x * 7), uint8(y * 3), uint8(x ^ y), a})
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, pic); err != nil {
			t.Fatal(err)
		}
		// draw shows the picture as the timeline's thumbnails do: a square of
		// 56 cropped, then open, at most 256×208, at each scale.
		draw := func(decode func(c *ui.Context) ui.ImageSource) []*image.RGBA {
			open := ui.NewSignal(false)
			size := func() s.Length {
				if open.Get() {
					return s.Auto
				}
				return 56
			}
			var img ui.ImageSource
			tt := ui.NewTester(func() {
				img = decode(ui.Current())
				ui.Image(func() ui.ImageSource { return img }).Fit(ui.Cover).Style(s.Width(size), s.Height(size), s.When(open.Get, s.MaxHeight(208), s.MaxWidth(256)))
			}, 300, 260)
			tt.Advance(2 * shownAfter)
			var shots []*image.RGBA
			for _, scale := range []float32{1, 2, 3} {
				tt.SetScale(scale)
				for _, o := range []bool{false, true} {
					open.Set(o)
					tt.Frame()
					shots = append(shots, tt.Image())
				}
			}
			return shots
		}
		var thumb ui.ImageSource
		small := draw(func(c *ui.Context) ui.ImageSource {
			var err error
			if thumb, err = Thumbnail(c, buf.Bytes(), 256, 208); err != nil {
				t.Fatal(err)
			}
			return thumb
		})
		whole := draw(func(*ui.Context) ui.ImageSource {
			b, err := ui.DecodeBitmap(buf.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			return b
		})
		if w, h := ui.ImageSize(thumb); w != 832 || h != 640 {
			t.Errorf("alpha %v: the thumbnail keeps %vx%v, want the halving 832x640", alpha, w, h)
		}
		for i := range small {
			if !bytes.Equal(small[i].Pix, whole[i].Pix) {
				t.Errorf("alpha %v: shot %d differs from the whole picture's", alpha, i)
			}
		}
	}
}

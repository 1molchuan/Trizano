//go:build !js

package picture

// A picture over the limit decodes to one of the limit's size and shape, whose
// original size stays at hand (TestOpenShrinksToTheLimit, over each limit the
// setting offers). Decoded in the format it is in the file, and averaged from
// there, it comes out as when it is decoded whole, converted to RGBA and then
// shrunk, in every format (TestShrunkDecodeIsTheWholeDecodeShrunk), and upright
// as its EXIF orientation says (TestShrunkJPEGIsUpright). A picture that many ask
// for at once is read once (TestLoadReadsOnce).

import (
	"bytes"
	"context"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed testdata/lossy.webp
var lossyWebP []byte

//go:embed testdata/lossless.webp
var losslessWebP []byte

// sweep is an opaque picture of w×h with edges in it, so that a box that misses
// one is seen.
func sweep(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8((x/16 + y/16) % 2 * 255), 255}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// window makes a context to decode for.
func window() *ui.Context {
	var c *ui.Context
	ui.NewTester(func() { c = ui.Current() }, 10, 10)
	return c
}

// shown is img as it is drawn at its own size.
func shown(img ui.ImageSource) *image.RGBA {
	w, h := ui.ImageSize(img)
	tt := ui.NewTester(func() {
		ui.Image(func() ui.ImageSource { return img }).Style(s.Width(w), s.Height(h))
	}, w, h)
	tt.Frame()
	return tt.Image()
}

// reference is img converted whole to RGBA and then shrunk to w×h, each pixel the
// mean of the pixels it covers, written out as plainly as it goes.
func reference(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	sw, sh := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0, y1 := y*sh/h, max((y+1)*sh/h, y*sh/h+1)
		for x := range w {
			x0, x1 := x*sw/w, max((x+1)*sw/w, x*sw/w+1)
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					for k := range 4 {
						sum[k] += int(rgba.Pix[sy*rgba.Stride+4*sx+k])
					}
				}
			}
			n := (x1 - x0) * (y1 - y0)
			for k := range 4 {
				out.Pix[y*out.Stride+4*x+k] = byte((sum[k] + n/2) / n)
			}
		}
	}
	return out
}

func TestOpenShrinksToTheLimit(t *testing.T) {
	c := window()
	// 9000×4500 is over every limit but none and 8192, and its PNG is small.
	data := encodePNG(t, sweep(9000, 4500))
	for _, side := range []int{2048, 4096, 8192, 0} {
		p, err := Open(c, data, side)
		if err != nil {
			t.Fatal(err)
		}
		w, h := ui.ImageSize(p.Source)
		want := side
		if side == 0 {
			want = 9000
		}
		if int(w) != want || int(h) != want/2 {
			t.Errorf("side %d: %vx%v, want %dx%d", side, w, h, want, want/2)
		}
		if p.Width != 9000 || p.Height != 4500 {
			t.Errorf("side %d: its size is %dx%d, want 9000x4500", side, p.Width, p.Height)
		}
		if p.Shrunk() != (side != 0) {
			t.Errorf("side %d: Shrunk is %v", side, p.Shrunk())
		}
	}
	// One that is under the limit is not shrunk, nor enlarged.
	p, err := Open(c, encodePNG(t, sweep(300, 200)), 4096)
	if err != nil || p.Shrunk() {
		t.Errorf("a small picture: shrunk %v, %v", p != nil && p.Shrunk(), err)
	}
}

func TestShrunkDecodeIsTheWholeDecodeShrunk(t *testing.T) {
	c := window()
	var jpg, gray, jpgGray bytes.Buffer
	if err := jpeg.Encode(&jpg, sweep(517, 331), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	g := image.NewGray(image.Rect(0, 0, 400, 300))
	for i := range g.Pix {
		g.Pix[i] = uint8(i % 251)
	}
	if err := jpeg.Encode(&jpgGray, g, nil); err != nil {
		t.Fatal(err)
	}
	// A palette of 4 colours, which PNG writes at 2 bits a pixel: MyGo does not
	// stream those, and the paletted image goes through the shrinking decode.
	pal := image.NewPaletted(image.Rect(0, 0, 300, 220), color.Palette{color.Black, color.White, color.RGBA{200, 30, 30, 255}, color.RGBA{30, 30, 200, 255}})
	for i := range pal.Pix {
		pal.Pix[i] = uint8((i/7 + i/300) % 4)
	}
	var anim bytes.Buffer
	if err := gif.Encode(&anim, pal, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&gray, g); err != nil {
		t.Fatal(err)
	}
	pal8 := image.NewPaletted(image.Rect(0, 0, 300, 220), color.Palette{})
	for i := range 200 {
		pal8.Palette = append(pal8.Palette, color.RGBA{uint8(i), uint8(i * 3), uint8(255 - i), 255})
	}
	for i := range pal8.Pix {
		pal8.Pix[i] = uint8((i/3 + i/300) % 200)
	}
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"jpeg", jpg.Bytes()},
		{"gray jpeg", jpgGray.Bytes()},
		{"png", encodePNG(t, sweep(640, 410))},
		{"gray png", gray.Bytes()},
		{"palette png", encodePNG(t, pal8)},
		{"2-bit palette png", encodePNG(t, pal)},
		{"gif", anim.Bytes()},
		{"lossy webp", lossyWebP},
		{"lossless webp", losslessWebP},
	} {
		img, _, err := image.Decode(bytes.NewReader(f.data))
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		const side = 100
		p, err := Open(c, f.data, side)
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		w, h := ui.ImageSize(p.Source)
		tw, th := scaledSize(img.Bounds().Dx(), img.Bounds().Dy(), side)
		if int(w) != tw || int(h) != th {
			t.Fatalf("%s: %vx%v, want %dx%d", f.name, w, h, tw, th)
		}
		got, want := shown(p.Source), reference(img, tw, th)
		// No tolerance: each pixel is converted with the arithmetic image/draw uses
		// for the whole picture, and averaged with the same boxes and rounding, so
		// the two agree to the bit; a channel one off is a box or a rounding gone wrong.
		if !bytes.Equal(got.Pix, want.Pix) {
			worst := 0
			for i := range want.Pix {
				worst = max(worst, abs(int(got.Pix[i])-int(want.Pix[i])))
			}
			t.Errorf("%s: a channel is up to %d off the whole decode shrunk", f.name, worst)
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// withOrientation is a JPEG with the EXIF orientation o spliced in after its SOI.
func withOrientation(jpg []byte, o byte) []byte {
	app1 := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0,
		'M', 'M', 0, 0x2a, 0, 0, 0, 8, // the TIFF header, its first directory at 8
		0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, o, 0, 0, // one entry: Orientation, a short, o
		0, 0, 0, 0}
	return append(append(append([]byte{}, jpg[:2]...), app1...), jpg[2:]...)
}

func TestShrunkJPEGIsUpright(t *testing.T) {
	c := window()
	// Four flat quarters, each of a colour of its own, which a JPEG keeps almost as
	// they are: the shrunk picture is compared with what MyGo makes of the same
	// file whole (side 0), which orients as the standard says.
	img := image.NewNRGBA(image.Rect(0, 0, 240, 128))
	for y := range 128 {
		for x := range 240 {
			img.SetNRGBA(x, y, [4]color.NRGBA{{200, 0, 0, 255}, {0, 200, 0, 255}, {0, 0, 200, 255}, {200, 200, 0, 255}}[y/64*2+x/120])
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	c = window()
	for o := byte(2); o <= 8; o++ {
		data := withOrientation(buf.Bytes(), o)
		whole, err := Open(c, data, 0)
		if err != nil {
			t.Fatal(err)
		}
		small, err := Open(c, data, 60)
		if err != nil {
			t.Fatal(err)
		}
		ww, wh := ui.ImageSize(whole.Source)
		sw, sh := ui.ImageSize(small.Source)
		if o >= 5 && (ww != 128 || wh != 240 || small.Width != 128 || small.Height != 240) {
			t.Errorf("orientation %d: sizes %vx%v, %vx%v (original %dx%d), want 128x240", o, ww, wh, sw, sh, small.Width, small.Height)
		}
		// The four quarters of the shrunk one's picture, at their middles, against
		// the whole one's at the same places.
		a, b := shown(whole.Source), shown(small.Source)
		for _, q := range [][2]float32{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}} {
			pa := a.RGBAAt(int(q[0]*float32(ww)), int(q[1]*float32(wh)))
			pb := b.RGBAAt(int(q[0]*float32(sw)), int(q[1]*float32(sh)))
			if abs(int(pa.R)-int(pb.R)) > 8 || abs(int(pa.G)-int(pb.G)) > 8 || abs(int(pa.B)-int(pb.B)) > 8 {
				t.Errorf("orientation %d at %v: shrunk %v, whole %v", o, q, pb, pa)
			}
		}
	}
}

func TestLoadReadsOnce(t *testing.T) {
	c := window()
	data := encodePNG(t, sweep(300, 200))
	var reads atomic.Int32
	// The read takes long enough for every caller to have asked.
	fetch := func(context.Context) ([]byte, error) {
		reads.Add(1)
		time.Sleep(300 * time.Millisecond)
		return data, nil
	}
	var wg sync.WaitGroup
	got := make([]*Picture, 8)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if got[i], err = Load(context.Background(), c, "a.png", 4096, fetch); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := reads.Load(); n != 1 {
		t.Errorf("read %d times", n)
	}
	for i := range got {
		if got[i] != got[0] {
			t.Errorf("caller %d got a picture of its own", i)
		}
	}
}

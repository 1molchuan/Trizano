//go:build !js

package picture

import (
	"bytes"
	"image"
	"image/color"
	"runtime"
	"sync"

	"github.com/egoist/mygo/ui"
)

// shrink decodes a picture of format that is larger than side on a side to a
// bitmap whose long side is side, the way the memory it takes follows the
// bitmap and not the picture: a PNG that MyGo reads row by row shrinks as it
// goes (ui.DecodeBitmapScaled), and any other is decoded into the pixel format
// it has in the file (a JPEG as YCbCr, at 1.5 to 3 bytes a pixel; a palette as
// indices, at 1) and averaged from there into the bitmap, where MyGo would
// first convert the whole picture to RGBA, 4 bytes a pixel, and then shrink it.
// w and h are its size in the file, and o the EXIF orientation of a JPEG, which
// the bitmap shows upright.
func shrink(data []byte, format string, w, h, o, side int) (*ui.Bitmap, error) {
	if format == "png" && streamsPNG(data) {
		return ui.DecodeBitmapScaled(data, side)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// The picture decodes as it lies in the file, and turns once it is small: its
	// boxes are those it would have turned, which only swap their two axes.
	tw, th := scaledSize(w, h, side)
	out := average(img, tw, th)
	if o > 1 {
		out = orient(out, o)
	}
	return ui.NewBitmap(out), nil
}

// streamsPNG tells whether ui.DecodeBitmapScaled shrinks a PNG row by row, as it
// does of those of 8 or 16 bits a sample, or an 8-bit palette, that are not
// interlaced: it leaves the rest to a decode of the whole, which shrink does
// better.
func streamsPNG(data []byte) bool {
	// The signature, then IHDR's length and name, its width and height: depth,
	// colour type, compression, filter and interlace follow.
	if len(data) < 29 {
		return false
	}
	depth, colour, interlace := data[24], data[25], data[28]
	return interlace == 0 && (depth == 8 || depth == 16) && colour != 1 && colour != 5 && colour < 7 && (colour != 3 || depth == 8)
}

// average is img shrunk to w×h, each pixel the mean of the pixels it covers, as
// MyGo shrinks a bitmap: in premultiplied RGBA, a pixel covering the rows and
// columns [i*n/m, (i+1)*n/m) of the n it comes from, rounded. It reads img a row
// at a time, a band of the rows it makes in each of as many goroutines as there
// are processors, and holds a row of the picture and a row of sums for each.
func average(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	row := rowOf(img)
	x0, x1 := make([]int, w), make([]int, w)
	for x := range w {
		x0[x] = x * sw / w
		x1[x] = max((x+1)*sw/w, x0[x]+1)
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	bands := min(runtime.GOMAXPROCS(0), h)
	var wg sync.WaitGroup
	for k := range bands {
		wg.Add(1)
		go func() {
			defer wg.Done()
			line := make([]byte, 4*sw)
			sums := make([]uint32, 4*w)
			for dy := k * h / bands; dy < (k+1)*h/bands; dy++ {
				y0 := dy * sh / h
				y1 := max((dy+1)*sh/h, y0+1)
				clear(sums)
				for y := y0; y < y1; y++ {
					row(b.Min.Y+y, b.Min.X, line)
					for dx := range w {
						var r, g, bl, a uint32
						for px := line[4*x0[dx] : 4*x1[dx]]; len(px) >= 4; px = px[4:] {
							r += uint32(px[0])
							g += uint32(px[1])
							bl += uint32(px[2])
							a += uint32(px[3])
						}
						s := sums[4*dx : 4*dx+4 : 4*dx+4]
						s[0] += r
						s[1] += g
						s[2] += bl
						s[3] += a
					}
				}
				dst := out.Pix[dy*out.Stride:]
				for dx := range w {
					n := uint32(x1[dx]-x0[dx]) * uint32(y1-y0)
					for c := range 4 {
						dst[4*dx+c] = byte((sums[4*dx+c] + n/2) / n)
					}
				}
			}
		}()
	}
	wg.Wait()
	return out
}

// rowOf returns what writes the premultiplied RGBA of the row y of img, from
// its column x0, into a line, reading the pixel format img is in as it is.
func rowOf(img image.Image) func(y, x0 int, line []byte) {
	switch m := img.(type) {
	case *image.YCbCr:
		// A chroma sample covers 2 or 4 pixels of a row, or 1.
		shift := 0
		switch m.SubsampleRatio {
		case image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio422:
			shift = 1
		case image.YCbCrSubsampleRatio410, image.YCbCrSubsampleRatio411:
			shift = 2
		}
		return func(y, x0 int, line []byte) {
			luma, chroma := m.Y[m.YOffset(x0, y):], m.COffset(x0, y)
			for i := range len(line) / 4 {
				c := chroma + i>>shift
				line[4*i], line[4*i+1], line[4*i+2] = color.YCbCrToRGB(luma[i], m.Cb[c], m.Cr[c])
				line[4*i+3] = 255
			}
		}
	case *image.NRGBA:
		return func(y, x0 int, line []byte) {
			src := m.Pix[m.PixOffset(x0, y):]
			for i := 0; i < len(line); i += 4 {
				// As image/draw converts it, which is what MyGo does of a whole picture.
				a := uint32(src[i+3]) * 0x101
				line[i] = uint8(uint32(src[i]) * a / 0xff >> 8)
				line[i+1] = uint8(uint32(src[i+1]) * a / 0xff >> 8)
				line[i+2] = uint8(uint32(src[i+2]) * a / 0xff >> 8)
				line[i+3] = uint8(a >> 8)
			}
		}
	case *image.RGBA:
		return func(y, x0 int, line []byte) { copy(line, m.Pix[m.PixOffset(x0, y):]) }
	case *image.Gray:
		return func(y, x0 int, line []byte) {
			src := m.Pix[m.PixOffset(x0, y):]
			for i := range len(line) / 4 {
				line[4*i], line[4*i+1], line[4*i+2], line[4*i+3] = src[i], src[i], src[i], 255
			}
		}
	case *image.Paletted:
		var colours [256][4]byte
		for i, c := range m.Palette {
			r, g, b, a := c.RGBA()
			colours[i] = [4]byte{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
		}
		return func(y, x0 int, line []byte) {
			src := m.Pix[m.PixOffset(x0, y):]
			for i := range len(line) / 4 {
				copy(line[4*i:], colours[src[i]][:])
			}
		}
	}
	// What image/png makes of 16 bits a sample, and what a decoder of its own
	// makes: through the colour model, at the cost of a value for each pixel.
	return func(y, x0 int, line []byte) {
		for i := range len(line) / 4 {
			r, g, b, a := img.At(x0+i, y).RGBA()
			line[4*i], line[4*i+1], line[4*i+2], line[4*i+3] = uint8(r>>8), uint8(g>>8), uint8(b>>8), uint8(a>>8)
		}
	}
}

// orient turns and flips img as the EXIF orientation o (2 to 8) says it is to show.
func orient(img *image.RGBA, o int) *image.RGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(out.Pix[y*out.Stride+4*x:], img.Pix[sy*img.Stride+4*sx:sy*img.Stride+4*sx+4])
		}
	}
	return out
}

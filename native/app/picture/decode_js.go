package picture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"syscall/js"

	"github.com/egoist/mygo/ui"
)

func decodeBitmap(data []byte) (ui.ImageSource, error) {
	if isWebP(data) {
		bm, err := browserDecode(data, "image/webp", 0, 0)
		if err != nil {
			return nil, err
		}
		return bm, nil
	}
	return ui.DecodeBitmap(data)
}

// isWebP tells a WebP: RIFF, a size, then WEBP.
func isWebP(data []byte) bool {
	return len(data) > 30 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP"))
}

// webpSize is the size of a WebP, read from its header, in the three forms it
// has: lossy (VP8), lossless (VP8L) and extended (VP8X).
func webpSize(data []byte) (w, h int) {
	switch string(data[12:16]) {
	case "VP8 ":
		return int(binary.LittleEndian.Uint16(data[26:]) & 0x3fff), int(binary.LittleEndian.Uint16(data[28:]) & 0x3fff)
	case "VP8L":
		bits := binary.LittleEndian.Uint32(data[21:])
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1
	}
	return int(binary.LittleEndian.Uint32(data[24:])&0xffffff) + 1, int(binary.LittleEndian.Uint32(data[27:])&0xffffff) + 1
}

// decode decodes a bitmap, no larger than side on a side where side is not 0,
// and returns its size in its file, upright. A picture over the limit is not
// decoded in Go, whose memory the page never gives back, nor whole in the
// browser: the browser decodes and shrinks it to the size wanted.
func decode(data []byte, side int) (*ui.Bitmap, int, int, error) {
	var w, h int
	mime := "image/webp"
	if isWebP(data) {
		w, h = webpSize(data)
	} else {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, 0, 0, err
		}
		w, h, mime = cfg.Width, cfg.Height, "image/"+format
		if format == "jpeg" && exifOrientation(data) >= 5 {
			w, h = h, w
		}
	}
	if side != 0 && max(w, h) > side {
		tw, th := scaledSize(w, h, side)
		bm, err := browserDecode(data, mime, tw, th)
		return bm, w, h, err
	}
	var bm *ui.Bitmap
	var err error
	if mime == "image/webp" {
		bm, err = browserDecode(data, mime, 0, 0)
	} else {
		bm, err = ui.DecodeBitmap(data)
	}
	return bm, w, h, err
}

// browserDecode has the browser decode an image, upright as its EXIF data says,
// and shrink it to w×h unless they are 0, which it draws on a canvas to read
// its pixels, as the page's own image tags would show it.
func browserDecode(data []byte, mime string, w, h int) (*ui.Bitmap, error) {
	bytesJS := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytesJS, data)
	options := js.Global().Get("Object").New()
	options.Set("type", mime)
	blob := js.Global().Get("Blob").New([]any{bytesJS}, options)
	into := js.Global().Get("Object").New()
	into.Set("imageOrientation", "from-image")
	if w != 0 {
		into.Set("resizeWidth", w)
		into.Set("resizeHeight", h)
		into.Set("resizeQuality", "high")
	}
	decoded, err := await(js.Global().Call("createImageBitmap", blob, into))
	if err != nil {
		return nil, err
	}
	defer decoded.Call("close")
	w, h = decoded.Get("width").Int(), decoded.Get("height").Int()
	ctx := js.Global().Get("OffscreenCanvas").New(w, h).Call("getContext", "2d")
	ctx.Call("drawImage", decoded, 0, 0)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	js.CopyBytesToGo(img.Pix, ctx.Call("getImageData", 0, 0, w, h).Get("data"))
	return ui.NewBitmap(img), nil
}

// await waits for a promise, off the main thread.
func await(p js.Value) (js.Value, error) {
	ch := make(chan func() (js.Value, error), 1)
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { ch <- func() (js.Value, error) { return a[0], nil }; return nil })
	fail := js.FuncOf(func(_ js.Value, a []js.Value) any {
		ch <- func() (js.Value, error) { return js.Undefined(), errors.New(a[0].Call("toString").String()) }
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	p.Call("then", ok, fail)
	return (<-ch)()
}

package picture

import (
	"bytes"
	"errors"
	"image"
	"syscall/js"

	"github.com/egoist/mygo/ui"
)

func decodeBitmap(data []byte) (ui.ImageSource, error) {
	// RIFF, a size, then WEBP.
	if len(data) > 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return browserDecode(data, "image/webp")
	}
	return ui.DecodeBitmap(data)
}

// browserDecode has the browser decode an image, which it draws on a canvas
// to read its pixels, as the page's own image tags would show it.
func browserDecode(data []byte, mime string) (ui.ImageSource, error) {
	bytesJS := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytesJS, data)
	options := js.Global().Get("Object").New()
	options.Set("type", mime)
	blob := js.Global().Get("Blob").New([]any{bytesJS}, options)
	decoded, err := await(js.Global().Call("createImageBitmap", blob))
	if err != nil {
		return nil, err
	}
	defer decoded.Call("close")
	w, h := decoded.Get("width").Int(), decoded.Get("height").Int()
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

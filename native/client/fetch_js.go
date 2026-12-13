package client

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"syscall/js"
)

// Plain sends requests that carry nothing of this device, to pages of the web.
var Plain Doer = Fetch{}

// Fetch sends requests with the browser's fetch, which signs them in with the
// page's own cookies for the page's origin, and streams the responses.
type Fetch struct{}

// Do sends req, its body read whole first as fetch takes no streamed one.
// The response's body streams; cancelling req's context aborts the fetch,
// which fails a read in progress with the context's error.
func (Fetch) Do(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	abort := js.Global().Get("AbortController").New()
	headers := js.Global().Get("Headers").New()
	for key, values := range req.Header {
		for _, v := range values {
			headers.Call("append", key, v)
		}
	}
	opt := js.Global().Get("Object").New()
	opt.Set("method", req.Method)
	opt.Set("headers", headers)
	opt.Set("signal", abort.Get("signal"))
	if req.Body != nil {
		body, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
		if len(body) > 0 {
			buf := js.Global().Get("Uint8Array").New(len(body))
			js.CopyBytesToJS(buf, body)
			opt.Set("body", buf)
		}
	}
	stop := context.AfterFunc(ctx, func() { abort.Call("abort") })
	res, err := settle(ctx, js.Global().Call("fetch", req.URL.String(), opt))
	if err != nil {
		stop()
		return nil, err
	}
	header := http.Header{}
	each := js.FuncOf(func(_ js.Value, args []js.Value) any {
		header.Add(args[1].String(), args[0].String())
		return nil
	})
	res.Get("headers").Call("forEach", each)
	each.Release()
	status := res.Get("status").Int()
	out := &http.Response{
		Status:        strconv.Itoa(status) + " " + res.Get("statusText").String(),
		StatusCode:    status,
		Header:        header,
		ContentLength: -1,
		Body:          http.NoBody,
		Request:       req,
	}
	if n, err := strconv.ParseInt(header.Get("Content-Length"), 10, 64); err == nil {
		out.ContentLength = n
	}
	// The browser has decoded the body, whatever its Content-Encoding said.
	if header.Get("Content-Encoding") != "" {
		header.Del("Content-Encoding")
		header.Del("Content-Length")
		out.ContentLength, out.Uncompressed = -1, true
	}
	if b := res.Get("body"); !b.IsNull() {
		out.Body = &body{ctx: ctx, reader: b.Call("getReader"), stop: stop}
	} else {
		stop()
	}
	return out, nil
}

// body is a response's body: the reader of its ReadableStream.
type body struct {
	ctx     context.Context
	reader  js.Value
	stop    func() bool
	pending []byte
	err     error
}

func (b *body) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if len(b.pending) == 0 {
		chunk, err := settle(b.ctx, b.reader.Call("read"))
		if err == nil && chunk.Get("done").Bool() {
			err = io.EOF
		}
		if err != nil {
			b.stop()
			b.err = err
			return 0, err
		}
		value := chunk.Get("value")
		b.pending = make([]byte, value.Get("byteLength").Int())
		js.CopyBytesToGo(b.pending, value)
	}
	n := copy(p, b.pending)
	b.pending = b.pending[n:]
	return n, nil
}

// Close ends the stream, which ends a read in progress with EOF.
func (b *body) Close() error {
	b.stop()
	b.reader.Call("cancel")
	if b.err == nil {
		b.err = http.ErrBodyReadAfterClose
	}
	return nil
}

// settle is await with the error of ctx, when it is done, in place of the
// rejection its abort caused.
func settle(ctx context.Context, promise js.Value) (js.Value, error) {
	value, err := await(promise)
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	return value, err
}

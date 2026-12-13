package webui

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// TestNative serves the native client's browser build as make build lays it
// out: its page at /native/, and its WebAssembly in brotli to a client taking
// it, gzipped to one taking gzip and as it is to one that does not.
func TestNative(t *testing.T) {
	wasm := []byte("\x00asm program")
	var zipped bytes.Buffer
	z := gzip.NewWriter(&zipped)
	z.Write(wasm)
	z.Close()
	brotli := []byte("brotli of the program")
	dist = fstest.MapFS{
		"index.html":          {Data: []byte("web")},
		"native/index.html":   {Data: []byte("native")},
		"native/app.wasm.gz":  {Data: zipped.Bytes()},
		"native/app.wasm.br":  {Data: brotli},
		"native/wasm_exec.js": {Data: []byte("go")},
	}
	t.Cleanup(func() { dist = nil })
	srv := httptest.NewServer(Handler())
	t.Cleanup(srv.Close)
	get := func(path, encoding string) (*http.Response, []byte) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		// Set by hand, the header keeps the transport from unzipping the body.
		req.Header.Set("Accept-Encoding", encoding)
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res, body
	}

	if _, body := get("/native/", ""); string(body) != "native" {
		t.Errorf("/native/ served %q", body)
	}
	res, body := get("/native/app.wasm", "gzip, deflate, br")
	if !bytes.Equal(body, brotli) || res.Header.Get("Content-Encoding") != "br" ||
		res.Header.Get("Content-Type") != "application/wasm" || res.Header.Get("Vary") != "Accept-Encoding" || res.Header.Get("ETag") == "" {
		t.Errorf("br: %d bytes, headers %v", len(body), res.Header)
	}
	brTag := res.Header.Get("ETag")
	res, body = get("/native/app.wasm", "gzip, deflate")
	if !bytes.Equal(body, zipped.Bytes()) || res.Header.Get("Content-Encoding") != "gzip" || res.Header.Get("ETag") == brTag {
		t.Errorf("gzip: %d bytes, headers %v", len(body), res.Header)
	}
	res, body = get("/native/app.wasm", "identity")
	if !bytes.Equal(body, wasm) || res.Header.Get("Content-Encoding") != "" || res.Header.Get("Content-Type") != "application/wasm" {
		t.Errorf("identity: %q, headers %v", body, res.Header)
	}
}

//go:build !js

package main

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/docx"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

type localDocxDoer struct{ data []byte }

func (d localDocxDoer) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Status:        http.StatusText(http.StatusOK),
		ContentLength: int64(len(d.data)),
		Header:        http.Header{"Content-Length": {strconv.Itoa(len(d.data))}},
		Body:          io.NopCloser(bytes.NewReader(d.data)),
		Request:       req,
	}, nil
}

type localDocxActions struct {
	state.Actions
	hub *state.HubClients
}

func (a localDocxActions) Hub() *state.HubClients { return a.hub }

func docxPage(m *state.App, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read docx %s: %v", path, err)
	}
	base := fixture.NewInstant(m)
	h := *base.Hub()
	h.HTTP = localDocxDoer{data: data}
	act := localDocxActions{Actions: base, hub: &h}

	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		docx.View(act, docx.Options{
			Src:           func() string { return "/shot/local.docx" },
			Version:       func() int { return 1 },
			Title:         filepath.Base(path),
			FallbackLabel: "用本机默认程序打开",
			Fallback:      func() {},
		})
	})
	overlay.Root()
	toast.Viewport()
	toast.Host()
}

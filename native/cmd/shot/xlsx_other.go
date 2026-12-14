//go:build !js

package main

import (
	"bytes"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/1molchuan/trizano/native/app/xlsx"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	"github.com/egoist/mygo/ui"
)

var xlsxPath = flag.String("xlsx", "", "a local workbook to preview")

func hasXLSXShot() bool { return *xlsxPath != "" }

type workbookActions struct {
	state.Actions
	hub *state.HubClients
}

func (a workbookActions) Hub() *state.HubClients { return a.hub }

type workbookHTTP struct{ data []byte }

func (h workbookHTTP) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, ContentLength: int64(len(h.data)), Body: io.NopCloser(bytes.NewReader(h.data)), Header: http.Header{}, Request: req}, nil
}
func xlsxShot(m *state.App) bool {
	if !hasXLSXShot() {
		return false
	}
	data, err := os.ReadFile(*xlsxPath)
	if err != nil {
		panic(err)
	}
	act := fixture.NewInstant(m)
	hub := *act.Hub()
	hub.HTTP = workbookHTTP{data}
	xlsx.View(workbookActions{act, &hub}, xlsx.Options{Src: func() string { return "http://fixture/workbook.xlsx" }, Version: func() int { return 0 }, Title: filepath.Base(*xlsxPath), FallbackLabel: "用本机默认程序打开", Fallback: func() {}})
	return true
}
func waitXLSXShot(tt *ui.Tester) {
	if !hasXLSXShot() {
		return
	}
	deadline := time.Now().Add(60 * time.Second)
	for tt.HasText("正在打开…") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if tt.HasText("正在打开…") {
		panic("spreadsheet preview timed out")
	}
}

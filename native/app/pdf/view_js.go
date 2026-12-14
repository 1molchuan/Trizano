//go:build js

package pdf

import (
	"syscall/js"

	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/state"
)

// View keeps the browser build's native PDF iframe behavior without pulling
// PDFium or wazero into the wasm bundle.
func View(_ state.Actions, opts Options) {
	if js.Global().Get("navigator").Get("pdfViewerEnabled").Truthy() && opts.BrowserEmbed != nil {
		opts.BrowserEmbed(opts.Src, opts.Title)
		return
	}
	panes.Empty(nil, "无法预览此文件。", opts.FallbackLabel, opts.Fallback)
}

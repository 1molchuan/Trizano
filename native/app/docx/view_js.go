//go:build js

package docx

import (
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/state"
)

// View keeps the browser build's embedded docx.html iframe behavior without
// pulling the Go OOXML parser or native renderer into the wasm bundle.
func View(_ state.Actions, opts Options) {
	if opts.BrowserEmbed != nil {
		opts.BrowserEmbed(opts.Src, opts.Title)
		return
	}
	panes.Empty(nil, "无法预览此文件。", opts.FallbackLabel, opts.Fallback)
}

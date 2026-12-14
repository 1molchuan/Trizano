//go:build js

package xlsx

import (
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/state"
)

func View(_ state.Actions, opts Options) {
	panes.Empty(nil, "无法预览此文件。", opts.FallbackLabel, opts.Fallback)
}

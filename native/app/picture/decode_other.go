//go:build !js

package picture

import (
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp" // ui.DecodeBitmap decodes what package image has registered
)

func decodeBitmap(data []byte) (ui.ImageSource, error) { return ui.DecodeBitmap(data) }

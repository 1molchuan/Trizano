//go:build !js

package composer

import "github.com/egoist/mygo/ui"

// listenPaste does nothing on desktops: their clipboards give images and
// files to the composer's paste.
func listenPaste(*ui.Context, func() bool, func([]file)) {}

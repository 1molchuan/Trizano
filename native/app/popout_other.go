//go:build !js

package app

import "github.com/egoist/mygo/ui"

// popup is a program without a shell (the prototype) has no window to make.
func popup(c *ui.Context, _, _ string) { migrating(c) }

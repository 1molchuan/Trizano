//go:build js

package main

import (
	"github.com/1molchuan/trizano/native/state"
	"github.com/egoist/mygo/ui"
)

func hasXLSXShot() bool        { return false }
func xlsxShot(*state.App) bool { return false }
func waitXLSXShot(*ui.Tester)  {}

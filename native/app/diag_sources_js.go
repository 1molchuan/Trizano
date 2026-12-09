//go:build js

package app

import (
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/state"
)

// reportOpen has no report to tell in a browser.
func reportOpen(*state.App, *nav.Nav) {}

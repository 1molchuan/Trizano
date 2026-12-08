//go:build !js || fixture

package main

import (
	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// showFixture shows the built-in sample data in place of a hub when the
// command line (--fixture) or, in a browser, the page (?fixture) asks for it,
// and reports whether it did. A browser build leaves the sample data out
// unless built with the fixture tag.
func showFixture(m *state.App) bool {
	if !useFixture() {
		return false
	}
	app.View(m, fixture.New(m))
	return true
}

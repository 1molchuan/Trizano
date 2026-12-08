//go:build js && !fixture

package main

import "github.com/1molchuan/trizano/native/state"

// showFixture is the browser build without the sample data, which would
// weigh the page down for a switch only developers use.
func showFixture(*state.App) bool { return false }

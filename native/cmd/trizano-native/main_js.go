package main

import (
	"net/url"
	"syscall/js"
)

// useFixture reports whether the page asks for the built-in sample data
// (?fixture) instead of a hub.
func useFixture() bool {
	q, _ := url.ParseQuery(js.Global().Get("location").Get("search").String()[min(1, js.Global().Get("location").Get("search").Length()):])
	return q.Has("fixture")
}

func subcommand() bool { return false }

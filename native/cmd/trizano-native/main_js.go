package main

import (
	"net/url"
	"strings"
	"syscall/js"
)

// useFixture reports whether the page asks for the built-in sample data
// (?fixture) instead of a hub.
func useFixture() bool {
	q, _ := url.ParseQuery(strings.TrimPrefix(js.Global().Get("location").Get("search").String(), "?"))
	return q.Has("fixture")
}

func subcommand() bool { return false }

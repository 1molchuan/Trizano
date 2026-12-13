//go:build !js

package notices

// InBrowser is whether this is the browser build, the one that shows Banner;
// the desktop app changes entries itself.
const InBrowser = false

// Origin is the origin of the page, which only a browser has.
func Origin() string { return "" }

//go:build !js

package embed

import "github.com/egoist/mygo"

// NewWebView makes a web view for the window the program shows, which a
// pane of embedded pages puts in its place: the files pane's PDF viewer and
// Word page, the browser pane's forwarded page. The program sets it once
// the window exists; without it, as in tests, those panes tell they cannot
// show. The web view's pages come from the program's own scheme, Scheme,
// which serves its embedded pages and, for the hub's /nodes/, signs the
// requests in as the device (K2 findings §1). A web view costs a process of
// the system's engine, so a pane makes one only for these, as it is shown,
// and destroys it as it goes.
var NewWebView func() (*mygo.WebView, error)

// Scheme is the address the program's pages are served at.
const Scheme = "tzn://localhost"

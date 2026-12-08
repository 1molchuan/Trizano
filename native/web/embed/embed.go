// Package webembed holds the pages the client shows in frames: the desktop
// program serves them from its own scheme (cmd/trizano-native), and the hub
// beside the browser build (web/build.sh puts them in dist/embed). The
// libraries in vendor/ are copied from the web client's node_modules by
// web/build.sh.
package webembed

import "embed"

// Files are the pages: docx.html, which shows a Word document the node
// serves, and the libraries it loads, and forward.html, which shows a
// forwarded port of a node in the browser pane (the desktop's alone).
//
//go:embed docx.html forward.html all:vendor
var Files embed.FS

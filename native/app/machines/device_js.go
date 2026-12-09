package machines

import (
	"net/url"

	"github.com/1molchuan/trizano/native/app/icon"
)

// This device as the canvas shows it in a browser.
var deviceIcon = icon.Globe

func deviceTitle() string { return "此浏览器" }

func deviceKind() string { return "浏览器" }

func routeVia(u *url.URL) string { return routeLabel(u) }

package keys

import (
	"strings"
	"syscall/js"
)

// macBrowser is a browser on a Mac, as MyGo's browser backend tells one
// (navigator.platform), which sends Command as Control and Control as Super.
var macBrowser = strings.HasPrefix(js.Global().Get("navigator").Get("platform").String(), "Mac")

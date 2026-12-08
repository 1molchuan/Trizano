package notices

import "syscall/js"

// InBrowser is whether this is the browser build, the one that shows Banner.
const InBrowser = true

// Origin is the origin of the page: this entry's.
func Origin() string { return js.Global().Get("location").Get("origin").String() }

package machines

import "github.com/1molchuan/trizano/native/app/icon"

// This device as the canvas shows it in a browser.
var deviceIcon = icon.Globe

const deviceTitle = "此浏览器"

func deviceKind() string { return "浏览器" }

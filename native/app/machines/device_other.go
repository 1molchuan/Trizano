//go:build !js

package machines

import (
	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/app/icon"
)

// This device as the canvas shows it on a desktop: the app's window, named
// as desktopDeviceTitle names it until the hub says how it is named.
var deviceIcon = icon.AppWindow

const deviceTitle = "当前桌面设备"

func deviceKind() string { return "桌面端 " + mygo.App.Version() }

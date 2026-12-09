//go:build !js

package machines

import (
	"net/url"

	"github.com/egoist/mygo"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/shell"
)

// This device as the canvas shows it on a desktop: the app's window, named
// as the desktop shell names it (desktopDeviceTitle) until the hub says how
// it is named.
var deviceIcon = icon.AppWindow

func deviceTitle() string {
	if shell.Current == nil {
		return "当前桌面设备"
	}
	return shell.Current.State().DeviceTitle
}

func deviceKind() string {
	if shell.Current == nil {
		return "桌面端 " + mygo.App.Version()
	}
	return "桌面端 " + shell.Current.State().Version
}

// routeVia is how this device reaches the hub at u: the app's own endpoint
// is on this machine whatever its address.
func routeVia(u *url.URL) string {
	if shell.Current != nil && shell.Current.State().Mode == shell.Standalone {
		return "本机"
	}
	return routeLabel(u)
}

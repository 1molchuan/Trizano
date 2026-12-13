//go:build !js

package settingsui

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/notify"
)

// desktop is true off a browser: the system's notifications, which it
// shows without asking first, as package notify's.
const desktop = true

func secure() bool { return true }

// permission is the system's, which asks the person to allow notifications
// as the setting is chosen.
func permission() string { return notify.SystemPermission() }

func requestPermission(c *ui.Context, done func(string)) {
	notify.RequestSystemPermission(func(got string) { c.Post(func() { done(got) }) })
}

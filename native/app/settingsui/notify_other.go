//go:build !js

package settingsui

import "github.com/egoist/mygo/ui"

// desktop is true off a browser: the system's notifications, which it
// shows without asking first, as package notify's.
const desktop = true

func secure() bool { return true }

func permission() string { return "granted" }

func requestPermission(_ *ui.Context, done func(string)) { done("granted") }

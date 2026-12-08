//go:build !js

package theme

import (
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// buttons is the window whose controls follow the appearance, and whether the
// appearance is dark.
var buttons struct {
	sync.Mutex
	w    *mygo.Window
	dark bool
}

// BindWindowButtons keeps the window controls of w, a window with a hidden
// title bar, light or dark as its appearance is (useSettingsEffects'
// desktopSetWindowTheme). MyGo draws them on Windows only; elsewhere they
// follow the system. Call it with the window mygo.NewWindow made.
func BindWindowButtons(w *mygo.Window) {
	buttons.Lock()
	defer buttons.Unlock()
	buttons.w = w
	setButtons()
}

func bindWindowButtons(dark ui.Reader[bool]) {
	ui.Watch(dark.Get, func(d, _ bool) {
		buttons.Lock()
		defer buttons.Unlock()
		buttons.dark = d
		setButtons()
	})
}

// setButtons draws the controls for the appearance; buttons is held.
func setButtons() {
	if buttons.w == nil {
		return
	}
	if buttons.dark {
		buttons.w.SetWindowButtonsTheme(mygo.ThemeDark)
	} else {
		buttons.w.SetWindowButtonsTheme(mygo.ThemeLight)
	}
}

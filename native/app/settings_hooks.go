package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/settingsui"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// settingsHooks are what the settings ask of the parts of the client still
// to come: the composer's pickers, the IDE's settings.json, and the sound
// and the system notification of the notifications' test.
func settingsHooks(c *ui.Context) settingsui.Hooks {
	return settingsui.Hooks{
		Pickers: func(*state.Node, func() *settings.NewSessionPrefs, func(*settings.NewSessionPrefs)) {
			ui.Button("选择智能体与模型").Style(theme.Ghost, theme.ButtonXS).OnClick(func() { migrating(c) })
		},
		OpenSettingsJSON: func() { migrating(c) },
		Beep:             func() { notify.PlaySound(notify.Completed) },
		Notify:           func(title, body string, fail func(error)) { notify.Show(c, title, body, fail) },
	}
}

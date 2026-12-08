package notify

import "github.com/egoist/mygo/ui"

// PlaySound beeps for a kind of notice, as a notice of it does: the
// settings' test of the session notifications.
func PlaySound(kind Kind) { playSound(kind) }

// Show shows a system notification, whose failure goes to fail: the
// settings' test of the session notifications.
func Show(c *ui.Context, title, body string, fail func(error)) {
	newEnv(c).notify("trizano-test", title, body, func() {}, fail)
}

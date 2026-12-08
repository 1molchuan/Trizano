//go:build !js

package notify

import (
	"errors"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// SystemSupported reports whether this device can show system
// notifications: a desktop always can, as the web's supportsSystemNotifications
// says of the desktop client.
func SystemSupported() bool { return true }

// focused says the window is the one in front.
func focused(c *ui.Context) bool { return c.WindowActive().Peek() }

func platformEnv(c *ui.Context) env {
	// denied is that macOS refused a notification; it asks on the first.
	// The query it has for it is not used (differences list): a refusal is
	// learned from the notification that met it.
	var denied atomic.Bool
	return env{
		permission: func() string {
			if denied.Load() {
				return "denied"
			}
			return "granted"
		},
		notify: func(id, title, body string, click func(), fail func(error)) func() {
			// Silent: the sound is the app's own beep, which the mode may ask
			// for with or without the notification.
			n := mygo.NewNotification(mygo.NotificationOptions{ID: id, Title: title, Body: body, Silent: true})
			n.OnClick(func() {
				c.Post(func() {
					if ws := mygo.Windows(); len(ws) > 0 {
						ws[0].Show()
					}
					click()
				})
			})
			// Show waits for the system to take it, or for the person to answer
			// the permission question.
			go func() {
				err := n.Show()
				switch {
				case errors.Is(err, mygo.ErrNotificationsDenied):
					denied.Store(true)
				case err != nil:
					c.Post(func() { fail(err) })
				}
			}()
			return n.Close
		},
		setCount: func(n int) {
			// Views driven by a tester run with no application: its Dock waits
			// for a main loop that is not there.
			if mygo.App.IsReady() {
				mygo.App.SetBadgeCount(n)
			}
		},
		sound: playSound,
	}
}

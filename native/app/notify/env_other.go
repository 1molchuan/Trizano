//go:build !js

package notify

import (
	"errors"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// SystemPermission is what the system says of the notifications this program
// may show, "granted", "denied" or "default" (it has not been asked), and
// RequestSystemPermission asks it, without waiting for the answer, which
// done gets from any goroutine. A program whose system keeps the permission,
// as macOS, sets them from outside: the other systems ask nothing.
var (
	SystemPermission        = func() string { return "granted" }
	RequestSystemPermission = func(done func(permission string)) { done("granted") }
)

// SystemSupported reports whether this device can show system
// notifications: a desktop always can, as the web's supportsSystemNotifications
// says of the desktop client.
func SystemSupported() bool { return true }

// focused says the window is the one in front.
func focused(c *ui.Context) bool { return c.WindowActive().Peek() }

func platformEnv(c *ui.Context) env {
	// denied is that the system refused a notification, which is learned
	// from the notification that met it where it cannot be asked first. A
	// permission not asked for yet is granted: the first notification asks.
	var denied atomic.Bool
	return env{
		permission: func() string {
			if denied.Load() || SystemPermission() == "denied" {
				return "denied"
			}
			return "granted"
		},
		request: RequestSystemPermission,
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

package settingsui

import (
	"syscall/js"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/notify"
)

// desktop is false in a browser, whose notifications the page asks for
// and whose words the row says.
const desktop = false

// secure reports whether the page may have system notifications at all:
// a secure context.
func secure() bool { return js.Global().Get("isSecureContext").Bool() }

// permission is the browser's, "denied" where it has no notifications
// (webNotificationPermission).
func permission() string {
	if !notify.SystemSupported() {
		return "denied"
	}
	return js.Global().Get("Notification").Get("permission").String()
}

// requestPermission asks the person, and calls done with the answer on
// the main thread.
func requestPermission(c *ui.Context, done func(string)) {
	var then js.Func
	then = js.FuncOf(func(_ js.Value, args []js.Value) any {
		then.Release()
		answer := args[0].String()
		c.Post(func() { done(answer) })
		return nil
	})
	js.Global().Get("Notification").Call("requestPermission").Call("then", then)
}

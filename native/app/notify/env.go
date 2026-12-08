package notify

import "github.com/egoist/mygo/ui"

// env is what reaches outside the window: the system's notifications, the
// count on the app's icon or the page's title, and the speaker. Each
// platform makes its own; tests make theirs.
type env struct {
	// permission is the system's: "granted", "denied" or "default". A
	// desktop has no question to ask, so it is granted until the system
	// refuses a notification.
	permission func() string
	// request asks the person for the permission, and calls done with the
	// answer on the main thread. Only a browser asks.
	request func(done func(permission string))
	// notify shows a system notification of the id, which replaces one shown
	// under it, and returns what removes it. click runs on the main thread
	// with the window in front; fail gets what stopped it from showing.
	notify func(id, title, body string, click func(), fail func(error)) (remove func())
	// setCount shows how many sessions wait: the page's title "(N) Trizano",
	// the app icon's badge.
	setCount func(n int)
	sound    func(Kind)
}

// newEnv makes the window's; tests replace it.
var newEnv = func(c *ui.Context) env { return platformEnv(c) }

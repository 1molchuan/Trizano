package notify

import (
	"log"
	"strconv"
	"syscall/js"

	"github.com/egoist/mygo/ui"
)

// title is the page's, as the web's TITLE.
const title = "Trizano"

// SystemSupported reports whether this page can show system notifications:
// in a secure context that has the Notification API, as the web's
// supportsSystemNotifications.
func SystemSupported() bool {
	g := js.Global()
	return g.Get("isSecureContext").Bool() && !g.Get("Notification").IsUndefined()
}

func permission() string {
	if !SystemSupported() {
		return "denied"
	}
	return js.Global().Get("Notification").Get("permission").String()
}

// construct makes the web's notification: its tag is the session's, and its
// icon the page's. A browser that refuses the constructor throws.
func construct(text, body, tag string) (n js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = r.(error)
		}
	}()
	return js.Global().Get("Notification").New(text, map[string]any{"body": body, "tag": tag, "icon": "/favicon.svg"}), nil
}

// focused says the page has the focus, as the web's document.hasFocus:
// MyGo's window counts as active only once its canvas was pressed, which a
// page just opened was not.
func focused(*ui.Context) bool { return js.Global().Get("document").Call("hasFocus").Bool() }

func platformEnv(c *ui.Context) env {
	g := js.Global()
	return env{
		permission: permission,
		request: func(done func(string)) {
			var then js.Func
			then = js.FuncOf(func(_ js.Value, args []js.Value) any {
				then.Release()
				answer := args[0].String()
				c.Post(func() { done(answer) })
				return nil
			})
			g.Get("Notification").Call("requestPermission").Call("then", then)
		},
		notify: func(id, text, body string, click func(), fail func(error)) func() {
			n, err := construct(text, body, id)
			if err != nil {
				// As the web does: some browsers refuse the constructor (Chrome on
				// Android wants a service worker), which is no reason to stop.
				log.Printf("browser notification failed: %v", err)
				return func() {}
			}
			var onclick, onclose js.Func
			onclick = js.FuncOf(func(js.Value, []js.Value) any {
				g.Call("focus")
				c.Post(click)
				n.Call("close")
				return nil
			})
			onclose = js.FuncOf(func(js.Value, []js.Value) any {
				onclick.Release()
				onclose.Release()
				return nil
			})
			n.Set("onclick", onclick)
			n.Set("onclose", onclose)
			return func() { n.Call("close") }
		},
		setCount: func(n int) {
			t := title
			if n > 0 {
				t = "(" + strconv.Itoa(n) + ") " + title
			}
			g.Get("document").Set("title", t)
		},
		sound: playSound,
	}
}

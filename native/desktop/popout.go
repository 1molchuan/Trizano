//go:build !js

package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/terminal"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// popup is a window a terminal was shown in.
type popup interface {
	// Raise brings it to the front.
	Raise()
	Close()
}

// popouts are the windows terminals were popped out to, one for each. All of
// its calls are made on the main thread.
type popouts struct {
	// open makes the window of a terminal; closed is called as it is gone.
	open func(node, terminal string, closed func()) popup
	wins map[[2]string]popup
}

// Show makes the terminal's window, or brings the one it has to the front.
func (p *popouts) Show(node, terminal string) {
	key := [2]string{node, terminal}
	if w, ok := p.wins[key]; ok {
		w.Raise()
		return
	}
	var w popup
	w = p.open(node, terminal, func() {
		if p.wins[key] == w {
			delete(p.wins, key)
		}
	})
	p.wins[key] = w
}

// CloseAll closes the windows, as the window leaves the hub they show.
func (p *popouts) CloseAll() {
	wins := p.wins
	p.wins = map[[2]string]popup{}
	for _, w := range wins {
		w.Close()
	}
}

// window is a popup that is a system window.
type window struct{ *mygo.Window }

func (w window) Raise() {
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	w.Focus()
	mygo.App.Focus()
}

// openWindow makes the window of the terminal, whose page shows the model and
// the actions of the window the terminal comes from: one stream of events, as
// the model's signals are shared by every window that reads them.
func openWindow(options mygo.WindowOptions, m *state.App, act state.Actions) func(node, terminal string, closed func()) popup {
	return func(node, terminal string, closed func()) popup {
		var w *mygo.Window
		options.Content = ui.View(func() { popoutView(m, act, node, terminal, func() { w.Close() }) })
		w = mygo.NewWindow(options)
		w.OnClosed(closed)
		return window{w}
	}
}

// popoutView is the page of a terminal alone, as the web's /t/<node>/<id>
// without the sidebar: it ends with the terminal, whose close or "back to
// home" has nothing to go back to.
func popoutView(m *state.App, act state.Actions, node, id string, closeWindow func()) {
	c := ui.Current()
	// What keeps something for each window lets go of this one's as it
	// closes.
	ui.OnCleanup(func() { screen.Close(c) })
	theme.UseBeside()
	n := nav.Use()
	to := nav.Route{Page: nav.Terminal, Node: node, Terminal: id}
	// The page asks the history for the terminal it is to show; a route made
	// in a view's body would write the history there.
	c.Post(func() { n.Replace(to) })
	ui.Watch(n.Current, func(r, prev nav.Route) {
		if prev.Page == nav.Terminal && r.Page != nav.Terminal {
			closeWindow()
		}
	})
	hooks := terminal.Hooks{Trigger: func() {}, Away: func() bool { return true }}
	n.View(func() {
		ui.DynamicOn(func() [2]string {
			if r := n.Current(); r.Page == nav.Terminal {
				return [2]string{r.Node, r.Terminal}
			}
			return [2]string{}
		}, func(t [2]string) {
			if t != ([2]string{}) {
				terminal.Page(m, act, t[0], "terminals/"+t[1], hooks)
			}
		})
	})
	keys.Root()
	overlay.Root()
	toast.Viewport()
	toast.Host()
}

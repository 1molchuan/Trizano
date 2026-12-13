//go:build !js

// Package desktop is the program that shows the client in a window, which the
// prototype (cmd/trizano-native) and the desktop app (desktop-go) share: the
// window's view with its theme, its local storage, and the hub it signs in
// to or the screen that pairs with one; what a desktop program must do
// before its window (the scheme its web views load from, the subcommand that
// typesets formulas); and what it follows of the model (the sessions that
// wait, for its tray).
//
// A browser has none of it: the browser build reaches the hub as the page does,
// and what only a desktop has would weigh the page down.
package desktop

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/diag"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/live"
	"github.com/1molchuan/trizano/native/state"
)

// Program is what the window's view asks of the program that makes it.
type Program struct {
	// Saved is the hub the window starts signed in to, or nil to start at
	// the screen that pairs with one. It runs on the main thread.
	Saved func() *client.Hub
	// Host is what a desktop app's shell follows the window by; nil for a
	// program with none.
	Host *Host
	// Shell is what the window's screens ask of the desktop app, nil for a
	// program with none.
	Shell shell.Shell
	// Popout is what a terminal's window is made with, but for its content:
	// the system's title and size, and a title bar the page draws.
	Popout mygo.WindowOptions
	// win is the window NewWindow made, which the memory report measures.
	win *mygo.Window
}

// Host is how a desktop app's shell follows its window. Its functions run
// on the main thread.
type Host struct {
	// Opened gets the handle that drives the window, as its view is made.
	Opened func(*Handle)
	// SignedOut is called as the hub refuses this device, to forget what
	// signed it in.
	SignedOut func()
	// Summary is called with the sessions that wait and run, as they change.
	Summary func(Summary)
}

// Handle drives the window from any goroutine.
type Handle struct {
	c      *ui.Context
	n      *nav.Nav
	hub    *ui.Signal[*client.Hub]
	status *ui.Signal[string]
	pops   *popouts
}

// SetHub has the window sign in to hub, or, with nil, show the screen that
// pairs with one.
func (h *Handle) SetHub(hub *client.Hub) { h.c.Post(func() { h.hub.Set(hub) }) }

// Status shows what the program is doing before the window has a hub, in
// place of the screen that pairs with one; "" brings the screen back.
func (h *Handle) Status(text string) { h.c.Post(func() { h.status.Set(text) }) }

// Away tells that the shell has hidden the window, as closing it does, or shown
// it again. The window learns it no other way: a hidden window is not one that
// c.WindowHidden reports, which is a minimized one (on Windows and Linux), or
// one nothing of shows.
func (h *Handle) Away(away bool) { h.c.Post(func() { screen.SetAway(h.c, away) }) }

// OpenTerminal shows the terminal, a node's terminal by its id, in a window of
// its own, or brings the one it has to the front.
func (h *Handle) OpenTerminal(node, terminal string) {
	h.c.Post(func() { h.pops.Show(node, terminal) })
}

// OpenSession takes the window to the session's page.
func (h *Handle) OpenSession(key state.SessionKey) {
	h.c.Post(func() {
		if h.n.Current().Key() != key {
			h.n.Go(nav.SessionOf(key))
		}
	})
}

func (p *Program) view() {
	theme.Use()
	st, split, ps := store.Use(), layout.UseSplit(), panes.Use()
	// What waits to be written goes to the file before the program ends:
	// the split and the panes' a moment after their last change, then the
	// store's.
	mygo.App.OnQuit(func() {
		split.Flush()
		ps.Flush()
		if err := st.Flush(); err != nil {
			log.Print(err)
		}
	})
	shell.Current = p.Shell
	m := state.New()
	if showFixture(m) {
		return
	}
	c := ui.Current()
	watchEditors(c)
	h := &Handle{c: c, n: nav.Use(), hub: ui.NewSignalFunc(p.Saved(), nil), status: ui.NewSignal(""), pops: &popouts{wins: map[[2]string]popup{}}}
	diag.Source("popouts", func() any { return len(h.pops.wins) })
	diag.Source("window", func() any { return reportWindow(c, p.win) })
	diag.Source("windows", func() any {
		keeping, closed := screen.Windows()
		return map[string]int{"keepingState": keeping, "closed": closed}
	})
	releaseWhenAway(c)
	if p.Host != nil {
		p.Host.Opened(h)
		ui.WatchFunc(func() Summary { return SummaryOf(m) }, func(s, _ Summary) { p.Host.Summary(s) }, Summary.Equal)
	}
	pairing := func() {
		ui.Show(func() bool { return h.status.Get() != "" }, func() { statusView(h.status) }, func() { connect.View(h.hub.Set) })
	}
	ui.DynamicOn(h.hub.Get, func(hub *client.Hub) {
		if hub == nil {
			pairing()
			return
		}
		setHub(hub)
		act := live.Start(m, hub)
		trimWhenHidden(c, act.(live.Trimmer).Trim)
		diag.Source("live", func() any { return act.(live.Trimmer).Tables() })
		ui.OnCleanup(func() { diag.Drop("live") })
		h.pops.open = openWindow(p.Popout, m, act)
		// The terminals' windows show what this hub's events tell, and go
		// with it: as the window turns to another hub, or is signed out.
		ui.OnCleanup(func() { c.Post(h.pops.CloseAll) })
		app.Window(m, act, func() {
			if p.Host != nil {
				p.Host.SignedOut()
			}
			c.Post(h.pops.CloseAll)
			pairing()
		})
	})
}

// Main runs a program whose window is the client, the prototype's: the
// window opens with options, which the program's view fills.
func Main(options mygo.WindowOptions, p *Program) {
	Prepare()
	mygo.App.WhenReady(func() { NewWindow(options, p) })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// Prepare does what a program does before its window exists.
func Prepare() {
	diag.TapLog()
	tuneGC()
	mygo.App.SetLanguages(theme.Locale)
	registerScheme()
}

// NewWindow makes the window, whose content is the client's view; options
// are the window's, but for its content.
func NewWindow(options mygo.WindowOptions, p *Program) *mygo.Window {
	options.Content = ui.View(p.view)
	w := mygo.NewWindow(options)
	p.win = w
	useWindow(w)
	return w
}

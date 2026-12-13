// Package overlay is the layers over the page that Escape closes, one a
// press, the web client's web/src/state/overlay.ts: the topmost by level,
// the newest of a level first. MyGo's own popups (popovers, menus, selects,
// dialogs) close on Escape before the window sees it, so they sit above
// every layer here; an element with the focus that takes Escape keeps it,
// and so does a terminal (keys.Terminal).
//
// It also counts the app's own layers covering the page (Cover): its
// dialogs, command palette and menus, under which no layer here is on top,
// and which the HTML a browser shows under the canvas takes no pointer
// beneath (Covered).
package overlay

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/screen"
)

// Level is how high a layer is: a bar over a pane over an approval over the
// composer.
type Level int

const (
	// Composer is a running turn, or a message being edited: Escape stops it.
	Composer Level = 10
	// Approval is a tool approval waiting over the composer: Escape denies it.
	Approval Level = 20
	// Pane is a pane floating over the chat, or maximized over it.
	Pane Level = 30
	// Bar is a bar over the conversation, as its search.
	Bar Level = 40
)

type layer struct {
	level  Level
	close  func()
	active func() bool
}

// window is a window's layers, oldest first, and how many of its own
// layers cover the page.
type window struct {
	layers *ui.Signal[[]*layer]
	covers *ui.Signal[int]
}

// windows are the windows' layers, by their contexts.
var windows = map[*ui.Context]*window{}

func win() *window {
	c := ui.Current()
	w, ok := windows[c]
	if !ok {
		// Both are set as the components holding layers come and go.
		w = &window{layers: ui.NewSignalFunc[[]*layer](nil, nil).OwnedWrite(), covers: ui.NewSignal(0).OwnedWrite()}
		windows[c] = w
		screen.OnClose(c, func() { delete(windows, c) })
	}
	return w
}

// Layers is how many layers the windows have: as many as open.
func Layers() int {
	n := 0
	for _, w := range windows {
		n += len(w.layers.Peek())
	}
	return n
}

// Use adds a layer of level for as long as the component calling it lasts:
// Escape calls close while it is on top. A layer that is to close only
// while it is open is made in a Show. active, unless nil, says whether the
// layer takes Escape now, as only in the focused pane; one that does not
// lets it through to the next below. active is followed as a binding is,
// so it reads what it depends on in signals.
func Use(level Level, close func(), active func() bool) {
	w := win()
	l := &layer{level, close, active}
	w.layers.Set(append(slices.Clip(w.layers.Peek()), l))
	ui.OnCleanup(func() {
		w.layers.Set(slices.DeleteFunc(slices.Clone(w.layers.Peek()), func(o *layer) bool { return o == l }))
	})
}

// top is the layer the next Escape goes to, nil for none.
func (w *window) top() *layer {
	var top *layer
	for _, l := range w.layers.Get() {
		if l.active != nil && !l.active() {
			continue
		}
		if top == nil || l.level >= top.level {
			top = l
		}
	}
	return top
}

// IsTop returns whether the next Escape goes to the layer of level: nothing
// covers the page, and no layer is above it. Call it while a view is made;
// read in a binding, what it returns follows them.
func IsTop(level Level) func() bool {
	w := win()
	return func() bool {
		t := w.top()
		return w.covers.Get() == 0 && t != nil && t.level == level
	}
}

// Cover says one of the app's own layers covers the page, as a dialog, the
// command palette or a menu, for as long as the component calling it lasts.
func Cover() {
	w := win()
	w.covers.Set(w.covers.Peek() + 1)
	ui.OnCleanup(func() { w.covers.Set(w.covers.Peek() - 1) })
}

// Covered returns whether a layer of the app's covers the page, as IsTop
// does.
func Covered() func() bool {
	w := win()
	return func() bool { return w.covers.Get() > 0 }
}

// Root closes the layer on top on Escape. Call it once in the window's view.
// While no layer takes Escape it is the window's, which lets the focus go.
func Root() {
	w := win()
	ui.Show(func() bool { return w.top() != nil }, func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if !keys.FocusInTerminal() {
				w.top().close()
			}
		})
	})
}

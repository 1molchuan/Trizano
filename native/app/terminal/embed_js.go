package terminal

import (
	"fmt"
	"math"
	"syscall/js"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/overlay"
)

// embed shows node, an element of the page, in the place of a box of the
// window's, and returns the box, which follows the layout, the scroll
// containers' clips and the window's size, and removes node as the box
// goes. As K2 found (findings/k2.md §3), node lies under the window's
// canvas, which the box paints a hole in: what the window draws over the
// box, as its menus, dialogs and toasts, shows over node. The canvas lets
// the pointer through as it moves on the box and nothing of the window's
// covers the page (overlay.Covered), and takes it back as it leaves node. place tells the size node was given.
//
// It is the terminal's own until the browser's other embeds share one.
func embed(node js.Value, place func(w, h float32)) ui.Element {
	doc := js.Global().Get("document")
	win := doc.Call("querySelector", ".mygo-window")
	// The window's own, not the canvas of a node already embedded.
	canvas := win.Call("querySelector", ":scope > canvas")
	st := node.Get("style")
	st.Set("position", "absolute")
	st.Set("boxSizing", "border-box")
	st.Set("visibility", "hidden")
	// Positioned, it would paint over the canvas, which is not.
	st.Set("zIndex", "-1")
	win.Call("insertBefore", node, canvas)

	listen := func(ev string, fn func(e js.Value)) {
		f := js.FuncOf(func(_ js.Value, args []js.Value) any { fn(args[0]); return nil })
		win.Call("addEventListener", ev, f, true)
		ui.OnCleanup(func() { win.Call("removeEventListener", ev, f, true); f.Release() })
	}
	through := false
	pass := func(on bool) {
		if on == through {
			return
		}
		through = on
		v := "auto"
		if on {
			v = "none"
		}
		canvas.Get("style").Set("pointerEvents", v)
	}
	// With the canvas letting the pointer through, what reaches the
	// window's element itself is off node: the canvas takes the pointer
	// back, and a press there goes on to it.
	listen("pointermove", func(e js.Value) {
		if through && e.Get("target").Equal(win) {
			pass(false)
		}
	})
	listen("pointerdown", func(e js.Value) {
		if through && e.Get("target").Equal(win) {
			pass(false)
			e.Call("stopPropagation")
			canvas.Call("dispatchEvent", js.Global().Get("PointerEvent").New(e.Get("type"), e))
			canvas.Call("setPointerCapture", e.Get("pointerId"))
		}
	})

	var box, vis ui.Rect
	covered := overlay.Covered()
	el := ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
		// Reading Visible paints the box anew in each frame that moves it,
		// rather than replaying its last painting: node follows.
		v := p.Visible()
		p.Hole(r, [4]float32{})
		if r == box && v == vis {
			return
		}
		resized := r.W != box.W || r.H != box.H
		box, vis = r, v
		// The page lays node out on whole pixels, the hole's edges fall
		// between them: node takes the pixels the hole reaches into, or its
		// edges would show the page's background through the canvas.
		x0, y0, x1, y1 := floor(r.X), floor(r.Y), ceil(r.X+r.W), ceil(r.Y+r.H)
		st.Set("left", px(x0))
		st.Set("top", px(y0))
		st.Set("width", px(x1-x0))
		st.Set("height", px(y1-y0))
		top, left := max(floor(v.Y)-y0, 0), max(floor(v.X)-x0, 0)
		bottom, right := max(y1-ceil(v.Y+v.H), 0), max(x1-ceil(v.X+v.W), 0)
		st.Set("clipPath", fmt.Sprintf("inset(%gpx %gpx %gpx %gpx)", top, right, bottom, left))
		if resized {
			place(r.W, r.H)
		}
	})
	// The screen takes the window's focus as xterm.js takes the page's: no
	// ring of the window's goes around it.
	el.FocusRing(false)
	// A move over the box lets the pointer through, not the box's coming
	// under a still pointer: a click on a menu item over it, closing the
	// menu, would go on to node and take the keyboard from what the item
	// opened.
	el.OnPointerMove(func(_, _ float32) {
		if !covered() {
			pass(true)
		}
	}).OnPress(func(down bool) {
		// A finger, which hovers nothing: the press landing on the box lets
		// the next ones through.
		if down && !covered() {
			pass(true)
		}
	})
	shown := el.InView(ui.InViewOptions{})
	ui.Watch(shown.Get, func(on, _ bool) {
		if on {
			st.Set("visibility", "visible")
		} else {
			st.Set("visibility", "hidden")
		}
	})
	ui.Watch(covered, func(on, _ bool) {
		if on {
			pass(false)
		}
	})
	ui.OnCleanup(func() {
		pass(false)
		node.Call("remove")
	})
	return el
}

func px(v float32) string { return fmt.Sprintf("%gpx", v) }

func floor(v float32) float32 { return float32(math.Floor(float64(v))) }

func ceil(v float32) float32 { return float32(math.Ceil(float64(v))) }

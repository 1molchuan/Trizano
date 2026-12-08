package terminal

import (
	"fmt"
	"strings"
	"syscall/js"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/embed"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/term"
)

// remade is nothing in a browser: xterm.js takes every setting as it runs.
type remade struct{}

func remakeOf(*settings.Settings) remade { return remade{} }

// macBrowser is a browser on a Mac, as MyGo's browser backend tells one.
var macBrowser = strings.HasPrefix(js.Global().Get("navigator").Get("platform").String(), "Mac")

// ansiNames are xterm.js's names of the 16 colors, in ansi's order.
var ansiNames = [16]string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite"}

// look is what xterm.js follows as it runs: the terminal settings and the
// window's colors (XtermView's settingsOptions and xtermTheme).
type look struct {
	colors     theme.TerminalColors
	dark       bool
	family     string
	size       int
	cursor     settings.CursorStyle
	blink      bool
	scrollback settings.Scrollback
}

func (l look) options() map[string]any {
	t := l.colors
	colors := map[string]any{"background": hexOf(t.Background), "foreground": hexOf(t.Foreground), "cursor": hexOf(t.Cursor),
		"cursorAccent": hexOf(t.Background), "selectionBackground": hexOf(t.Selection)}
	for i, c := range paletteOf(l.dark) {
		colors[ansiNames[i]] = hexOf(c)
	}
	return map[string]any{"cursorBlink": l.blink, "cursorStyle": string(l.cursor), "fontFamily": cssFamily(l.family),
		"fontSize": l.size, "scrollback": int(l.scrollback), "theme": colors}
}

// decorations are the find's highlights in the selection's tint over the
// background, opaque as xterm.js wants them (xtermTheme.ts
// searchDecorations).
func (l look) decorations() map[string]any {
	t := l.colors
	match := t.Selection.Over(t.Background)
	cursor := hexOf(t.Cursor)[:7]
	return map[string]any{"matchBackground": hexOf(match)[:7], "activeMatchBackground": hexOf(t.Selection.Over(match))[:7],
		"activeMatchBorder": cursor, "matchOverviewRuler": cursor, "activeMatchColorOverviewRuler": cursor}
}

func hexOf(c s.Color) string { return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A) }

// cssFamily is the terminal's fonts as CSS names them: a list of fonts
// ("Fira Code, monospace") as it is, one name quoted for the spaces in it,
// ahead of the page's monospaced stack.
func cssFamily(family string) string {
	var stack []string
	for _, f := range strings.Split(theme.MonoStack, ", ") {
		if f == "monospace" {
			stack = append(stack, "ui-monospace", f)
		} else {
			stack = append(stack, `"`+f+`"`)
		}
	}
	css := strings.Join(stack, ", ")
	switch {
	case family == "":
		return css
	case strings.ContainsAny(family, `,"'`):
		return family + ", " + css
	}
	return `"` + family + `", ` + css
}

// xterm is a terminal xterm.js shows, in an element of the page under the
// window's canvas (embed). The connection stays Go's: what it reads is
// written to xterm.js, whose callback tells it processed, and what is
// typed goes back in order through in, with what Conn sends.
type xterm struct {
	t, search, fit js.Value
	c              *ui.Context
	in             chan []byte
	quit           chan struct{}
	look           look
}

// Send queues data after what was typed: Conn's input queue.
func (x *xterm) Send(data []byte) {
	select {
	case x.in <- data:
	case <-x.quit:
	}
}

func (x *xterm) clear() { x.t.Call("clear") }

// focus gives xterm.js the keyboard once the window's handler returned:
// taken inside one, the canvas loses the focus re-entrantly. A touch
// screen types through the phone's keys.
func (x *xterm) focus() {
	if x.c.Preferences().Pointer == ui.PointerCoarse {
		return
	}
	var f js.Func
	f = js.FuncOf(func(js.Value, []js.Value) any {
		x.t.Call("focus")
		f.Release()
		return nil
	})
	js.Global().Call("setTimeout", f, 0)
}

func (x *xterm) paste(text string) { x.t.Call("paste", text) }
func (x *xterm) send(data []byte)  { x.Send(data) }

func (x *xterm) find(query string, older, incremental bool) {
	switch {
	case query == "":
		x.search.Call("clearDecorations")
	case older:
		x.search.Call("findPrevious", query, map[string]any{"decorations": x.look.decorations()})
	default:
		x.search.Call("findNext", query, map[string]any{"incremental": incremental, "decorations": x.look.decorations()})
	}
}

// fontSpecs are the faces to load before xterm.js measures its cells,
// with a character of each: the symbols' face covers icons alone, which
// xterm.js's drawing does not have the page load.
func fontSpecs(l look) []any {
	size := fmt.Sprint(l.size)
	fonts := js.Global().Get("document").Get("fonts")
	var loads []any
	for _, spec := range [][2]string{{size + "px " + cssFamily(l.family), " "}, {size + `px "Maple Mono"`, " "}, {"700 " + size + `px "Maple Mono"`, " "},
		{size + `px "Symbols Nerd Font Mono"`, "\uf015"}} {
		loads = append(loads, fonts.Call("load", spec[0], spec[1]).Call("catch", js.Global().Get("Function").New("")))
	}
	return append(loads, fonts.Get("ready"))
}

// mount shows the terminal with xterm.js.
func mount(conn *term.Conn, sc *Screen, p screenProps) (emulator, error) {
	c := ui.Current()
	set, a := settings.Use(), theme.Current()
	g := js.Global()
	lookOf := func() look {
		return look{a.Terminal.Get(), a.Dark.Get(), familyOf(set), set.TerminalFontSize.Get(), set.TerminalCursorStyle.Get(),
			set.TerminalCursorBlink.Get(), set.TerminalScrollback.Get()}
	}
	first := ui.Untrack(lookOf)
	opts := first.options()
	for k, v := range map[string]any{"allowProposedApi": true, "cursorInactiveStyle": "outline", "lineHeight": 1.0,
		"drawBoldTextInBrightColors": false, "macOptionIsMeta": true} {
		opts[k] = v
	}
	x := &xterm{t: g.Get("Terminal").New(opts), search: g.Get("SearchAddon").Get("SearchAddon").New(),
		fit: g.Get("FitAddon").Get("FitAddon").New(), c: c, in: make(chan []byte, 256), quit: make(chan struct{}), look: first}
	t := x.t
	conn.Term = x
	var funcs []js.Func
	fn := func(f func(args []js.Value) any) js.Func {
		jf := js.FuncOf(func(_ js.Value, args []js.Value) any { return f(args) })
		funcs = append(funcs, jf)
		return jf
	}
	post := func(f func()) {
		c.Post(func() {
			select {
			case <-x.quit:
			default:
				f()
			}
		})
	}
	t.Call("loadAddon", x.fit)
	t.Call("loadAddon", x.search)
	t.Call("loadAddon", g.Get("WebLinksAddon").Get("WebLinksAddon").New(fn(func(args []js.Value) any {
		g.Call("open", args[1], "_blank", "noopener")
		return nil
	})))
	t.Call("loadAddon", g.Get("Unicode11Addon").Get("Unicode11Addon").New())
	t.Get("unicode").Set("activeVersion", "11")

	host := g.Get("document").Call("createElement", "div")
	host.Get("style").Set("width", "100%")
	host.Get("style").Set("height", "100%")
	node := g.Get("document").Call("createElement", "div")
	node.Call("appendChild", host)
	// The page shows through the hole below xterm.js's last row: the
	// terminal's face, as around its grid.
	node.Get("style").Set("background", hexOf(first.colors.Background))
	opened, sized := false, false
	fitLater := fn(func([]js.Value) any {
		if opened && host.Get("clientWidth").Int() > 0 && host.Get("clientHeight").Int() > 0 {
			x.fit.Call("fit")
		}
		return nil
	})
	var el ui.Element
	// Opened once sized and its fonts loaded: the start tells the node how
	// big to make the pty.
	open := fn(func([]js.Value) any {
		select {
		case <-x.quit:
			return nil
		default:
		}
		t.Call("open", host)
		opened = true
		webgl := g.Get("WebglAddon").Get("WebglAddon").New()
		webgl.Call("onContextLoss", fn(func([]js.Value) any { webgl.Call("dispose"); return nil }))
		t.Call("loadAddon", webgl)
		x.fit.Call("fit")
		conn.Resize(t.Get("cols").Int(), t.Get("rows").Int())
		t.Get("textarea").Call("addEventListener", "focus", fn(func([]js.Value) any {
			// The window's keys go by where its focus is.
			post(func() { el.Focus(ui.FocusOptions{PreventScroll: true}) })
			return nil
		}))
		post(func() {
			if p.autoFocus.Peek() {
				x.focus()
				p.focused()
			}
		})
		return nil
	})
	el = embed.Element(node, func(w, h float32) {
		switch {
		case w == 0 || h == 0:
		case opened:
			g.Call("requestAnimationFrame", fitLater)
		case !sized:
			sized = true
			g.Get("Promise").Call("all", fontSpecs(first)).Call("then", open)
		}
	}).Style(fill)
	keys.Terminal(el)

	// A font face loading late makes xterm.js measure its cells again.
	remeasure := fn(func([]js.Value) any {
		if !opened {
			return nil
		}
		o := t.Get("options")
		family := o.Get("fontFamily").String()
		o.Set("fontFamily", "monospace")
		o.Set("fontFamily", family)
		t.Call("clearTextureAtlas")
		fitLater.Invoke()
		return nil
	})
	g.Get("document").Get("fonts").Call("addEventListener", "loadingdone", remeasure)

	t.Call("attachCustomKeyEventHandler", fn(func(args []js.Value) any {
		e := args[0]
		ev := domEvent(e.Get("key").String(), e.Get("code").String(), e.Get("ctrlKey").Bool(), e.Get("metaKey").Bool(),
			e.Get("altKey").Bool(), e.Get("shiftKey").Bool(), macBrowser)
		down := e.Get("type").String() == "keydown"
		switch act := keyAction(ev, down, macBrowser, t.Call("hasSelection").Bool(), p.find != nil); act {
		case find:
			e.Call("preventDefault")
			post(p.find)
			return false
		case browserPaste:
			// The browser pastes: a paste event on xterm.js's textarea.
			return false
		case copySelection, copyClear:
			e.Call("preventDefault")
			g.Get("navigator").Get("clipboard").Call("writeText", t.Call("getSelection")).Call("catch", fn(func(args []js.Value) any {
				msg := args[0].Get("message").String()
				post(func() { toast.Show(c, toast.Toast{Title: "无法复制", Description: msg, Tone: toast.Error}) })
				return nil
			}))
			if act == copyClear {
				t.Call("clearSelection")
			}
			return false
		case consume:
			e.Call("preventDefault")
			return false
		}
		// The window's keys come first, as the web's listener does: MyGo
		// sees none of the keys xterm.js has.
		if down && ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
			done := make(chan bool, 1)
			c.Post(func() { done <- keys.Dispatch(ev) })
			if <-done {
				e.Call("preventDefault")
				return false
			}
		}
		return true
	}))
	t.Call("onData", fn(func(args []js.Value) any { x.Send([]byte(args[0].String())); return nil }))
	t.Call("onBinary", fn(func(args []js.Value) any {
		str := args[0].String()
		b := make([]byte, 0, len(str))
		for _, r := range str {
			b = append(b, byte(r))
		}
		x.Send(b)
		return nil
	}))
	t.Call("onResize", fn(func(args []js.Value) any {
		conn.Resize(args[0].Get("cols").Int(), args[0].Get("rows").Int())
		return nil
	}))
	x.search.Call("onDidChangeResults", fn(func(args []js.Value) any {
		f := Found{args[0].Get("resultIndex").Int(), args[0].Get("resultCount").Int()}
		post(func() { sc.Found.Set(f) })
		return nil
	}))
	if p.openPath != nil {
		links(t, fn, func(path string, line int) { post(func() { p.openPath(path, line) }) })
	}

	go func() {
		for {
			select {
			case data := <-x.in:
				conn.Write(data)
			case <-x.quit:
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 64<<10)
		u8 := g.Get("Uint8Array")
		written := make(chan struct{}, 1)
		done := js.FuncOf(func(js.Value, []js.Value) any { written <- struct{}{}; return nil })
		defer done.Release()
		for {
			n, err := conn.Read(buf)
			if err != nil {
				return
			}
			arr := u8.New(n)
			js.CopyBytesToJS(arr, buf[:n])
			t.Call("write", arr, done)
			select {
			case <-written:
			case <-x.quit:
				return
			}
		}
	}()

	ui.Watch(lookOf, func(l, prev look) {
		x.look = l
		if prev == (look{}) || l == prev {
			return
		}
		t.Set("options", l.options())
		node.Get("style").Set("background", hexOf(l.colors.Background))
		if opened && (l.family != prev.family || l.size != prev.size) {
			g.Get("Promise").Call("all", fontSpecs(l)).Call("then", remeasure)
		}
	})
	ui.Watch(p.autoFocus.Get, func(on, _ bool) {
		if on && opened {
			x.focus()
			p.focused()
		}
	})
	ui.OnCleanup(func() {
		close(x.quit)
		g.Get("document").Get("fonts").Call("removeEventListener", "loadingdone", remeasure)
		t.Call("dispose")
		for _, f := range funcs {
			f.Release()
		}
	})
	return x, nil
}

// links makes the paths a line of output shows open with a click, over the
// cells they take: a wide character takes two.
func links(t js.Value, fn func(func([]js.Value) any) js.Func, open func(path string, line int)) {
	activate := fn(func(args []js.Value) any {
		var cells []term.Cell
		for _, r := range args[1].String() {
			cells = append(cells, term.Cell{Chars: string(r), Width: 1})
		}
		l := term.PathLinks(cells)[0]
		open(l.Path, l.Line)
		return nil
	})
	t.Call("registerLinkProvider", map[string]any{"provideLinks": fn(func(args []js.Value) any {
		y, callback := args[0].Int(), args[1]
		buffer := t.Get("buffer").Get("active")
		line, cell := buffer.Call("getLine", y-1), buffer.Call("getNullCell")
		cells := make([]term.Cell, line.Get("length").Int())
		for i := range cells {
			line.Call("getCell", i, cell)
			cells[i] = term.Cell{Chars: cell.Call("getChars").String(), Width: cell.Call("getWidth").Int()}
		}
		found := []any{}
		for _, l := range term.PathLinks(cells) {
			found = append(found, map[string]any{"text": l.Text, "activate": activate, "range": map[string]any{
				"start": map[string]any{"x": l.Start, "y": y}, "end": map[string]any{"x": l.End, "y": y}}})
		}
		callback.Invoke(found)
		return nil
	})})
}

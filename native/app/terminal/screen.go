package terminal

import (
	"context"

	"github.com/coder/websocket"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
	"github.com/1molchuan/trizano/native/term"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The screen's frame: the terminal's face, px-3 pt-3 pb-1 around the
	// grid.
	frame = s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Overflow(s.Clip), s.Background(theme.TerminalBackground), s.Padding(12, 12, 4, 12))
	fill  = s.Of(s.Width(s.Fill), s.Height(s.Fill))
)

// Screen is a terminal's screen while it shows (XtermView's XtermApi): what
// the panes, the page, the find bar and the phone's keys do to it.
type Screen struct {
	conn *term.Conn
	emu  emulator
	// Found is the find's matches: the one chosen, from 0, -1 for none,
	// and how many there are.
	Found *ui.Signal[Found]
}

// Found is what a find found.
type Found struct{ Index, Count int }

// emulator is what shows a terminal: MyGo's terminal on desktops, xterm.js
// in browsers.
type emulator interface {
	clear()
	focus()
	paste(text string)
	// send writes data in order with the keys typed.
	send(data []byte)
	// find looks for query, from the match chosen on, toward newer output
	// or older; "" ends the find.
	find(query string, older, incremental bool)
}

// Clear clears the screen and the scrollback but the cursor's line, here:
// the node keeps them.
func (sc *Screen) Clear() { sc.emu.clear() }

// Focus gives the screen the keyboard, but on a touch screen, which types
// through the phone's keys.
func (sc *Screen) Focus() { sc.emu.focus() }

// Size is the screen's size, as a terminal made for it takes.
func (sc *Screen) Size() *nodev1.TerminalSize { return sc.conn.Size() }

// Send sends data as if typed.
func (sc *Screen) Send(data string) { sc.emu.send([]byte(data)) }

// Insert puts text at the shell's prompt without running it (insert.ts),
// and returns why it would not, "" when it did.
func (sc *Screen) Insert(text string) string {
	plan := term.PlanInsert(text, sc.conn.Bracketed())
	switch plan.Kind {
	case term.Paste:
		sc.emu.paste(plan.Text)
	case term.Send:
		sc.emu.send([]byte(plan.Text))
	case term.Refuse:
		return plan.Text
	}
	return ""
}

// Find looks for query toward newer output, or older; "" ends the find.
func (sc *Screen) Find(query string, older, incremental bool) { sc.emu.find(query, older, incremental) }

// screenProps are what a screen is given (XtermView's props).
type screenProps struct {
	node, name string
	// autoFocus gives the screen the keyboard as it turns true, at mount
	// or later, then calls focused.
	autoFocus ui.Reader[bool]
	focused   func()
	// openPath opens a path a line shows, its line 0 for none; nil for no
	// links of paths.
	openPath func(path string, line int)
	// find is called on keys.TerminalFindKeys in the screen; nil leaves
	// them to the shell.
	find func()
	// status is told how the connection stands, and ready once the shell
	// can take text inserted; api holds the screen while it shows, nil
	// once it went (and no other came first, as a screen made anew comes
	// before the one it replaces goes).
	status func(term.Status)
	ready  func()
	api    *ui.Signal[*Screen]
	// settled is told, while the window is in front, as a command typed in
	// the terminal ended: its output was still for a while after the line.
	settled func()
}

// screenView shows a terminal, attached for as long as it shows: it follows
// the theme and the terminal settings (a desktop's cursor and scrollback by
// attaching again).
func screenView(act state.Actions, p screenProps) {
	c := ui.Current()
	set := settings.Use()
	hub := act.Hub()
	h := &client.Hub{BaseURL: hub.URL, HTTP: hub.HTTP}
	path := "/nodes/" + p.node + "/trizano.node.v1.TerminalService/AttachTerminal"
	ui.Column().Style(frame).Label(p.name).Children(func() {
		// What the emulator takes only as it starts: a change of it makes
		// the screen anew, attached again.
		ui.DynamicOn(func() remade { return remakeOf(set) }, func(remade) {
			ctx, cancel := context.WithCancel(context.Background())
			ui.OnCleanup(cancel)
			post := func(fn func()) {
				c.Post(func() {
					if ctx.Err() == nil {
						fn()
					}
				})
			}
			active, hidden := c.WindowActive(), screen.Hidden(c)
			conn := term.New(p.name, func(ctx context.Context) (*websocket.Conn, error) { return h.DialWS(ctx, path) },
				func(st term.Status) { post(func() { p.status(st) }) },
				func() {
					post(func() {
						if active.Peek() && !hidden.Peek() {
							p.settled()
						}
					})
				})
			ui.OnCleanup(func() { conn.Close() })
			sc := &Screen{conn: conn, Found: ui.NewSignal(Found{-1, 0})}
			emu, err := mount(conn, sc, p)
			if err != nil {
				ui.Text("无法打开终端："+err.Error()).Style(theme.TextXS, s.TextColor(s.Palette.Danger))
				return
			}
			sc.emu = emu
			go func() {
				select {
				case <-conn.Ready():
					post(p.ready)
				case <-ctx.Done():
				}
			}()
			p.api.Set(sc)
			ui.OnCleanup(func() {
				if p.api.Peek() == sc {
					p.api.Set(nil)
				}
			})
		})
	})
}

// familyOf is the font a terminal's settings name, as XtermView's
// settingsOptions reads them: the terminal's, else the code's; "" for the
// page's monospaced stack alone.
func familyOf(set *settings.Settings) string {
	if f := set.TerminalFontFamily.Get(); f != "" {
		return f
	}
	return set.CodeFontFamily.Get()
}

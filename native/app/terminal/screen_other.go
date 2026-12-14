//go:build !js

package terminal

import (
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/term"
)

// bytesPerRow turns the scrollback's rows, as the setting counts them for
// xterm.js, into the bytes MyGo's terminal keeps: a row of 160 cells at
// libghostty's 8 bytes a cell.
const bytesPerRow = 160 * 8

// remade is what MyGo's terminal takes only as it starts: its cursor, and
// how much scrollback it keeps.
type remade struct {
	cursor     settings.CursorStyle
	blink      bool
	scrollback settings.Scrollback
}

func remakeOf(set *settings.Settings) remade {
	return remade{set.TerminalCursorStyle.Get(), set.TerminalCursorBlink.Get(), set.TerminalScrollback.Get()}
}

var cursors = map[settings.CursorStyle]terminal.CursorStyle{
	settings.CursorBlock: terminal.CursorBlock, settings.CursorBar: terminal.CursorBar, settings.CursorUnderline: terminal.CursorUnderline,
}

// keybinds are keyHandler.ts's outside a Mac, where MyGo's terminal has
// Ghostty's: Ctrl+V pastes, and Ctrl+C copies what is selected, else
// interrupts. Ctrl+Shift+C copies, or with nothing selected does nothing,
// as Ghostty's own does.
var keybinds = func() []terminal.Keybind {
	if runtime.GOOS == "darwin" {
		return nil
	}
	return []terminal.Keybind{
		{Mods: ui.Ctrl, Key: ui.KeyV, Action: terminal.ActionPaste},
		{Mods: ui.Ctrl, Key: ui.KeyC, Action: terminal.ActionCopy, Performable: true},
	}
}()

// look is what a running terminal follows: its colors and font.
type look struct {
	colors theme.TerminalColors
	dark   bool
	family string
	size   int
}

func (l look) font() terminal.Font {
	return terminal.Font{Family: familyStack(l.family), Size: float32(l.size)}
}

func (l look) theme() *terminal.Theme {
	t := l.colors
	// Matches in the selection's tint over the background, the chosen one
	// twice (xtermTheme.ts searchDecorations), their text as it is.
	match := t.Selection.Over(t.Background)
	return &terminal.Theme{
		Foreground: t.Foreground, Background: t.Background, Cursor: t.Cursor, CursorText: t.Background, Selection: t.Selection,
		Search: match, SearchText: t.Foreground, SearchSelected: t.Selection.Over(match), SearchSelectedText: t.Foreground,
		Palette: paletteOf(l.dark),
	}
}

// MyGo starts its reader inside terminal.New. A snapshot can already be
// waiting by then, and finishing it needs the new terminal's input queue.
type desktopConn struct {
	*term.Conn
	mounted chan struct{}
}

func (c *desktopConn) Read(p []byte) (int, error) {
	<-c.mounted
	return c.Conn.Read(p)
}

// mount shows the terminal with MyGo's terminal (libghostty-vt).
func mount(conn *term.Conn, sc *Screen, p screenProps) (emulator, error) {
	c := ui.Current()
	set, a := settings.Use(), theme.Current()
	lookOf := func() look {
		return look{a.Terminal.Get(), a.Dark.Get(), familyOf(set), set.TerminalFontSize.Get()}
	}
	first := ui.Untrack(lookOf)
	r := ui.Untrack(func() remade { return remakeOf(set) })
	reader := &desktopConn{Conn: conn, mounted: make(chan struct{})}
	t, err := terminal.New(terminal.Options{
		Conn: reader, NoExitMessage: true,
		Font: first.font(), Theme: first.theme(), DarkTheme: first.theme(),
		Cursor: cursors[r.cursor], NoBlink: !r.blink, Scrollback: int(r.scrollback) * bytesPerRow,
		// The frame around the view pads the grid, as the web's host does.
		Padding:  terminal.Padding{X: -1, Y: -1},
		Keybinds: keybinds,
		OpenLink: func(link string) bool {
			if p.openPath == nil || isURL(link) {
				return false
			}
			p.openPath(pathOf(link))
			return true
		},
		OnKey: func(mods ui.Modifiers, key ui.Key) bool {
			ev := ui.KeyEvent{Key: key, Mods: mods}
			if p.find != nil && keys.Match(ev, keys.TerminalFindKeys()) {
				p.find()
				return true
			}
			return keys.Dispatch(ev)
		},
		OnSearch: func(st terminal.SearchStatus) {
			f := Found{-1, st.Total}
			if st.Selected > 0 {
				// MyGo counts from the newest, the web from the oldest.
				f.Index = st.Total - st.Selected
			}
			sc.Found.Set(f)
		},
	})
	if err != nil {
		conn.Close()
		return nil, err
	}
	conn.Term = t
	close(reader.mounted)
	ui.OnCleanup(func() { t.Close() })
	// The view takes files dropped on it: its screen stays with MyGo's
	// drop handlers unless told.
	ui.OnCleanup(func() { dnd.Forget(c) })
	el := terminal.View(t).Style(fill)
	keys.Terminal(el)
	ui.Watch(lookOf, func(l, prev look) {
		if l.family != prev.family || l.size != prev.size {
			t.SetFont(l.font())
		}
		if l.colors != prev.colors || l.dark != prev.dark {
			t.SetTheme(l.theme(), l.theme())
		}
	})
	g := ghostty{t, el, c}
	ui.Watch(p.autoFocus.Get, func(on, _ bool) {
		if on {
			g.focus()
			p.focused()
		}
	})
	return g, nil
}

// familyStack is the families MyGo's terminal tries, the settings' family
// ahead of the page's monospaced stack.
func familyStack(family string) string {
	if family == "" {
		return theme.MonoStack
	}
	return family + ", " + theme.MonoStack
}

// ghostty is a terminal MyGo's terminal shows.
type ghostty struct {
	t  *terminal.Terminal
	el ui.Element
	c  *ui.Context
}

func (g ghostty) clear() { g.t.ClearScreen() }

func (g ghostty) focus() {
	if g.c.Preferences().Pointer != ui.PointerCoarse {
		g.el.Focus()
	}
}

func (g ghostty) paste(text string) { g.t.Paste(text) }
func (g ghostty) send(data []byte)  { g.t.Send(data) }

// find searches: MyGo's next match is older output, its previous newer.
func (g ghostty) find(query string, older, incremental bool) {
	switch {
	case query == "":
		g.t.EndSearch()
	case incremental:
		g.t.Search(query)
	case older:
		g.t.SearchNext()
	default:
		g.t.SearchPrevious()
	}
}

// pathLine reads a path as MyGo's terminal gives it: path:line:col.
var pathLine = regexp.MustCompile(`^(.*?)(?::(\d+))?(?::\d+)?$`)

// pathOf is the path a link names and its line, 0 for none.
func pathOf(link string) (string, int) {
	m := pathLine.FindStringSubmatch(link)
	line, _ := strconv.Atoi(m[2])
	return m[1], line
}

// isURL reports whether a link is a URL, which the system opens, rather
// than a path.
func isURL(link string) bool {
	i := strings.Index(link, "://")
	return i > 0 && !strings.ContainsAny(link[:i], `/\`)
}

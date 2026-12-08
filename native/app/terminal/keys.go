package terminal

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
)

// keyAct is what a key pressed in xterm.js does (keyHandler.ts).
type keyAct int

const (
	// toXterm lets xterm.js take the key.
	toXterm keyAct = iota
	// find opens the find bar.
	find
	// browserPaste leaves the key to the browser, which pastes: bracketed,
	// and off a secure context too.
	browserPaste
	// copySelection copies what is selected; copyClear lets go of it too.
	copySelection
	copyClear
	// consume takes the key and does nothing, as Ctrl+Shift+C with nothing
	// selected, which would open the browser's tools.
	consume
)

// keyAction maps a key pressed in xterm.js to what it does, so that outside
// a Mac Ctrl+V, Ctrl+Shift+V and Shift+Insert paste, Ctrl+Shift+C copies
// and Ctrl+C copies what is selected, else interrupts, and a Mac keeps its
// own keys. Only a key going down, not up, does anything.
func keyAction(ev ui.KeyEvent, down, mac, selected, canFind bool) keyAct {
	findKeys := "ctrl+shift+f"
	if mac {
		findKeys = "mod+f"
	}
	switch {
	case !down:
		return toXterm
	case canFind && keys.Match(ev, findKeys):
		return find
	case mac:
		return toXterm
	case keys.Match(ev, "ctrl+v") || keys.Match(ev, "ctrl+shift+v") || ev.Mods == ui.Shift && ev.Key == ui.KeyInsert:
		return browserPaste
	case keys.Match(ev, "ctrl+shift+c") && selected:
		return copySelection
	case keys.Match(ev, "ctrl+shift+c"):
		return consume
	case keys.Match(ev, "ctrl+c") && selected:
		return copyClear
	}
	return toXterm
}

// domKeys are the keys of a KeyboardEvent's code that the window's
// shortcuts and keyAction name, but letters and digits.
var domKeys = map[string]ui.Key{
	"Backquote": ui.KeyBackquote, "BracketLeft": ui.KeyBracketLeft, "BracketRight": ui.KeyBracketRight, "Comma": ui.KeyComma,
	"Period": ui.KeyPeriod, "Slash": ui.KeySlash, "Semicolon": ui.KeySemicolon, "Quote": ui.KeyQuote, "Backslash": ui.KeyBackslash,
	"Minus": ui.KeyMinus, "Equal": ui.KeyEqual, "ArrowLeft": ui.KeyLeft, "ArrowRight": ui.KeyRight, "ArrowUp": ui.KeyUp,
	"ArrowDown": ui.KeyDown, "Insert": ui.KeyInsert, "Enter": ui.KeyEnter, "Escape": ui.KeyEscape, "Tab": ui.KeyTab,
}

// domEvent is a KeyboardEvent as MyGo's browser backend tells one: a
// letter by what it types, else by its place (a layout of other letters,
// as Cyrillic, falls back to it, as keybindings.ts's matches does), and on
// a Mac Command as Control and Control as Super.
func domEvent(key, code string, ctrl, meta, alt, shift, mac bool) ui.KeyEvent {
	var ev ui.KeyEvent
	switch c := key[0]; {
	case len(key) == 1 && c >= 'a' && c <= 'z':
		ev.Key = ui.KeyA + ui.Key(c-'a')
	case len(key) == 1 && c >= 'A' && c <= 'Z':
		ev.Key = ui.KeyA + ui.Key(c-'A')
	case len(code) == 4 && code[:3] == "Key":
		ev.Key = ui.KeyA + ui.Key(code[3]-'A')
	case len(code) == 6 && code[:5] == "Digit":
		ev.Key = ui.Key0 + ui.Key(code[5]-'0')
	default:
		ev.Key = domKeys[code]
	}
	if mac {
		ctrl, meta = meta, ctrl
	}
	for _, m := range []struct {
		on  bool
		mod ui.Modifiers
	}{{ctrl, ui.Ctrl}, {meta, ui.Super}, {alt, ui.Alt}, {shift, ui.Shift}} {
		if m.on {
			ev.Mods |= m.mod
		}
	}
	return ev
}

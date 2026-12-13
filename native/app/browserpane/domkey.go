package browserpane

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// domKey is a key as the page's KeyboardEvent names it, which the node's
// browser takes (key, code and the legacy keyCode).
type domKey struct {
	key, code string
	keyCode   uint32
}

// named are the keys that are not letters or digits, with the
// KeyboardEvent's key, code and keyCode of each.
var named = map[ui.Key]domKey{
	ui.KeyEnter: {"Enter", "Enter", 13}, ui.KeyBackspace: {"Backspace", "Backspace", 8}, ui.KeyTab: {"Tab", "Tab", 9},
	ui.KeyEscape: {"Escape", "Escape", 27}, ui.KeyDelete: {"Delete", "Delete", 46}, ui.KeySpace: {" ", "Space", 32},
	ui.KeyInsert: {"Insert", "Insert", 45}, ui.KeyHome: {"Home", "Home", 36}, ui.KeyEnd: {"End", "End", 35},
	ui.KeyPageUp: {"PageUp", "PageUp", 33}, ui.KeyPageDown: {"PageDown", "PageDown", 34},
	ui.KeyLeft: {"ArrowLeft", "ArrowLeft", 37}, ui.KeyUp: {"ArrowUp", "ArrowUp", 38}, ui.KeyRight: {"ArrowRight", "ArrowRight", 39}, ui.KeyDown: {"ArrowDown", "ArrowDown", 40},
	ui.KeyMinus: {"-", "Minus", 189}, ui.KeyEqual: {"=", "Equal", 187}, ui.KeyComma: {",", "Comma", 188}, ui.KeyPeriod: {".", "Period", 190},
	ui.KeySlash: {"/", "Slash", 191}, ui.KeySemicolon: {";", "Semicolon", 186}, ui.KeyQuote: {"'", "Quote", 222},
	ui.KeyBracketLeft: {"[", "BracketLeft", 219}, ui.KeyBracketRight: {"]", "BracketRight", 221}, ui.KeyBackslash: {"\\", "Backslash", 220}, ui.KeyBackquote: {"`", "Backquote", 192},
}

// special are the keys the page takes whatever is held with them (SPECIAL_KEYS);
// a key besides is the page's only with Ctrl, Alt or Command held, else it
// is text, which goes in as typed.
var special = map[ui.Key]bool{
	ui.KeyEnter: true, ui.KeyBackspace: true, ui.KeyTab: true, ui.KeyEscape: true, ui.KeyDelete: true,
	ui.KeyUp: true, ui.KeyDown: true, ui.KeyLeft: true, ui.KeyRight: true,
	ui.KeyHome: true, ui.KeyEnd: true, ui.KeyPageUp: true, ui.KeyPageDown: true,
}

// domKeyOf names a key as the page's KeyboardEvent does, ok false for one
// it has no name for here.
func domKeyOf(k ui.Key, shift bool) (domKey, bool) {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		letter := string(rune('a' + k - ui.KeyA))
		if shift {
			letter = strings.ToUpper(letter)
		}
		return domKey{letter, "Key" + strings.ToUpper(letter), uint32('A' + k - ui.KeyA)}, true
	case k >= ui.Key0 && k <= ui.Key9:
		d := strconv.Itoa(int(k - ui.Key0))
		return domKey{d, "Digit" + d, uint32('0' + k - ui.Key0)}, true
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		f := strconv.Itoa(int(k-ui.KeyF1) + 1)
		return domKey{"F" + f, "F" + f, uint32(111 + k - ui.KeyF1 + 1)}, true
	}
	d, ok := named[k]
	return d, ok
}

// cdpModifiers are the modifiers held as the node's browser has them: 1
// Alt, 2 Ctrl, 4 Meta, 8 Shift.
func cdpModifiers(m ui.Modifiers) uint32 {
	var out uint32
	for _, b := range []struct {
		held ui.Modifiers
		bit  uint32
	}{{ui.Alt, 1}, {ui.Ctrl, 2}, {ui.Super, 4}, {ui.Shift, 8}} {
		if m&b.held != 0 {
			out |= b.bit
		}
	}
	return out
}

// keyForPage says a key is the page's, not text to type (forwardKey): the
// key and what is held with it, and whether it goes down, for Command or
// Ctrl+V, which pastes, is left to the field.
func keyForPage(k ui.Key, mods ui.Modifiers, down bool) (domKey, bool) {
	if down && mods&ui.Cmd != 0 && k == ui.KeyV {
		return domKey{}, false
	}
	if !special[k] && mods&(ui.Ctrl|ui.Super|ui.Alt) == 0 {
		return domKey{}, false
	}
	return domKeyOf(k, mods&ui.Shift != 0)
}

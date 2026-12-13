package terminal

import "testing"

// key is a KeyboardEvent going down as keyHandler.test.ts makes them.
type key struct {
	key, code                string
	ctrl, meta, alt, shift   bool
	up                       bool
	selected, canFind, onMac bool
}

func (k key) action() keyAct {
	code := k.code
	if code == "" && len(k.key) == 1 {
		code = "Key" + string(k.key[0]&^0x20)
	} else if code == "" {
		code = k.key
	}
	return keyAction(domEvent(k.key, code, k.ctrl, k.meta, k.alt, k.shift, k.onMac), !k.up, k.onMac, k.selected, k.canFind)
}

func check(t *testing.T, name string, cases map[keyAct][]key) {
	for want, keys := range cases {
		for _, k := range keys {
			if got := k.action(); got != want {
				t.Errorf("%s: %+v is %d, want %d", name, k, got, want)
			}
		}
	}
}

// keyHandler.test.ts: delegates Ctrl+V, Ctrl+Shift+V, and Shift+Insert to
// browser paste on non-Mac, a layout of other letters by the key's place.
func TestPasteKeys(t *testing.T) {
	check(t, "paste", map[keyAct][]key{browserPaste: {
		{key: "v", ctrl: true, canFind: true},
		{key: "V", ctrl: true, shift: true, canFind: true},
		{key: "Insert", shift: true, canFind: true},
		{key: "м", code: "KeyV", ctrl: true, canFind: true},
	}})
}

// keyHandler.test.ts: handles Ctrl+C and Ctrl+Shift+C based on selection on
// non-Mac.
func TestCopyKeys(t *testing.T) {
	check(t, "copy", map[keyAct][]key{
		copyClear:     {{key: "c", ctrl: true, selected: true, canFind: true}},
		toXterm:       {{key: "c", ctrl: true, canFind: true}},
		copySelection: {{key: "C", ctrl: true, shift: true, selected: true, canFind: true}},
		consume:       {{key: "C", ctrl: true, shift: true, canFind: true}},
	})
}

// keyHandler.test.ts: keeps macOS native Cmd shortcuts and Ctrl control
// keys untouched.
func TestMacKeys(t *testing.T) {
	check(t, "mac", map[keyAct][]key{
		toXterm: {
			{key: "v", ctrl: true, selected: true, canFind: true, onMac: true},
			{key: "c", ctrl: true, selected: true, canFind: true, onMac: true},
			{key: "C", ctrl: true, shift: true, selected: true, canFind: true, onMac: true},
		},
		find: {{key: "f", meta: true, selected: true, canFind: true, onMac: true}},
	})
}

// keyHandler.test.ts: handles the find shortcut and ignores keyup and
// AltGr.
func TestFindAndIgnoredKeys(t *testing.T) {
	check(t, "find", map[keyAct][]key{
		find: {{key: "F", ctrl: true, shift: true, canFind: true}},
		toXterm: {
			{key: "F", ctrl: true, shift: true},
			{key: "v", ctrl: true, up: true, canFind: true},
			{key: "v", ctrl: true, alt: true, canFind: true},
		},
	})
}

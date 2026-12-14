package keys

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
)

// The table of the actions keys do, VS Code's and huncrow's keymap without
// their "when" expressions: every action with its default keys and where it
// works, and the user's changes laid over the defaults.
//
// An action is a command of the window's (a row of Bindings for each of its
// default keys), or one a view matches itself (When InEditor: the editor's
// quote of the selection), or a command of MyGo's editor (a row of
// editorCommands, whose default keys are those of MyGo's own table). Adding
// one is a row in one of the two tables; a menu or a palette item shows its
// keys with KeysOf.
//
// A change of the user's (settings.Keybinding) gives an action its keys in
// place of the defaults: the keys of its changes, none when they are "".
// Two actions whose keys are the same are in conflict where both work: the
// first in the table takes the keys there, as the window's shortcuts go
// before the editor's own, and those before MyGo's table, which keeps what
// a key did before the table was one; the other has Lost them.

// place is where the focus is, which decides the keys that work.
type place uint8

const (
	elsewhere place = iota
	inEditor
	inTerminal
	inPDF
)

// Action is something keys do.
type Action struct {
	ID    Command
	Title string
	// Group is the group the settings list it in.
	Group string
	When  When
	// Defaults are its keys but for the user's changes.
	Defaults []string
	// Editor is the command of MyGo's editor the action is, which the
	// editor runs for the keys it is given (EditorBindings); NoCommand for
	// the window's and the views' own.
	Editor editor.Command
}

// Key is keys of an action, as the table in use has them.
type Key struct {
	Action *Action
	Keys   string
	// Lost is the action that takes the keys first where both work, nil for
	// none.
	Lost *Action
}

// works reports whether the keys run the action where the focus is: an
// editor keeps the keys that type and those the window leaves it
// (editorKeys), a terminal outside a Mac its control characters.
func (k *Key) works(p place) bool {
	switch k.Action.When {
	case InEditor:
		return p == inEditor
	case InTerminal:
		if p != inTerminal {
			return false
		}
	case NotTerminal:
		if p == inTerminal {
			return false
		}
	case InPDF:
		return p == inPDF
	}
	switch p {
	case inEditor:
		return !editorKeeps(k.Keys)
	case inTerminal:
		return !terminalOwns(k.Keys)
	case inPDF:
		return !pdfKeeps(k.Keys)
	}
	return true
}

// overlap reports whether two keys both work somewhere.
func overlap(a, b *Key) bool {
	for _, p := range []place{elsewhere, inEditor, inTerminal, inPDF} {
		if a.works(p) && b.works(p) {
			return true
		}
	}
	return false
}

// Table is the actions and their keys with the user's changes.
type Table struct {
	Actions []*Action
	user    []settings.Keybinding
	byID    map[Command]*Action
	keys    map[Command][]*Key
	// same are the keys by their canonical form (canon).
	same map[string][]*Key
	// window are the keys of the window's actions and the views' own.
	window []*Key
}

// table is the table in use: Root keeps it following the user's changes.
var table = ui.NewSignalFunc(build(nil), nil)

// Current is the table in use, which a binding reading it follows.
func Current() *Table { return table.Get() }

// use takes the user's changes into the table, unless it has them.
func use(user []settings.Keybinding) {
	if !slices.Equal(user, table.Peek().user) {
		table.Set(build(user))
	}
}

// build lays the user's changes over the defaults.
func build(user []settings.Keybinding) *Table {
	t := &Table{user: user, byID: map[Command]*Action{}, keys: map[Command][]*Key{}, same: map[string][]*Key{}}
	for _, b := range Bindings {
		a, ok := t.byID[b.Command]
		if !ok {
			a = &Action{ID: b.Command, Title: b.Title, Group: b.Group, When: b.When}
			t.byID[a.ID] = a
			t.Actions = append(t.Actions, a)
		}
		if b.Keys != "" {
			a.Defaults = append(a.Defaults, b.Keys)
		}
	}
	// The first actions are the window's and the views' own.
	windowActions := len(t.Actions)
	defaults := editorDefaults()
	for _, c := range editorCommands {
		a := &Action{ID: editorID(c.cmd), Title: c.title, Group: menuLabel(c.menu), When: InEditor, Defaults: defaults[c.cmd], Editor: c.cmd}
		t.byID[a.ID] = a
		t.Actions = append(t.Actions, a)
	}
	custom := map[Command][]string{}
	for _, u := range user {
		keys := custom[Command(u.Command)]
		if u.Key != "" {
			keys = append(keys, u.Key)
		}
		custom[Command(u.Command)] = keys
	}
	for i, a := range t.Actions {
		keys, ok := custom[a.ID]
		if !ok {
			keys = a.Defaults
		}
		for _, ks := range keys {
			k := &Key{Action: a, Keys: ks}
			c := canon(ks)
			if j := slices.IndexFunc(t.same[c], func(o *Key) bool { return overlap(o, k) }); j >= 0 {
				k.Lost = t.same[c][j].Action
			}
			t.same[c] = append(t.same[c], k)
			t.keys[a.ID] = append(t.keys[a.ID], k)
			if i < windowActions {
				t.window = append(t.window, k)
			}
		}
	}
	return t
}

// Action is the action of an id, nil for none.
func (t *Table) Action(id Command) *Action { return t.byID[id] }

// Keys are the keys of an action in use, in order.
func (t *Table) Keys(id Command) []*Key { return t.keys[id] }

// Changed reports whether the user changed the keys of an action.
func (t *Table) Changed(id Command) bool {
	return slices.ContainsFunc(t.user, func(u settings.Keybinding) bool { return Command(u.Command) == id })
}

// User are the user's changes the table has.
func (t *Table) User() []settings.Keybinding { return t.user }

// Conflicts are the actions whose keys are the same as an action's and
// work where its do, each once.
func (t *Table) Conflicts(id Command) []*Action {
	var out []*Action
	for _, k := range t.keys[id] {
		for _, o := range t.same[canon(k.Keys)] {
			if o.Action.ID != id && overlap(o, k) && !slices.Contains(out, o.Action) {
				out = append(out, o.Action)
			}
		}
	}
	return out
}

// ConflictsWith are the actions that would be in conflict with an action of
// the keys given.
func (t *Table) ConflictsWith(id Command, keys string) []*Action {
	k := &Key{Action: t.byID[id], Keys: keys}
	var out []*Action
	for _, o := range t.same[canon(keys)] {
		if o.Action.ID != id && overlap(o, k) && !slices.Contains(out, o.Action) {
			out = append(out, o.Action)
		}
	}
	return out
}

// Set are the user's changes with an action's keys set: keys, or none for
// "". The actions it is in conflict with lose the keys.
func (t *Table) Set(id Command, keys string) []settings.Keybinding {
	out := without(t.user, id)
	for _, o := range t.ConflictsWith(id, keys) {
		var left []string
		for _, k := range t.keys[o.ID] {
			if canon(k.Keys) != canon(keys) {
				left = append(left, k.Keys)
			}
		}
		out = append(without(out, o.ID), change(o, left)...)
	}
	var mine []string
	if keys != "" {
		mine = []string{keys}
	}
	return append(out, change(t.byID[id], mine)...)
}

// Restore are the user's changes without those of an action.
func (t *Table) Restore(id Command) []settings.Keybinding { return without(t.user, id) }

func without(user []settings.Keybinding, id Command) []settings.Keybinding {
	return slices.DeleteFunc(slices.Clone(user), func(u settings.Keybinding) bool { return Command(u.Command) == id })
}

// change are the changes giving an action keys: none when they are its
// defaults, one of "" when they are none.
func change(a *Action, keys []string) []settings.Keybinding {
	if slices.EqualFunc(keys, a.Defaults, func(x, y string) bool { return canon(x) == canon(y) }) {
		return nil
	}
	if len(keys) == 0 {
		keys = []string{""}
	}
	out := make([]settings.Keybinding, len(keys))
	for i, k := range keys {
		out[i] = settings.Keybinding{Key: k, Command: string(a.ID), When: whenNames[a.When]}
	}
	return out
}

// KeysOf are the keys of an action that run it, as menus show them: the
// first not lost to another action, "" for none.
func KeysOf(id Command) string {
	for _, k := range Current().keys[id] {
		if k.Lost == nil {
			return k.Keys
		}
	}
	return ""
}

// Matches reports whether a key event is one of an action's keys that run
// it, of one stroke.
func Matches(ev ui.KeyEvent, id Command) bool {
	return slices.ContainsFunc(Current().keys[id], func(k *Key) bool {
		return k.Lost == nil && !strings.Contains(k.Keys, " ") && Match(ev, k.Keys)
	})
}

// Stroke is the keys that run an action as MyGo names them, for a menu
// item's Shortcut: KeysOf, when they are one stroke.
func Stroke(id Command) (ui.Modifiers, ui.Key, bool) {
	k := KeysOf(id)
	if k == "" || strings.Contains(k, " ") {
		return 0, 0, false
	}
	mods, key := combo(k)
	return mods, key, true
}

// Has reports whether one of the strokes of the keys is stroke, as Record
// writes one.
func (k *Key) Has(stroke string) bool { return slices.Contains(strings.Fields(canon(k.Keys)), stroke) }

// canon writes keys as Record does, so that keys of the same strokes are
// the same: "ctrl+g" is "mod+g" outside a Mac.
func canon(keys string) string {
	strokes := strings.Fields(keys)
	for i, st := range strokes {
		strokes[i] = keysOf(combo(st))
	}
	return strings.Join(strokes, " ")
}

// Record is a stroke of a key event as keys write it, "" for a key keys
// have no name for or a modifier alone.
func Record(ev ui.KeyEvent) string {
	if keyName(ev.Key) == "" {
		return ""
	}
	return keysOf(ev.Mods&(ui.Ctrl|ui.Super|ui.Alt|ui.Shift), ev.Key)
}

// browserKeys are the keys a browser keeps to itself, its windows' and
// tabs', and on a Mac also these of macBrowserKeys.
var browserKeys, macBrowserKeys = []string{"mod+n", "mod+t", "mod+w", "mod+shift+n", "mod+shift+t", "mod+shift+w", "ctrl+tab", "ctrl+shift+tab"},
	[]string{"mod+q", "mod+shift+[", "mod+shift+]"}

// BrowserTakes reports whether a browser may keep one of the strokes of keys
// to itself.
func BrowserTakes(keys string) bool {
	list := browserKeys
	if mac {
		list = append(slices.Clip(list), macBrowserKeys...)
	}
	return slices.ContainsFunc(strings.Fields(keys), func(st string) bool {
		return slices.ContainsFunc(list, func(b string) bool { return canon(b) == canon(st) })
	})
}

// Chords reports whether an action takes keys of two strokes: MyGo's editor
// does, the window's shortcuts take one.
func (a *Action) Chords() bool { return a.Editor != editor.NoCommand }

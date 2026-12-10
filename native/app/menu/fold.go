package menu

import "github.com/egoist/mygo/ui"

// Node is a line of a menu of entries E: one entry, or a submenu of entries
// that gives way to its entry when it has only one and shows nothing when it
// has none, so a menu stays short and never has a submenu of one item.
type Node[E any] struct {
	entry E
	// Label and Icon are the submenu's own; subs are its entries, none for
	// a Node of one entry.
	Label string
	Icon  *ui.SVG
	subs  []E
	one   bool
}

// Entry is a line of the menu that is a single entry.
func Entry[E any](e E) Node[E] { return Node[E]{entry: e, one: true} }

// Entries are lines of the menu that are single entries each.
func Entries[E any](entries ...E) []Node[E] {
	nodes := make([]Node[E], len(entries))
	for i, e := range entries {
		nodes[i] = Entry(e)
	}
	return nodes
}

// Fold is a submenu of entries: they show in a submenu of its own for two or
// more, in its place for one, and not at all for none.
func Fold[E any](label string, ic *ui.SVG, entries ...E) Node[E] {
	return Node[E]{Label: label, Icon: ic, subs: entries}
}

// Lay puts the groups of nodes in a menu: a separator between the groups
// that have lines, none at its ends. item draws an entry, sub a submenu of
// the entries given.
func Lay[E any](groups [][]Node[E], separator func(), item func(E), sub func(label string, ic *ui.SVG, entries []E)) {
	first := true
	for _, g := range groups {
		lines := 0
		for _, n := range g {
			if !n.one && len(n.subs) == 0 {
				continue
			}
			if lines == 0 && !first {
				separator()
			}
			lines++
			switch {
			case n.one:
				item(n.entry)
			case len(n.subs) == 1:
				item(n.subs[0])
			default:
				sub(n.Label, n.Icon, n.subs)
			}
		}
		if lines > 0 {
			first = false
		}
	}
}

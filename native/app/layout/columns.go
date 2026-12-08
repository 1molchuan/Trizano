package layout

import (
	"slices"
)

// Kind is a side pane of a session.
type Kind string

const (
	Tasks     Kind = "tasks"
	Terminal  Kind = "terminal"
	Diff      Kind = "diff"
	Files     Kind = "files"
	Knowledge Kind = "knowledge"
	Sidechat  Kind = "sidechat"
	Services  Kind = "services"
	Browser   Kind = "browser"
)

// Kinds are the panes, in the order the page lists them.
var Kinds = []Kind{Tasks, Terminal, Diff, Files, Knowledge, Sidechat, Services, Browser}

// MaxColumns is how many columns the panes sit in: one, with a second only
// when asked for.
const MaxColumns = 2

// Column is a stack of tabs. Its panes are its tabs, in order, Active the one
// it shows. Width is in DIPs, 0 until the column is resized (the default is
// derived from the room). ID (0 or 1) tells the columns apart as they come and
// go, so the panes of one stay mounted when the other closes.
type Column struct {
	ID     int
	Panes  []Kind
	Active Kind
	Width  float64
}

// PaneLayout is the columns of a session's panes. Maximized is the pane whose
// column covers the chat, or "". LastColumn is the one panes open in.
//
// A layout is never changed once made; a change makes a new one.
type PaneLayout struct {
	Columns    []Column
	Maximized  Kind
	LastColumn int
}

// EmptyLayout has no panes.
var EmptyLayout = PaneLayout{}

// ColumnOf is the index of the column holding kind, or -1.
func ColumnOf(l PaneLayout, kind Kind) int {
	return slices.IndexFunc(l.Columns, func(c Column) bool { return slices.Contains(c.Panes, kind) })
}

// IsOpen reports whether the layout has kind.
func IsOpen(l PaneLayout, kind Kind) bool { return ColumnOf(l, kind) != -1 }

// LatestPane is the pane asked for last: the tab shown by the column panes
// last went to; "" with none open.
func LatestPane(l PaneLayout) Kind {
	if l.LastColumn >= len(l.Columns) {
		return ""
	}
	return l.Columns[l.LastColumn].Active
}

// CanMoveToOtherColumn reports whether kind can go to a column of its own,
// beside the one it shares, or to the other one.
func CanMoveToOtherColumn(l PaneLayout, kind Kind) bool {
	return len(l.Columns) == MaxColumns || len(l.Columns[ColumnOf(l, kind)].Panes) > 1
}

// withPane is the column with kind as its last tab, shown.
func withPane(c Column, kind Kind) Column {
	c.Panes = append(slices.Clone(c.Panes), kind)
	c.Active = kind
	return c
}

// withoutPane is the column without kind; closing the tab it shows shows the
// one after it, or the one before at the end.
func withoutPane(c Column, kind Kind) Column {
	i := slices.Index(c.Panes, kind)
	c.Panes = slices.Delete(slices.Clone(c.Panes), i, i+1)
	if c.Active == kind {
		c.Active = c.Panes[min(i, len(c.Panes)-1)]
	}
	return c
}

// newColumn is a column beside the others, of which there is at most one.
func newColumn(kind Kind, others []Column) Column {
	id := 0
	if slices.ContainsFunc(others, func(c Column) bool { return c.ID == 0 }) {
		id = 1
	}
	return Column{ID: id, Panes: []Kind{kind}, Active: kind}
}

// replaceColumn is the columns with the one at i replaced.
func replaceColumn(columns []Column, i int, c Column) []Column {
	out := slices.Clone(columns)
	out[i] = c
	return out
}

// Placed is the layout with kind shown: the tab it has, or a new one of the
// column last used.
func Placed(l PaneLayout, kind Kind) PaneLayout {
	if at := ColumnOf(l, kind); at != -1 {
		c := l.Columns[at]
		c.Active = kind
		return PaneLayout{replaceColumn(l.Columns, at, c), l.Maximized, at}
	}
	if len(l.Columns) == 0 {
		return PaneLayout{[]Column{newColumn(kind, nil)}, l.Maximized, 0}
	}
	return PaneLayout{replaceColumn(l.Columns, l.LastColumn, withPane(l.Columns[l.LastColumn], kind)), l.Maximized, l.LastColumn}
}

// Removed is the layout without kind; a column left empty goes.
func Removed(l PaneLayout, kind Kind) PaneLayout {
	at := ColumnOf(l, kind)
	if at == -1 {
		return l
	}
	left := len(l.Columns[at].Panes) == 1
	var columns []Column
	if left {
		columns = slices.Delete(slices.Clone(l.Columns), at, at+1)
	} else {
		columns = replaceColumn(l.Columns, at, withoutPane(l.Columns[at], kind))
	}
	shifted := l.LastColumn
	if left && at < l.LastColumn {
		shifted--
	}
	// A maximized column keeps covering the chat with the tab that takes the
	// closed one's place.
	maximized := l.Maximized
	if maximized == kind {
		maximized = ""
		if !left {
			maximized = columns[at].Active
		}
	}
	return PaneLayout{columns, maximized, max(0, min(shifted, len(columns)-1))}
}

// Moved is the layout with kind moved into a column of its own beside the one
// it shares, or into the other column, as its tab shown there.
func Moved(l PaneLayout, kind Kind) PaneLayout {
	if !CanMoveToOtherColumn(l, kind) {
		return l
	}
	if len(l.Columns) == 1 {
		return PaneLayout{[]Column{withoutPane(l.Columns[0], kind), newColumn(kind, l.Columns)}, l.Maximized, 1}
	}
	from := ColumnOf(l, kind)
	var columns []Column
	for j, c := range l.Columns {
		switch {
		case j != from:
			columns = append(columns, withPane(c, kind))
		case len(c.Panes) > 1:
			columns = append(columns, withoutPane(c, kind))
		}
	}
	return PaneLayout{columns, l.Maximized, slices.IndexFunc(columns, func(c Column) bool { return slices.Contains(c.Panes, kind) })}
}

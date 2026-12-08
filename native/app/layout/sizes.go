package layout

import "math"

// The pane area's sizes (web/src/components/panes/paneSizes.ts): whether the
// columns dock beside the chat and how wide they are, kept pure so the drags
// can be tested without a layout. Widths are in DIPs.
const (
	// ColumnMin is the least a column of panes keeps: a terminal of about
	// forty columns, or a file tree beside its file.
	ColumnMin = 320
	// ChatMin is the least the chat keeps beside docked columns: a message
	// and the composer stay usable.
	ChatMin = 360
	// DockMin is the least room for the chat and the panes in which the
	// panes dock beside the chat rather than float over it.
	DockMin = 900
	// columnShare is the share of the room a column takes until it is
	// resized: the chat keeps the larger part.
	columnShare = 0.45
)

func sum(xs []float64) float64 {
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t
}

// Docks reports whether columns columns dock beside the chat in main DIPs:
// from DockMin on, when each gets ColumnMin and the chat ChatMin.
func Docks(columns int, main float64) bool {
	return main >= DockMin && ColumnRoom(columns, main) >= float64(columns)*ColumnMin
}

// ColumnRoom is the room the columns may take of main DIPs: all but the
// chat's ChatMin and a 1 DIP line per column.
func ColumnRoom(columns int, main float64) float64 { return main - ChatMin - float64(columns) }

// ColumnWidths are the columns' widths: as set or columnShare of the room
// split evenly, at least ColumnMin each, narrowed from the left to leave the
// chat ChatMin.
func ColumnWidths(columns []Column, main float64) []float64 {
	room := ColumnRoom(len(columns), main)
	wanted := make([]float64, len(columns))
	for i, c := range columns {
		w := c.Width
		if w == 0 {
			w = math.Round(main * columnShare / float64(len(columns)))
		}
		wanted[i] = max(ColumnMin, w)
	}
	over := sum(wanted) - room
	for i, w := range wanted {
		cut := max(0, min(over, w-ColumnMin))
		over -= cut
		wanted[i] = w - cut
	}
	return wanted
}

// DragColumn is the widths after dragging the line on column i's left by
// delta DIPs (left is negative, widening it). Widening takes the chat's
// spare room first, then narrows the columns to its left, nearest first, none
// under ColumnMin; narrowing stops at ColumnMin and gives the room to the
// chat.
func DragColumn(widths []float64, i int, delta, room float64) []float64 {
	next := append([]float64(nil), widths...)
	if delta >= 0 {
		next[i] = min(widths[i], max(ColumnMin, widths[i]-delta))
		return next
	}
	want := -delta
	gained := min(want, max(0, room-sum(widths)))
	want -= gained
	for j := i - 1; j >= 0 && want > 0; j-- {
		cut := min(want, max(0, next[j]-ColumnMin))
		next[j] -= cut
		want -= cut
		gained += cut
	}
	next[i] = widths[i] + gained
	return next
}

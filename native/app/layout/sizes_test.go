package layout

import "testing"

// The cases of web/src/components/panes/paneSizes.test.ts.
func TestPaneSizes(t *testing.T) {
	column := func(width float64) Column { return Column{Active: Files, Width: width} }

	t.Run("docks one column from DockMin on, as on a 1280 laptop with the sidebar open", func(t *testing.T) {
		eq(t, Docks(1, DockMin-1), false)
		eq(t, Docks(1, DockMin), true)
		eq(t, Docks(1, 1280-256-44), true)
	})
	t.Run("docks two columns only where each gets ColumnMin beside the chat's ChatMin", func(t *testing.T) {
		least := float64(ChatMin + 2*(ColumnMin+1))
		eq(t, Docks(2, least-1), false)
		eq(t, Docks(2, least), true)
	})
	t.Run("narrows from the left to leave the chat its room", func(t *testing.T) {
		widths := ColumnWidths([]Column{column(600), column(600)}, 1400)
		eq(t, sum(widths), ColumnRoom(2, 1400))
		eq(t, widths, []float64{438, 600})
	})
	t.Run("widens the second column from the first once the chat is at its least", func(t *testing.T) {
		eq(t, DragColumn([]float64{538, 500}, 1, -100, ColumnRoom(2, 1400)), []float64{438, 600})
	})
	t.Run("takes the chat's spare room before the columns to the left", func(t *testing.T) {
		eq(t, DragColumn([]float64{300, 300}, 1, -100, 1000), []float64{300, 400})
		eq(t, DragColumn([]float64{400, 400}, 1, -500, 1000), []float64{ColumnMin, 400 + 200 + 80})
	})
	t.Run("stops widening when every column to the left is at its least", func(t *testing.T) {
		eq(t, DragColumn([]float64{ColumnMin, 500}, 1, -200, ColumnMin+500), []float64{ColumnMin, 500})
	})
	t.Run("widens the first column only into the chat's room", func(t *testing.T) {
		eq(t, DragColumn([]float64{400, 400}, 0, -300, 1000), []float64{600, 400})
	})
	t.Run("narrows down to ColumnMin and gives the room back", func(t *testing.T) {
		eq(t, DragColumn([]float64{400, 400}, 1, 500, 1000), []float64{400, ColumnMin})
	})
}

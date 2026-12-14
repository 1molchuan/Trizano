//go:build !js

package docx

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

const (
	// minTableColW keeps narrow columns readable and triggers horizontal scroll
	// rather than crushing cells into one character per line.
	minTableColW float32 = 64
	// tableCellPadX and tableCellPadY match Markdown's comfortable cell padding.
	tableCellPadX float32 = 10
	tableCellPadY float32 = 6
)

var (
	tableOuter = s.Of(s.Width(s.Fill), s.Margin(6, 0), s.Overflow(s.ScrollX))
	tableGrid  = s.Of(
		s.Gap(1),
		s.Background(theme.Divider),
		s.BorderWidth(1),
		s.BorderColor(theme.Divider),
		s.Radius(theme.RadiusMD),
		s.Overflow(s.Clip),
	)
	tableCellBase = s.Of(
		s.Padding(tableCellPadY, tableCellPadX),
		s.Gap(4),
		s.MinWidth(0),
	)
)

func (v *viewer) renderTable(tbl *Table, availW float32) {
	numCols := len(tbl.ColWidths)
	if numCols == 0 || len(tbl.Rows) == 0 {
		return
	}

	colW := make([]float32, numCols)
	var naturalTotal float32 = float32(numCols + 1) // 1 DIP borders & gaps
	for i, w := range tbl.ColWidths {
		if w < minTableColW {
			w = minTableColW
		}
		colW[i] = w
		naturalTotal += w
	}

	fixedTracks := make([]s.Track, numCols)
	frTracks := make([]s.Track, numCols)
	for i, w := range colW {
		fixedTracks[i] = s.Fixed(w)
		frTracks[i] = s.Fr(w).Min(minTableColW)
	}
	fixedTrackList := s.Tracks(fixedTracks...)
	frTrackList := s.Tracks(frTracks...)

	// Track occupied grid slots so ragged Word tables never expose raw divider blocks.
	numRows := len(tbl.Rows)
	occupied := make([][]bool, numRows)
	for r := range numRows {
		occupied[r] = make([]bool, numCols)
	}

	ui.Box().Style(tableOuter).Children(func() {
		ui.Box().Style(tableGrid, s.Dynamic(func() s.Attr {
			w := availW
			if w <= 0 {
				w = v.contentWidth.Get()
			}
			if naturalTotal > w {
				return s.Of(s.Width(naturalTotal), s.Columns(fixedTrackList))
			}
			// Explicit DIP width is required because tableOuter uses ScrollX, where Width(Fill) shrinks to fit.
			return s.Of(s.Width(w), s.Columns(frTrackList))
		})).Children(func() {
			for rIdx, row := range tbl.Rows {
				for cIdx := range row.Cells {
					cell := &row.Cells[cIdx]
					if cell.Covered || cell.Col >= numCols {
						continue
					}
					cSpan := min(max(cell.ColSpan, 1), numCols-cell.Col)
					rSpan := min(max(cell.RowSpan, 1), numRows-rIdx)
					for rr := rIdx; rr < rIdx+rSpan; rr++ {
						for cc := cell.Col; cc < cell.Col+cSpan; cc++ {
							occupied[rr][cc] = true
						}
					}

					var cellEstW float32
					for cc := cell.Col; cc < cell.Col+cSpan; cc++ {
						cellEstW += colW[cc]
					}
					if naturalTotal <= availW && naturalTotal > 0 {
						cellEstW = cellEstW * availW / naturalTotal
					}
					innerW := max(float32(48), cellEstW-2*tableCellPadX)

					v.renderTableCell(cell, rIdx, cSpan, rSpan, row.Header, innerW)
				}
			}

			// Fill any uncovered slots in ragged rows with blank background cells.
			for rIdx := range numRows {
				for cIdx := range numCols {
					if occupied[rIdx][cIdx] {
						continue
					}
					ui.Box().Style(
						s.ColumnStart(cIdx+1), s.RowStart(rIdx+1),
						s.Background(s.Palette.Background),
					)
				}
			}
		})
	})
}

func (v *viewer) renderTableCell(cell *TableCell, rowIdx, colSpan, rowSpan int, isHeader bool, innerW float32) {
	just := s.Start
	switch cell.VAlign {
	case VAlignCenter:
		just = s.Center
	case VAlignBottom:
		just = s.End
	}
	shading := cell.Shading
	bgAttr := s.Background(func() s.Color {
		snap := v.themeSnap.Get()
		if shading != "" {
			if c, ok := resolveSurfaceColor("", shading, snap.dark); ok {
				return c
			}
		}
		if isHeader {
			return theme.InlineCode
		}
		return s.Palette.Background
	})

	cellBgColor := func() s.Color {
		snap := v.themeSnap.Get()
		if shading != "" {
			if c, ok := resolveSurfaceColor("", shading, snap.dark); ok {
				return c
			}
		}
		return snap.bg
	}

	ui.Column().Style(
		tableCellBase,
		s.ColumnStart(cell.Col+1),
		s.RowStart(rowIdx+1),
		s.ColumnSpan(colSpan),
		s.RowSpan(rowSpan),
		s.Justify(just),
		bgAttr,
	).Children(func() {
		for i := range cell.Blocks {
			b := &cell.Blocks[i]
			switch b.Kind {
			case BlockParagraph:
				v.renderParagraph(b.Paragraph, innerW, true, cellBgColor)
			case BlockTable:
				v.renderTable(b.Table, innerW)
			case BlockBreak:
				ui.Box().Style(breakRule)
			}
		}
	})
}

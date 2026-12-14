//go:build !js

package xlsx

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/xuri/excelize/v2"
)

// MaxFileBytes bounds the downloaded archive before parsing.
const MaxFileBytes = 32 << 20

// MaxRows bounds each displayed sheet and its retained row data.
const MaxRows = 100000

// MaxColumns bounds horizontal work and retained cells.
const MaxColumns = 256

// unzipLimit bounds the total expanded workbook.
const unzipLimit = 256 << 20

// xmlMemoryLimit spills larger sheet XML to excelize's temporary files.
const xmlMemoryLimit = 8 << 20

var errInvalid = errors.New("文件已损坏或不是 Excel 文件")
var errLegacy = errors.New("这是加密的或旧版 Excel 文件，无法预览")
var errLarge = errors.New("文件太大，无法预览")

type Cell struct {
	Text    string
	Style   int32
	Span    int16
	Right   bool
	Covered bool
}
type CellStyle struct {
	Bold             bool
	Foreground, Fill string
	Align            string
}
type Sheet struct {
	Name      string
	Rows      [][]Cell
	Widths    []float32
	Styles    map[int32]CellStyle
	Truncated bool
}

type sheetRef struct{ Name, Part string }

// Read opens only the selected visible sheet and closes excelize before returning.
// Rows supplies Excel-formatted cached values. The XML pass supplies metadata
// without GetCellStyle/GetCellFormula loading the complete sheet into a DOM.
func Read(ctx context.Context, data []byte, selected string) (sheet *Sheet, names []string, err error) {
	if len(data) > MaxFileBytes {
		return nil, nil, errLarge
	}
	if bytes.HasPrefix(data, []byte{0xd0, 0xcf, 0x11, 0xe0}) {
		return nil, nil, errLegacy
	}
	defer func() {
		if err != nil && !errors.Is(err, context.Canceled) && err != errLarge && err != errLegacy {
			err = errInvalid
		}
	}()
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: xmlMemoryLimit})
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
	}()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, err
	}
	refs, err := sheetParts(z)
	if err != nil {
		return nil, nil, err
	}
	part := ""
	visibleParts := map[string]string{}
	for _, ref := range refs {
		visible, e := f.GetSheetVisible(ref.Name)
		if e != nil {
			return nil, nil, e
		}
		if visible {
			names = append(names, ref.Name)
			visibleParts[ref.Name] = ref.Part
		}
	}
	if len(names) == 0 {
		return nil, nil, errInvalid
	}
	if selected == "" {
		selected = f.GetSheetName(f.GetActiveSheetIndex())
		if _, ok := visibleParts[selected]; !ok {
			selected = names[0]
		}
	}
	part = visibleParts[selected]
	if part == "" {
		return nil, nil, errInvalid
	}

	sheet = &Sheet{Name: selected, Styles: map[int32]CellStyle{}}
	if err = sheet.metadata(ctx, z, part, f); err != nil {
		return nil, nil, err
	}
	rows, err := f.Rows(selected)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if e := rows.Close(); err == nil {
			err = e
		}
	}()
	for r := 0; r < len(sheet.Rows) && rows.Next(); r++ {
		if err = ctx.Err(); err != nil {
			return nil, nil, err
		}
		values, e := rows.Columns()
		if e != nil {
			return nil, nil, e
		}
		cells := sheet.Rows[r]
		for c := range cells {
			if cells[c].Covered {
				cells[c].Text = ""
				continue
			}
			if c < len(values) && values[c] != "" {
				cells[c].Text = values[c]
			}
		}
	}
	if err = rows.Error(); err != nil {
		return nil, nil, err
	}
	return sheet, names, nil
}

func sheetParts(z *zip.Reader) ([]sheetRef, error) {
	var book struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	decode := func(name string, v any) error {
		r, e := z.Open(name)
		if e != nil {
			return e
		}
		defer r.Close()
		return xml.NewDecoder(r).Decode(v)
	}
	if err := decode("xl/workbook.xml", &book); err != nil {
		return nil, err
	}
	if err := decode("xl/_rels/workbook.xml.rels", &rels); err != nil {
		return nil, err
	}
	targets := map[string]string{}
	for _, rel := range rels.Items {
		if strings.HasPrefix(rel.Target, "/") {
			targets[rel.ID] = strings.TrimPrefix(path.Clean(rel.Target), "/")
		} else {
			targets[rel.ID] = path.Join("xl", rel.Target)
		}
	}
	refs := make([]sheetRef, len(book.Sheets))
	for i, s := range book.Sheets {
		refs[i] = sheetRef{s.Name, targets[s.ID]}
	}
	return refs, nil
}

type xmlCell struct {
	Ref     string `xml:"r,attr"`
	Style   int32  `xml:"s,attr"`
	Type    string `xml:"t,attr"`
	Formula string `xml:"f"`
	Value   string `xml:"v"`
	Inner   string `xml:",innerxml"`
}
type merge struct {
	Ref string `xml:"ref,attr"`
}

func (sht *Sheet) metadata(ctx context.Context, z *zip.Reader, part string, f *excelize.File) error {
	r, err := z.Open(part)
	if err != nil {
		return err
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	row := 0
	cols := 0
	widths := make([]float32, MaxColumns)
	for i := range widths {
		widths[i] = columnWidth(8.43)
	}
	var merges []merge
	// Feed Rows only bounded cells, so excess columns are never formatted or allocated.
	var bounded bytes.Buffer
	bounded.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	encoder := xml.NewEncoder(&bounded)
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if end, ok := tok.(xml.EndElement); ok && end.Name.Local == "row" && row <= MaxRows {
			if e = encoder.EncodeToken(xml.EndElement{Name: xml.Name{Local: "row"}}); e != nil {
				return e
			}
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch el.Name.Local {
		case "sheetFormatPr":
			for _, a := range el.Attr {
				if a.Name.Local == "defaultColWidth" {
					w, e := strconv.ParseFloat(a.Value, 64)
					if e != nil {
						return e
					}
					for i := range widths {
						widths[i] = columnWidth(w)
					}
				}
			}
		case "col":
			var col struct {
				Min   int     `xml:"min,attr"`
				Max   int     `xml:"max,attr"`
				Width float64 `xml:"width,attr"`
			}
			if e = d.DecodeElement(&col, &el); e != nil {
				return e
			}
			for c := max(1, col.Min); c <= min(MaxColumns, col.Max); c++ {
				if col.Width > 0 {
					widths[c-1] = columnWidth(col.Width)
				}
			}
		case "row":
			if e = ctx.Err(); e != nil {
				return e
			}
			row++
			for _, a := range el.Attr {
				if a.Name.Local == "r" {
					row, e = strconv.Atoi(a.Value)
					if e != nil {
						return e
					}
				}
			}
			if row < 1 {
				return errInvalid
			}
			if row > MaxRows {
				sht.Truncated = true
				if e = d.Skip(); e != nil {
					return e
				}
				continue
			}
			if e = encoder.EncodeToken(xml.StartElement{Name: xml.Name{Local: "row"}, Attr: []xml.Attr{{Name: xml.Name{Local: "r"}, Value: strconv.Itoa(row)}}}); e != nil {
				return e
			}
			for len(sht.Rows) < row {
				sht.Rows = append(sht.Rows, nil)
			}
		case "c":
			var cell xmlCell
			if e = d.DecodeElement(&cell, &el); e != nil {
				return e
			}
			c, _, e := excelize.CellNameToCoordinates(cell.Ref)
			if e != nil {
				return e
			}
			cols = max(cols, min(c, MaxColumns))
			if c > MaxColumns {
				continue
			}
			if row < 1 {
				return errInvalid
			}
			// Preserve values, cached formulas and inline strings for excelize's formatter.
			output := struct {
				XMLName xml.Name `xml:"c"`
				Ref     string   `xml:"r,attr"`
				Style   int32    `xml:"s,attr"`
				Type    string   `xml:"t,attr,omitempty"`
				Inner   string   `xml:",innerxml"`
			}{Ref: cell.Ref, Style: cell.Style, Type: cell.Type, Inner: cell.Inner}
			if e = encoder.Encode(output); e != nil {
				return e
			}
			cells := sht.Rows[row-1]
			for len(cells) < c {
				cells = append(cells, Cell{Span: 1})
			}
			text := ""
			if cell.Formula != "" && cell.Value == "" {
				text = "=" + cell.Formula
			}
			cells[c-1] = Cell{Text: text, Style: cell.Style, Span: 1, Right: text == "" && (cell.Type == "" || cell.Type == "n" || cell.Type == "d")}
			sht.Rows[row-1] = cells
			cols = max(cols, c)
			if _, ok := sht.Styles[cell.Style]; !ok {
				style, e := f.GetStyle(int(cell.Style))
				if e != nil {
					return e
				}
				st := CellStyle{}
				if style.Font != nil {
					st.Bold = style.Font.Bold
					if style.Font.ColorIndexed < 0 {
						return errInvalid
					}
					st.Foreground = f.GetBaseColor(style.Font.Color, style.Font.ColorIndexed, style.Font.ColorTheme)
					if st.Foreground != "" {
						if _, e = s.ParseHex(st.Foreground); e != nil {
							return e
						}
						st.Foreground = strings.TrimPrefix(excelize.ThemeColor(st.Foreground, style.Font.ColorTint), "FF")
					}
				}
				if len(style.Fill.Color) > 0 {
					st.Fill = style.Fill.Color[0]
				}
				if style.Alignment != nil {
					st.Align = style.Alignment.Horizontal
				}
				if st.Fill != "" {
					if _, e = s.ParseHex(st.Fill); e != nil {
						return e
					}
				}
				sht.Styles[cell.Style] = st
			}
		case "mergeCell":
			var m merge
			if e = d.DecodeElement(&m, &el); e != nil {
				return e
			}
			merges = append(merges, m)
		}
	}
	if err = encoder.Flush(); err != nil {
		return err
	}
	bounded.WriteString("</sheetData></worksheet>")
	// Pkg is excelize's public XML part store, read by Rows before its disk spill.
	f.Pkg.Store(part, bounded.Bytes())
	for _, m := range merges {
		from, to, ok := strings.Cut(m.Ref, ":")
		if !ok {
			return errInvalid
		}
		c1, r1, e := excelize.CellNameToCoordinates(from)
		if e != nil {
			return e
		}
		c2, r2, e := excelize.CellNameToCoordinates(to)
		if e != nil {
			return e
		}
		c2, r2 = min(c2, MaxColumns), min(r2, len(sht.Rows))
		if c1 > c2 || r1 > r2 {
			continue
		}
		cols = max(cols, c2)
		for rr := r1; rr <= r2; rr++ {
			cells := sht.Rows[rr-1]
			for len(cells) < c2 {
				cells = append(cells, Cell{Span: 1})
			}
			for cc := c1; cc <= c2; cc++ {
				if rr == r1 && cc == c1 {
					cells[cc-1].Span = int16(c2 - c1 + 1)
				} else {
					cells[cc-1].Covered = true
					if rr == r1 {
						cells[cc-1].Span = 0
					}
				}
			}
			sht.Rows[rr-1] = cells
		}
	}
	sht.Widths = widths[:cols]
	return nil
}

func columnWidth(w float64) float32 { return float32(max(40, min(480, w*7+5))) }

func (sht *Sheet) cell(row, col int) Cell {
	if col >= len(sht.Rows[row]) {
		return Cell{Span: 1}
	}
	return sht.Rows[row][col]
}

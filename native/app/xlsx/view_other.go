//go:build !js

package xlsx

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	"github.com/xuri/excelize/v2"
)

var toolbar = s.Of(s.Height(36), s.NoShrink(true), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), theme.TextXS, s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
var gridCell = s.Of(theme.TextXS, s.NoShrink(true), s.Padding(0, 8), s.Justify(s.Center), s.Overflow(s.Clip), s.BorderWidth(0, 1, 1, 0), s.BorderColor(theme.Divider))
var sheetTab = s.Of(theme.Ghost, theme.ButtonXS, s.NoShrink(true), s.Radius(theme.RadiusMD), s.TextColor(theme.Subtle), s.Checked(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))

type selection struct {
	r0, c0, r1, c1 int
	active         bool
}

func View(act state.Actions, opts Options) {
	c := ui.Current()
	scope := act.Scope()
	current := ui.NewSignal[*Sheet](nil)
	failure := ui.NewSignal("")
	var data []byte
	var names []string
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	var load func(string, bool)
	load = func(name string, download bool) {
		cancel()
		failure.Set("")
		current.Set(nil)
		src := opts.Src()
		nextData := data
		var next *Sheet
		var nextNames []string
		cancel = scope.Do(func(ctx context.Context) error {
			if download {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
				if err != nil {
					return err
				}
				resp, err := act.Hub().HTTP.Do(req)
				if err != nil {
					return fmt.Errorf("读取文件失败：%w", err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					return fmt.Errorf("读取文件失败（HTTP %d）", resp.StatusCode)
				}
				size, _ := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
				if max(resp.ContentLength, size) > MaxFileBytes {
					return errLarge
				}
				nextData, err = io.ReadAll(io.LimitReader(resp.Body, MaxFileBytes+1))
				if err != nil {
					return fmt.Errorf("读取文件失败：%w", err)
				}
			}
			var err error
			next, nextNames, err = Read(ctx, nextData, name)
			return err
		}, func(err error) {
			if err != nil {
				failure.Set(err.Error())
				return
			}
			data = nextData
			names = nextNames
			current.Set(next)
		})
	}
	ui.Watch(opts.Version, func(int, int) { load("", true) })
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(toolbar).Children(func() {
			ui.Text(opts.Title).Style(s.SingleLine(true))
			ui.Text(func() string {
				sheet := current.Get()
				if sheet == nil {
					return ""
				}
				text := fmt.Sprintf("%d × %d", len(sheet.Rows), len(sheet.Widths))
				if sheet.Truncated {
					text += " · 只显示前 100,000 行"
				}
				return text
			}).Style(s.TextColor(theme.Subtle))
			ui.Box().Style(s.Grow(1))
			ui.Button(opts.FallbackLabel).Style(theme.Outline, theme.ButtonXS).OnClick(opts.Fallback)
		})
		ui.DynamicOn(failure.Get, func(msg string) {
			if msg != "" {
				panes.Empty(nil, msg, opts.FallbackLabel, opts.Fallback)
			}
		})
		ui.DynamicOn(current.Get, func(sheet *Sheet) {
			if sheet == nil {
				ui.Show(func() bool { return failure.Get() == "" }, func() { ui.Text("正在打开…").Style(theme.TextSM, s.Padding(16)) })
				return
			}
			sheetView(c, sheet)
			ui.Row().Style(s.NoShrink(true), s.Padding(4), s.Gap(2), s.Overflow(s.ScrollX)).Role(ui.RoleTabList).Label("工作表").Children(func() {
				for _, name := range names {
					ui.Button(name).Style(sheetTab).Role(ui.RoleTab).Checked(name == sheet.Name).OnClick(func() { load(name, false) })
				}
			})
		})
	})
}

func sheetView(c *ui.Context, sheet *Sheet) {
	sel := ui.NewSignal(selection{})
	scrollX, scrollY := ui.NewScrollState(), ui.NewScrollState()
	// Theme spacing sizes the row and its fixed number gutter.
	metrics := ui.Untrack(c.Theme)
	rowHeight, gutter := metrics.Space(7), metrics.Space(12)
	offsets := make([]float32, len(sheet.Widths)+1)
	offsets[0] = gutter
	for i, w := range sheet.Widths {
		offsets[i+1] = offsets[i] + w
	}
	total := offsets[len(offsets)-1]
	indices := make([]int, len(sheet.Rows))
	for i := range indices {
		indices[i] = i
	}
	var root, body ui.Element
	var viewport ui.Reader[ui.Size]
	colAt := func(x float32) int {
		return min(len(sheet.Widths)-1, max(0, sort.Search(len(sheet.Widths), func(i int) bool { return offsets[i+1] > x })))
	}
	copyBlock := func() {
		chosen := sel.Peek()
		if !chosen.active {
			return
		}
		var text strings.Builder
		for r := min(chosen.r0, chosen.r1); r <= max(chosen.r0, chosen.r1); r++ {
			if r > min(chosen.r0, chosen.r1) {
				text.WriteByte('\n')
			}
			for col := min(chosen.c0, chosen.c1); col <= max(chosen.c0, chosen.c1); col++ {
				if col > min(chosen.c0, chosen.c1) {
					text.WriteByte('\t')
				}
				value := sheet.cell(r, col).Text
				if strings.ContainsAny(value, "\t\n\r\"") {
					text.WriteByte('"')
					text.WriteString(strings.ReplaceAll(value, "\"", "\"\""))
					text.WriteByte('"')
				} else {
					text.WriteString(value)
				}
			}
		}
		c.WriteClipboard(text.String())
	}
	selected := func(r, col, span int) bool {
		v := sel.Get()
		return v.active && r >= min(v.r0, v.r1) && r <= max(v.r0, v.r1) && col <= max(v.c0, v.c1) && col+span-1 >= min(v.c0, v.c1)
	}
	// Each row rebuilds only when the visible column interval changes.
	visible := func() [2]int {
		x := scrollX.X()
		width := viewport.Get().Width
		return [2]int{colAt(x), min(len(sheet.Widths), colAt(x+width)+2)}
	}
	drawRow := func(row int, header bool) {
		ui.Box().Style(s.Width(total), s.Height(rowHeight), s.NoShrink(true)).Children(func() {
			ui.DynamicOn(visible, func(bounds [2]int) {
				for col := 0; col < bounds[1]; col++ {
					cell := Cell{Span: 1}
					if !header {
						cell = sheet.cell(row, col)
					}
					if cell.Covered && cell.Span == 0 {
						continue
					}
					span := int(cell.Span)
					if col+span <= bounds[0] {
						continue
					}
					// A merged cell beginning before the viewport must remain visible.
					width := offsets[col+span] - offsets[col]
					style := sheet.Styles[cell.Style]
					text := cell.Text
					if header {
						text, _ = excelize.ColumnNumberToName(col + 1)
					}
					box := ui.Column().Style(gridCell, s.Position(s.Absolute), s.X(offsets[col]), s.Width(width), s.Height(rowHeight))
					if header {
						box.Style(s.Background(s.Palette.Surface), s.Align(s.Center)).Label("列 " + text).OnClick(func() {
							sel.Set(selection{0, col, len(sheet.Rows) - 1, col, true})
							root.Focus()
						})
					} else {
						box.Style(s.Dynamic(func() s.Attr {
							bg, fg := cellColors(c.Theme(), style)
							if selected(row, col, span) {
								bg = c.Theme().Resolve(s.Palette.Selection)
								fg = c.Theme().Resolve(s.Palette.Text)
							}
							align := s.Start
							if cell.Right {
								align = s.End
							}
							switch style.Align {
							case "left":
								align = s.Start
							case "center", "centerContinuous", "distributed":
								align = s.Center
							case "right":
								align = s.End
							}
							weight := s.Regular
							if style.Bold {
								weight = s.Bold
							}
							return s.Of(s.Background(bg), s.TextColor(fg), s.FontWeight(weight), s.Align(align))
						})).Label(fmt.Sprintf("%s%d", columnName(col), row+1)).Tooltip(text)
					}
					box.Children(func() { ui.Text(text).Style(s.SingleLine(true), s.MaxWidth(width-metrics.Space(4))) })
				}
			})
			// Translate the gutter against horizontal scrolling to keep it fixed.
			ui.Column().Style(gridCell, s.Position(s.Absolute), s.X(scrollX.X), s.Width(gutter), s.Height(rowHeight), s.Align(s.Center), s.Background(s.Palette.Surface), s.ZIndex(1)).Children(func() {
				if !header {
					ui.Text(strconv.Itoa(row + 1))
				}
			})
		})
	}
	root = ui.Column().Focusable().FocusRing(false).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods == ui.Cmd && ev.Key == ui.KeyC {
			copyBlock()
			return true
		}
		return false
	}).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
		outer := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.ScrollX)).TrackScroll(scrollX)
		viewport = outer.Size()
		outer.Children(func() {
			ui.Column().Style(s.Width(total), s.Grow(1), s.MinHeight(0)).Children(func() {
				drawRow(0, true)
				list := ui.List(indices, func(r int) int { return r }, func(row int, _ ui.ListRow) { drawRow(row, false) }).
					RowHeight(rowHeight).Overscan(2).RowStyle(s.Padding(0)).Style(s.Padding(0), s.Grow(1), s.MinHeight(0), s.Width(total)).Label("表格预览")
				body = list.Element.TrackScroll(scrollY)
				dragging := false
				body.OnPointer(func(ev ui.PointerEvent) {
					if ev.Button != 0 {
						return
					}
					if len(sheet.Rows) == 0 || len(sheet.Widths) == 0 {
						return
					}
					switch ev.Kind {
					case ui.PointerPress, ui.PointerMove:
						if ev.Kind == ui.PointerMove && !dragging {
							return
						}
						bounds := body.Bounds()
						x := ev.Window.X - bounds.X
						row := min(len(sheet.Rows)-1, max(0, int((ev.Window.Y-bounds.Y+scrollY.Y())/rowHeight)))
						col := colAt(x)
						v := sel.Peek()
						if ev.Kind == ui.PointerPress {
							dragging = true
							root.Focus()
							if ev.Mods&ui.Shift == 0 || !v.active {
								v = selection{row, col, row, col, true}
							}
						}
						v.r1, v.c1 = row, col
						if x-scrollX.X() < gutter {
							v.c0, v.c1 = 0, len(sheet.Widths)-1
						}
						sel.Set(v)
					case ui.PointerRelease, ui.PointerCancel:
						dragging = false
					}
				})
			})
		})
	})
}

func columnName(col int) string { name, _ := excelize.ColumnNumberToName(col + 1); return name }

func cellColors(th *ui.Theme, style CellStyle) (s.Color, s.Color) {
	bg, fg := th.Resolve(s.Palette.Background), th.Resolve(s.Palette.Text)
	if style.Fill != "" {
		bg = s.Hex("#" + style.Fill)
		if th.Dark {
			bg = bg.Mix(th.Resolve(s.Palette.Background), 0.75)
		}
	}
	if style.Foreground != "" {
		color := s.Hex("#" + style.Foreground)
		a, b := luminance(color), luminance(bg)
		if (max(a, b)+0.05)/(min(a, b)+0.05) >= 4.5 {
			fg = color
		}
	}
	return bg, fg
}
func luminance(color s.Color) float64 {
	channel := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(color.R) + 0.7152*channel(color.G) + 0.0722*channel(color.B)
}

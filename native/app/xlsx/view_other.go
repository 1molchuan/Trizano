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

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	"github.com/xuri/excelize/v2"
)

var (
	// Keep these toolbar styles in sync with native/app/{docx,pdf}/view_other.go.
	toolbarStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		s.Padding(4, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider),
		s.Background(theme.Sidebar.Alpha(0.5)), theme.TextXS, s.TextColor(s.Palette.TextMuted),
	)
	toolbarTitle = s.Of(s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.Text))
	toolButton   = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24),
		s.Padding(0, 8), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	stateBox = s.Of(
		s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(12), s.Padding(24), theme.TextSM, s.TextColor(s.Palette.TextMuted),
	)
	stateText = s.TextAlign(s.Center)
)
var gridCell = s.Of(theme.TextXS, s.NoShrink(true), s.Padding(0, 8), s.Justify(s.Center), s.Overflow(s.Clip), s.BorderWidth(0, 1, 1, 0), s.BorderColor(theme.Divider))
var sheetTab = s.Of(theme.Ghost, theme.ButtonXS, s.NoShrink(true), s.Radius(theme.RadiusMD), s.TextColor(theme.Subtle), s.Checked(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))

type selection struct {
	r0, c0, r1, c1 int
	active         bool
}

type preview struct {
	sheet     *Sheet
	err       error
	retryable bool
}

func View(act state.Actions, opts Options) {
	c := ui.Current()
	scope := act.Scope()
	current := ui.NewSignal(preview{})
	names := ui.NewSignalFunc([]string(nil), nil)
	active := ui.NewSignal("")
	var data []byte
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })

	load := func(name string) {
		cancel()
		active.Set(name)
		download := name == ""
		var src string
		if download {
			current.Set(preview{})
			names.Set(nil)
			src = ui.Untrack(opts.Src)
			if strings.HasPrefix(src, "/") {
				src = act.Hub().URL + src
			}
		}
		nextData := data
		var next *Sheet
		var nextNames []string
		retryable := false
		cancel = scope.Do(func(ctx context.Context) error {
			var err error
			if download {
				nextData, err = fetch(ctx, act, src)
				if err != nil {
					retryable = err != errLarge
					return err
				}
			}
			next, nextNames, err = Read(ctx, nextData, name)
			return err
		}, func(err error) {
			if err != nil {
				current.Set(preview{err: err, retryable: retryable})
				return
			}
			if download {
				data = nextData
				names.Set(nextNames)
				active.Set(next.Name)
			}
			current.Set(preview{sheet: next})
		})
	}
	reload := func() { load("") }
	ui.Watch(opts.Version, func(int, int) { reload() })
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.DynamicOn(current.Get, func(result preview) {
			switch {
			case result.err != nil:
				showError(opts, result, reload)
			case result.sheet == nil:
				ui.Column().Style(stateBox).Children(func() {
					icon.Of(icon.FileText, 24).Style(s.Opacity(0.5))
					ui.Text("正在打开…").Style(stateText)
				})
			default:
				toolbar(opts, result.sheet)
				sheetView(c, result.sheet)
			}
		})
		ui.Show(func() bool { return len(names.Get()) > 0 }, func() {
			ui.Row().Style(s.NoShrink(true), s.Padding(4), s.Gap(2), s.Overflow(s.ScrollX)).Role(ui.RoleTabList).Label("工作表").Children(func() {
				ui.For(names.Get, func(name string) string { return name }, func(name string) {
					ui.Button(name).Style(sheetTab).Role(ui.RoleTab).Checked(func() bool { return name == active.Get() }).OnClick(func() { load(name) })
				})
			})
		})
	})
}

func fetch(ctx context.Context, act state.Actions, src string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败：%w", err)
	}
	resp, err := act.Hub().HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("读取文件失败（HTTP %d）", resp.StatusCode)
	}
	if resp.ContentLength > MaxFileBytes {
		return nil, errLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取文件失败：%w", err)
	}
	return data, nil
}

func showError(opts Options, result preview, retry func()) {
	msg := result.err.Error()
	if !result.retryable {
		ic := icon.FileQuestionMark
		if result.err == errLegacy {
			ic = icon.Lock
		}
		panes.Empty(ic, msg, opts.FallbackLabel, opts.Fallback)
		return
	}
	ui.Column().Style(stateBox).Children(func() {
		icon.Of(icon.FileQuestionMark, 24).Style(s.Opacity(0.6))
		ui.Text(msg).Style(stateText)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(retry)
			ui.Button(opts.FallbackLabel).Style(theme.Outline, theme.ButtonXS).OnClick(opts.Fallback)
		})
	})
}

func toolbar(opts Options, sheet *Sheet) {
	ui.Row().Style(toolbarStyle).Children(func() {
		icon.Of(icon.FileText, 14).Style(s.NoShrink(true))
		ui.Text(opts.Title).Style(toolbarTitle)
		dimensions := fmt.Sprintf("%d × %d", len(sheet.Rows), len(sheet.Widths))
		if sheet.Truncated {
			dimensions += " · 只显示前 100,000 行"
		}
		ui.Text(dimensions).Style(s.SingleLine(true))
		ui.ButtonBase().Style(toolButton, s.Margin(0, 0, 0, s.AutoMargin)).
			Label(opts.FallbackLabel).Tooltip(opts.FallbackLabel).OnClick(opts.Fallback).Children(func() {
			icon.Of(icon.ExternalLink, 13)
			ui.Text(opts.FallbackLabel)
		})
	})
}

func sheetView(c *ui.Context, sheet *Sheet) {
	if len(sheet.Rows) == 0 || len(sheet.Widths) == 0 {
		panes.Empty(nil, "这张表是空的", "", nil)
		return
	}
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

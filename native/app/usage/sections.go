package usage

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// dayRow is a day of the trend: what its tip says, and how tall its bar is.
type dayRow struct {
	date          string
	turns, tokens int64
	cost          float64
	pct           int
}

// shareRow is an agent's line of the share: its figures, and how long its bar
// is.
type shareRow struct {
	key, label string
	turns      int64
	tokens     int64
	cachePct   int
	tps, cost  float64
	pct        int
}

// bucketRow is a line of a table.
type bucketRow struct {
	key, label    string
	turns, tokens int64
	cost          float64
}

// floorDay and floorShare are the least a bar shows at, in percent, where
// there is anything to show: the trend's and the share's.
const floorDay, floorShare = 8, 4

// dayLeast and dayGap are the least width of a day's column (min-w-8) and the
// room between days (gap-1.5).
const dayLeast, dayGap = 32, 6

// sectionPad is the padding of a section's card: p-4.
const sectionPad = 16

// tiny keeps the largest of a bar's scale from being 0: the least cost a day
// is measured against.
const tiny = 0.0001

var (
	// The trend: h-36 items-end gap-1.5 overflow-x-auto pt-4 pb-1; a day is
	// min-w-8 flex-1 flex-col items-center gap-1.5, its slot h-24 with the
	// bar at most max-w-8 wide, rounded-t-md.
	bars    = s.Of(s.Height(144), s.Padding(16, 0, 4, 0), s.Align(s.End), s.Gap(dayGap))
	dayCol  = s.Of(s.MinWidth(dayLeast), s.Grow(1), s.Basis(0), s.Align(s.Center), s.Gap(6))
	daySlot = s.Of(s.Width(s.Fill), s.Height(96), s.Align(s.End), s.Justify(s.Center))
	// The bar's color follows the pointer in 150 ms (transition-colors); its
	// height does not animate in the web.
	dayBar  = s.Of(s.Width(s.Fill), s.MaxWidth(32), s.Radius(theme.RadiusMD, theme.RadiusMD, 0, 0), ui.Animate(theme.Fade(150*time.Millisecond, ui.Transition{Colors: true})))
	dayName = s.Of(s.FontSize(10), muted)
	// A share's line: flex-wrap gap-2 text-xs; its bar h-2 rounded-full on
	// --accent, filled with --clay at 80%.
	shareLine  = s.Of(s.Wrap(true), s.GapX(8), s.GapY(8), s.Align(s.Center), theme.TextXS)
	shareTrack = s.Of(s.Height(8), s.Radius(4), s.Overflow(s.Clip), s.Background(s.Palette.SurfaceHover))
	shareFill  = s.Of(s.Height(s.Fill), s.Radius(4), ui.Animate(theme.Fade(150*time.Millisecond, ui.Transition{Width: true})))
	// A table: text-xs, a head under a line, and a line under each row; a
	// name column twice as wide as the figures', cut at max-w-44.
	cellName  = s.Of(s.Grow(2), s.Basis(0), s.MinWidth(0), s.MaxWidth(184), s.Padding(0, 8, 0, 0), s.SingleLine(true))
	cellCount = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 8), s.TextAlign(s.End), s.SingleLine(true))
	cellCost  = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 0, 0, 8), s.TextAlign(s.End), s.SingleLine(true))
	tableHead = s.Of(theme.TextXS, muted, s.Padding(6, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Align(s.Stretch))
	tableRow  = s.Of(theme.TextXS, s.Padding(8, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Align(s.Stretch))
	strong    = s.FontWeight(s.Medium)
)

func (p *page) trend() {
	sum := p.summary.Get
	days := ui.NewMemoFunc(func() []dayRow {
		total := sum().GetTotalCostUsd()
		maxCost, maxTokens := tiny, 1.0
		for _, d := range sum().GetByDay() {
			maxCost = max(maxCost, d.CostUsd)
			maxTokens = max(maxTokens, float64(d.InputTokens+d.OutputTokens))
		}
		var out []dayRow
		for _, d := range sum().GetByDay() {
			tokens := d.InputTokens + d.OutputTokens
			pct := BarPercent(float64(tokens), maxTokens, floorDay)
			if total > 0 {
				pct = BarPercent(d.CostUsd, maxCost, floorDay)
			}
			out = append(out, dayRow{d.Date, d.Turns, tokens, d.CostUsd, pct})
		}
		return out
	}, slices.Equal[[]dayRow])
	ui.Show(func() bool { return len(days.Get()) > 0 }, func() {
		card := ui.Column().Style(section)
		width := card.Size()
		card.Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Margin(0, 0, 12, 0)).Children(func() {
				ui.Text("每日趋势").Style(h2)
				ui.Text("悬停查看明细").Style(theme.TextXS, muted)
			})
			// The days grow into the card, which holds them where they fit at
			// their least width and the gaps, and scrolls where they do not.
			ui.Row().Style(bars, s.Dynamic(func() s.Attr {
				if float32(len(days.Get())*(dayLeast+dayGap)-dayGap) > width.Get().Width-2*sectionPad {
					return s.Overflow(s.ScrollX)
				}
				return s.Overflow(s.Visible)
			})).Label("每日趋势").Children(func() {
				ui.For(days, func(d dayRow) string { return d.date }, func(d dayRow) {
					hot := ui.NewSignal(false)
					tip := fmt.Sprintf("%s\n%d 轮 · %s tokens · %s", d.date, d.turns, FormatTokens(d.tokens), FormatUSD(d.cost))
					ui.Column().Style(dayCol).Label(d.date).Tooltip(tip).OnHover(hot.Set).Children(func() {
						ui.Row().Style(daySlot).Children(func() {
							ui.Box().Style(dayBar, s.Height(s.Percent(float32(d.pct))), s.Background(func() s.Color {
								if hot.Get() {
									return theme.Clay
								}
								return theme.Clay.Alpha(0.75)
							}))
						})
						ui.Text(d.date[5:]).Style(dayName)
					})
				})
			})
		})
	})
}

func (p *page) share() {
	sum := p.summary.Get
	rows := ui.NewMemoFunc(func() []shareRow {
		basis := func(b *hubv1.UsageBucket) float64 {
			if sum().GetTotalCostUsd() > 0 {
				return b.CostUsd
			}
			return float64(b.InputTokens + b.OutputTokens)
		}
		largest := tiny
		for _, b := range sum().GetByAgent() {
			largest = max(largest, basis(b))
		}
		var out []shareRow
		for _, b := range sum().GetByAgent() {
			cache := 0
			if b.InputTokens > 0 {
				cache = min(100, format.Round(float64(b.CacheReadTokens)/float64(b.InputTokens)*100))
			}
			out = append(out, shareRow{b.Key, b.Label, b.Turns, b.InputTokens + b.OutputTokens, cache, b.AvgTokensPerSec, b.CostUsd, BarPercent(basis(b), largest, floorShare)})
		}
		return out
	}, slices.Equal[[]shareRow])
	ui.Column().Style(section).Children(func() {
		ui.Text("各智能体占比").Style(heading)
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			ui.Text("所选时间范围内暂无用量记录").Style(empty, s.Padding(24, 0))
		}, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// A row stays while its agent does, taking the figures that change,
				// so that its bar grows or shrinks to them (transition-all).
				names := ui.NewMemoFunc(func() []string {
					var out []string
					for _, r := range rows.Get() {
						out = append(out, r.key)
					}
					return out
				}, slices.Equal[[]string])
				ui.For(names, func(key string) string { return key }, func(key string) {
					row := ui.NewMemo(func() shareRow {
						return rows.Get()[slices.IndexFunc(rows.Get(), func(r shareRow) bool { return r.key == key })]
					})
					text := func(f func(r shareRow) string) func() string { return func() string { return f(row.Get()) } }
					ui.Column().Style(s.Gap(6)).Label(row.Peek().label).Children(func() {
						ui.Row().Style(shareLine).Children(func() {
							icon.Agent(key, 16)
							ui.Text(text(func(r shareRow) string { return r.label })).Style(strong)
							ui.Text(text(func(r shareRow) string { return fmt.Sprintf("%d 轮", r.turns) })).Style(muted)
							ui.Text(text(func(r shareRow) string { return FormatTokens(r.tokens) + " tok" })).Style(muted)
							ui.Text(text(func(r shareRow) string { return fmt.Sprintf("缓存 %d%%", r.cachePct) })).Style(muted).Hidden(func() bool { return row.Get().cachePct == 0 })
							ui.Text(text(func(r shareRow) string { return format.ToFixed(r.tps, 1) + " tok/s" })).Style(muted).Hidden(func() bool { return row.Get().tps <= 0 })
							ui.Text(text(func(r shareRow) string { return FormatUSD(r.cost) })).Style(strong, s.Margin(0, 0, 0, s.AutoMargin))
						})
						ui.Box().Style(shareTrack).Children(func() {
							ui.Box().Style(shareFill, s.Dynamic(func() s.Attr { return s.Width(s.Percent(float32(row.Get().pct))) }), s.Background(theme.Clay.Alpha(0.8)))
						})
					})
				})
			})
		})
	})
}

// table is a titled table of buckets: name, turns, tokens and cost.
func (p *page) table(title string, buckets func() []*hubv1.UsageBucket) {
	rows := ui.NewMemoFunc(func() []bucketRow {
		var out []bucketRow
		for _, b := range buckets() {
			out = append(out, bucketRow{b.Key, b.Label, b.Turns, b.InputTokens + b.OutputTokens, b.CostUsd})
		}
		return out
	}, slices.Equal[[]bucketRow])
	ui.Column().Style(panel).Label(title).Children(func() {
		ui.Text(title).Style(heading)
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			ui.Text("暂无数据").Style(empty, s.Padding(16, 0))
		}, func() {
			ui.Column().Children(func() {
				ui.Row().Style(tableHead).Children(func() {
					ui.Text("名称").Style(cellName, strong)
					ui.Text("轮次").Style(cellCount, strong)
					ui.Text("Token").Style(cellCount, strong)
					ui.Text("费用").Style(cellCost, strong)
				})
				ui.For(rows, func(r bucketRow) string { return r.key }, func(r bucketRow) {
					ui.Row().Style(tableRow).Label(r.label).Children(func() {
						ui.Text(r.label).Style(cellName, strong).Tooltip(r.label)
						ui.Text(fmt.Sprint(r.turns)).Style(cellCount, muted)
						ui.Text(FormatTokens(r.tokens)).Style(cellCount, muted)
						ui.Text(FormatUSD(r.cost)).Style(cellCost, strong)
					})
				})
			})
		})
	})
}

// Package usage is the usage statistics page (web/src/components/usage/
// UsageView.tsx): the account limits, the range and filters, what the hub
// totals of the agents' turns by day, agent, model and node, and the custom
// prices cost is counted by. It also has the pieces of the limits the quota
// ring shares (Rates, AccountCard).
package usage

import (
	"context"
	"fmt"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/limits"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// Hooks are what the page asks of the window around it.
type Hooks struct {
	// Trigger makes the sidebar's button in the page's bar, which shows
	// while the sidebar is away.
	Trigger func()
	// Away says the sidebar is away, which leaves the bar's start to the
	// window's buttons.
	Away func() bool
	// Save writes a file the person exports where downloads go.
	Save func(name string, data []byte) error
}

// ranges are the time ranges the page totals, as RANGES.
var ranges = []struct {
	key, label string
	span       time.Duration
}{
	{"24h", "24 小时", 24 * time.Hour},
	{"7d", "7 天", 7 * 24 * time.Hour},
	{"30d", "30 天", 30 * 24 * time.Hour},
	{"all", "全部", 0},
}

// defaultRange is the range the page opens on: 7 days.
const defaultRange = 1

// query is what a summary is asked for: it asks again as one changes.
type query struct {
	rng         int
	node, agent string
}

type page struct {
	m     *state.App
	act   state.Actions
	scope state.Scope
	c     *ui.Context
	hooks Hooks
	nav   *nav.Nav
	rates *Rates

	sm, md, lg func() bool

	rng          *ui.Signal[int]
	node, agent  *ui.Signal[string]
	summary      *ui.Signal[*hubv1.GetUsageSummaryResponse]
	loading      *ui.Signal[bool]
	pricing      *ui.Signal[bool]
	cancel       func()
	nodeChoices  *ui.Memo[[]choice]
	agentChoices *ui.Memo[[]choice]
}

// choice is an option of a filter: the id it filters by and what it reads.
type choice struct{ id, label string }

// View makes the page.
func View(m *state.App, act state.Actions, hooks Hooks) {
	p := &page{
		m: m, act: act, scope: act.Scope(), c: ui.Current(), hooks: hooks, nav: nav.Use(), rates: UseRates(m, act),
		sm: from(sm), md: from(md), lg: from(lg),
		rng: ui.NewSignal(defaultRange), node: ui.NewSignal(""), agent: ui.NewSignal(""),
		summary: ui.NewSignal[*hubv1.GetUsageSummaryResponse](nil), loading: ui.NewSignal(true), pricing: ui.NewSignal(false),
	}
	p.nodeChoices = ui.NewMemoFunc(func() []choice {
		out := []choice{{"", "全部节点"}}
		for _, n := range m.Nodes.Get() {
			if t := n.Info.Get().Title; t != "" {
				out = append(out, choice{n.ID, t})
			} else {
				out = append(out, choice{n.ID, n.ID})
			}
		}
		return out
	}, slices.Equal[[]choice])
	// The agents of every node, each once, in the order they are first met.
	p.agentChoices = ui.NewMemoFunc(func() []choice {
		out := []choice{{"", "全部智能体"}}
		for _, n := range m.Nodes.Get() {
			for _, a := range n.Agents.Get() {
				if !slices.ContainsFunc(out, func(o choice) bool { return o.id == a.Id }) {
					out = append(out, choice{a.Id, a.Title})
				}
			}
		}
		return out
	}, slices.Equal[[]choice])
	ui.Watch(func() query { return query{p.rng.Get(), p.node.Get(), p.agent.Get()} }, func(q, _ query) { p.load(q) })
	ui.Column().Style(root).Children(func() {
		p.header()
		ui.ScrollView().Style(scrolls, either(p.sm, roomWide, roomNarrow)).Children(func() {
			ui.Column().Style(inner).Children(func() {
				p.limitsSection()
				p.filters()
				ui.Show(func() bool { return len(p.summary.Get().GetUnavailableNodes()) > 0 }, func() {
					ui.Text(func() string {
						return "离线节点暂未计入本次汇总：" + join(p.summary.Get().GetUnavailableNodes())
					}).Style(warning)
				})
				ui.Show(func() bool { return p.loading.Get() && p.summary.Get() == nil }, func() {
					ui.Row().Style(spinner).Children(func() { icon.Spinner(24, "Loading") })
				}, p.content)
			})
		})
	})
	p.pricingView()
}

func join(parts []string) string {
	out := ""
	for i, v := range parts {
		if i > 0 {
			out += "、"
		}
		out += v
	}
	return out
}

var (
	root    = s.Of(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background))
	scrolls = s.Of(s.Grow(1), s.MinHeight(0))
	// px-4 py-5, and px-8 from sm.
	roomNarrow = s.Padding(20, 16)
	roomWide   = s.Padding(20, 32)
	// The column keeps to max-w-5xl, centered, gap-5 between its sections.
	inner = s.Of(s.Width(s.Fill), s.MaxWidth(1024), s.Margin(0, s.AutoMargin), s.Gap(20))
	// The bar: as the session's header, px-3 and px-4 from sm.
	bar     = s.Of(s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background.Alpha(0.86)))
	barNarr = s.Padding(0, 12)
	barWide = s.Padding(0, 16)
	// The offline nodes' note: rounded-xl border border-warning/40
	// bg-warning-surface px-3.5 py-2 text-xs.
	warning = s.Of(s.Padding(8, 14), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.4)), s.Background(theme.WarningSurface), theme.TextXS, s.TextColor(theme.WarningForeground))
	spinner = s.Of(s.Height(224), s.Align(s.Center), s.Justify(s.Center))

	// Buttons of size xs and icon-xs: 28 and 16 icons under sm, 24 and 14
	// from it.
	tall     = s.Of(s.Height(28), theme.TextSM)
	tallIcon = s.Of(s.Width(28), s.Height(28))
	none     = s.Of()
	glyphNar = s.Of(s.Width(16), s.Height(16))
	// An icon in a button: -mx-0.5, at 80%.
	glyph = s.Of(s.Margin(0, -2), s.Opacity(0.8))
	// The IDE button: a link of h-7 px-2 text-xs, muted till hovered.
	ide = s.Of(s.Height(28), s.Padding(0, 8), s.Gap(2), s.Radius(theme.RadiusMD), s.BorderWidth(0), s.Background(s.Transparent), theme.TextXS, s.FontWeight(s.Regular),
		s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfaceHover)))
)

// load asks the hub for the summary of q, and shows it when it arrives: of
// two asks, only the last is shown.
func (p *page) load(q query) {
	if p.cancel != nil {
		p.cancel()
	}
	p.loading.Set(true)
	req := &hubv1.GetUsageSummaryRequest{NodeId: q.node, Agent: q.agent}
	if span := ranges[q.rng].span; span > 0 {
		req.Since = timestamppb.New(time.Now().Add(-span))
	}
	var res *hubv1.GetUsageSummaryResponse
	p.cancel = p.scope.Do(func(ctx context.Context) (err error) {
		res, err = p.act.Hub().Usage.GetUsageSummary(ctx, req)
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(p.c, toast.Toast{Title: "无法加载用量统计", Description: toast.Message(err), Tone: toast.Error})
		} else {
			p.summary.Set(res)
		}
		p.loading.Set(false)
	})
}

func (p *page) reload() { p.load(query{p.rng.Peek(), p.node.Peek(), p.agent.Peek()}) }

// tool is a button of the bar of size xs: its icon, and its words from sm.
func (p *page) tool(name string, ico *ui.SVG, words string, onClick func()) ui.Element {
	return ui.Button("").Label(name).Style(theme.Outline, theme.ButtonXS, either(p.sm, none, tall)).OnClick(onClick).Children(func() {
		icon.Of(ico, 14).Style(glyph, either(p.sm, none, glyphNar))
		ui.Text(words).Hidden(not(p.sm))
	})
}

// refreshButton is the ghost icon button that asks again: its icon turns
// while busy.
func (p *page) refreshButton(name string, busy *ui.Signal[bool], lock bool, onClick func()) {
	b := ui.Button("").Label(name).Style(theme.Ghost, theme.ButtonIconXS, either(p.sm, none, tallIcon)).OnClick(onClick)
	if lock {
		b.Disabled(busy)
	}
	b.Children(func() {
		ui.Show(busy, func() { icon.Spinner(14, "").Style(glyph, either(p.sm, none, glyphNar)) }, func() {
			icon.Of(icon.RefreshCw, 14).Style(glyph, either(p.sm, none, glyphNar))
		})
	})
}

func (p *page) header() {
	ui.Row().Style(bar, either(p.sm, barWide, barNarr), titlebar.Inset(p.hooks.Away, titlebar.Always, 12, 12)).Children(func() {
		titlebar.Handle(nil)
		p.hooks.Trigger()
		icon.Of(icon.ChartColumn, 16).Style(s.TextColor(theme.Clay))
		ui.Text("多智能体用量统计").Style(h2)
		ui.Row().Style(s.Gap(6), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
			p.tool("自定义价格", icon.Coins, "自定义价格", func() { p.pricing.Set(true) })
			p.tool("导出 CSV", icon.Download, "导出 CSV", p.export).Disabled(func() bool { return p.summary.Get().GetTotalTurns() == 0 })
			p.refreshButton("刷新", p.loading, false, p.reload)
			ui.Button("").Label("IDE").Style(ide).Tooltip("打开 IDE 窗口").Hidden(not(p.md)).OnClick(func() { p.nav.Go(nav.Route{Page: nav.IDE}) }).Children(func() {
				ui.Text("IDE")
				icon.Of(icon.ArrowUpRight, 14)
			})
		})
	})
}

// export saves the summary shown as a CSV the spreadsheets of Excel open
// as UTF-8 (the byte order mark).
func (p *page) export() {
	name := CSVName(ranges[p.rng.Peek()].key, time.Now())
	if err := p.hooks.Save(name, []byte("\uFEFF"+UsageCSV(p.summary.Peek()))); err != nil {
		p.m.Report(err)
		return
	}
	toast.Show(p.c, toast.Toast{Title: "已导出 CSV", Description: name, Tone: toast.Success, Duration: 2500 * time.Millisecond})
}

func (p *page) limitsSection() {
	ui.Show(func() bool { return len(p.rates.Accounts.Get()) > 0 }, func() {
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("账号额度").Style(h2)
				p.refreshButton("刷新额度", p.rates.Refreshing, true, p.rates.Refresh)
			})
			// grid-cols-1 gap-3, two columns from md.
			cards := func(n int) s.Attr { return s.Columns(s.Repeat(n, s.Fr(1))) }
			ui.Box().Style(s.Gap(12), s.Dynamic(func() s.Attr {
				if p.md() {
					return cards(2)
				}
				return cards(1)
			})).Children(func() {
				ui.For(p.rates.Accounts, func(a limits.Account) string { return a.Key }, func(a limits.Account) {
					AccountCard(a, p.rates.Now, s.Of(surface, s.Padding(14)))
				})
			})
		})
	})
}

var (
	// The segmented control of ranges: rounded-lg border bg-card p-0.5.
	segments = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.Padding(2))
	// A segment: px-2.5 py-1 text-xs, muted till hovered, the chosen one
	// medium on --accent-selected.
	segment = s.Of(s.Height(24), s.Padding(0, 10), s.Radius(theme.RadiusMD), s.BorderWidth(0), s.Background(s.Transparent), theme.TextXS, s.FontWeight(s.Regular),
		s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.TextColor(s.Palette.Text), s.Background(s.Transparent)), s.Pressed(s.Background(s.Transparent)))
	chosen = s.Of(segment, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Background(s.Palette.SurfacePressed),
		s.Hover(s.Background(s.Palette.SurfacePressed)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	// A filter's select: h-8 rounded-lg border bg-card px-2.5 text-xs.
	picker = s.Of(s.Height(32), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card),
		theme.TextXS, s.TextColor(s.Palette.Text), s.MinWidth(0), s.Shadow(s.BoxShadow{}),
		s.Hover(s.Background(theme.Card)), s.Pressed(s.Background(theme.Card)))
	wrap = s.Of(s.Wrap(true), s.GapX(8), s.GapY(8), s.Align(s.Center))
)

func (p *page) filters() {
	ui.Row().Style(wrap).Children(func() {
		ui.Row().Style(segments).Label("时间范围").Children(func() {
			for i, r := range ranges {
				ui.Button(r.label).Style(s.Dynamic(func() s.Attr {
					if p.rng.Get() == i {
						return chosen
					}
					return segment
				})).OnClick(func() { p.rng.Set(i) })
			}
		})
		ui.Row().Style(wrap, s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				icon.Of(icon.SlidersHorizontal, 14).Style(muted)
				p.picker("按节点筛选", p.nodeChoices, p.node)
			})
			p.picker("按智能体筛选", p.agentChoices, p.agent)
		})
	})
}

// picker is a select of choices, which sets into id the id of the one
// chosen.
func (p *page) picker(name string, choices *ui.Memo[[]choice], id *ui.Signal[string]) {
	labels := ui.NewMemoFunc(func() []string {
		var out []string
		for _, c := range choices.Get() {
			out = append(out, c.label)
		}
		return out
	}, slices.Equal[[]string])
	label := ui.NewSignal(choices.Peek()[0].label)
	ui.Watch(label.Get, func(l, _ string) {
		id.Set(choices.Peek()[slices.IndexFunc(choices.Peek(), func(c choice) bool { return c.label == l })].id)
	})
	ui.Select(label, labels).Label(name).Style(picker)
}

// The sections' cards: rounded-card border bg-card p-4 for the trend and
// the share, and .surface-card p-4 for the tables.
var (
	section = s.Of(theme.CardBox, s.Padding(sectionPad))
	panel   = s.Of(surface, s.Padding(16))
	heading = s.Of(h2, s.Margin(0, 0, 12, 0))
	empty   = s.Of(theme.TextXS, muted, s.TextAlign(s.Center))
)

func (p *page) content() {
	sum := p.summary.Get
	columns := func(on func() bool, n, wider int) s.Attr {
		return s.Dynamic(func() s.Attr {
			if on() {
				return s.Columns(s.Repeat(wider, s.Fr(1)))
			}
			return s.Columns(s.Repeat(n, s.Fr(1)))
		})
	}
	ui.Column().Style(s.Gap(20)).Children(func() {
		// The key figures: two to a row, four from lg.
		ui.Box().Style(s.Gap(12), columns(p.lg, 2, 4)).Children(func() {
			kpi("总花费", func() string { return FormatUSD(sum().GetTotalCostUsd()) }, func() string { return fmt.Sprintf("共 %d 轮对话", sum().GetTotalTurns()) })
			kpi("总 Token", func() string { return FormatTokens(sum().GetTotalInputTokens() + sum().GetTotalOutputTokens()) },
				func() string {
					return fmt.Sprintf("入 %s · 出 %s", FormatTokens(sum().GetTotalInputTokens()), FormatTokens(sum().GetTotalOutputTokens()))
				})
			kpi("平均缓存命中", func() string { return fmt.Sprintf("%d%%", format.Round(sum().GetCacheHitRate()*100)) },
				func() string { return "命中 " + FormatTokens(sum().GetTotalCacheReadTokens()) })
			kpi("平均生成速度", func() string {
				if v := sum().GetAvgTokensPerSec(); v > 0 {
					return format.ToFixed(v, 1) + " tok/s"
				}
				return "—"
			}, func() string { return "纯输出阶段吞吐" })
		})
		p.trend()
		p.share()
		ui.Box().Style(s.Gap(16), columns(p.lg, 1, 2)).Children(func() {
			p.table("按模型明细", func() []*hubv1.UsageBucket { return sum().GetByModel() })
			p.table("按机器节点明细", func() []*hubv1.UsageBucket { return sum().GetByNode() })
		})
	})
}

var (
	// A key figure's card: .surface-card px-4 py-3.5.
	kpiCard  = s.Of(surface, s.Padding(14, 16))
	kpiValue = s.Of(s.FontSize(20), s.FixedLineHeight(28), s.FontWeight(s.Semibold), s.Margin(4, 0, 0, 0))
	kpiSub   = s.Of(s.FontSize(11), muted, s.SingleLine(true), s.Margin(4, 0, 0, 0))
)

func kpi(label string, value, sub func() string) {
	ui.Column().Style(kpiCard).Children(func() {
		ui.Text(label).Style(theme.TextXS, muted)
		ui.Text(value).Style(kpiValue)
		ui.Text(sub).Style(kpiSub)
	})
}

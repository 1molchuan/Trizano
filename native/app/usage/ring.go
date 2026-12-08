package usage

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/limits"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// RingOptions say where a quota ring sits.
type RingOptions struct {
	// Size is the ring's width and height: 26 where the sidebar has it, 16 in
	// the IDE's status bar.
	Size float32
	// Side and Align place the popover and the tip: below the ring and at its
	// end, or above it.
	Side  ui.Side
	Align s.Alignment
	// Style is the button's own look, given where the ring sits.
	Style s.Attr
}

const (
	// ringBack is the face of the ring, whatever the theme.
	ringBack = "#1c1c1e"
	// ringMuted is the color of an agent with no color of its own.
	ringMuted = "#9ca3af"
	// compactSize is the size up to which the ring is drawn with smaller
	// dots and figures.
	compactSize = 18
	// popoverWidth is the popover's w-76, and popoverMax its body's max-h-96.
	popoverWidth, popoverMax = 304, 384
)

// brand are the colors of the agents that have one, as AgentIcon.tsx lists
// them.
var brand = map[string]string{"claude": "#d97757", "antigravity": "#4f8bff", "pi": "#4d9abf", "omp": "#f97316"}

func ringColor(agent string) s.Color {
	if c, ok := brand[agent]; ok {
		return s.Hex(c)
	}
	return s.Hex(ringMuted)
}

// ringLayout is the radii and the stroke of the rings a ring button draws,
// in a 32 wide box, by how many there are.
var ringLayout = map[int]struct {
	radii  []float32
	stroke float32
}{
	1: {[]float32{10.5}, 3.2},
	2: {[]float32{11.2, 7.2}, 2.8},
	3: {[]float32{12.0, 8.4, 4.8}, 2.6},
}

var (
	// The button: round, at 90% while hovered or open.
	ringButton = s.Of(s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.Radius(999), s.Cursor(s.CursorPointer),
		s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Opacity(0.9)), s.Pressed(s.Opacity(0.9)))
	// The alert dot, ringed in the page's color; its colors are the
	// destructive and amber-500 (amber-300 in the dark).
	alertDot = s.Of(s.Position(s.Absolute), s.Top(-2), s.Right(-2), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Background))
	amberDot = s.LightDark(s.Hex("#f59e0b"), s.Hex("#fcd34d"))
	// The count of the accounts the rings leave out: rounded-full bg-popover
	// px-0.5 font-semibold ring-1 ring-border.
	extra = s.Of(s.Position(s.Absolute), s.Right(-4), s.Bottom(-2), s.Padding(0, 2), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover),
		s.FontWeight(s.Semibold))
	// The popover: w-76, rounded-lg, a head over a line and a body that
	// scrolls.
	pop      = s.Of(s.Width(popoverWidth), s.Padding(0), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	popHead  = s.Of(s.Justify(s.SpaceBetween), s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	popLink  = s.Of(s.Padding(2, 6), s.Radius(theme.RadiusMD), s.FontSize(11), s.BorderWidth(0), s.Background(s.Transparent), muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfaceHover)))
	popBody  = s.Of(s.MaxHeight(popoverMax))
	popCards = s.Of(s.Gap(8), s.Padding(10))
	popCard  = s.Of(theme.CardBox, s.Radius(theme.RadiusLG), s.Padding(12))
	// A line of the tip: dot, label, usage, reset.
	// The tip: rounded-md border bg-popover px-2 py-1 text-xs, a line to each group.
	tipBox  = s.Of(s.Padding(6, 8), s.Gap(4), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), s.TextColor(s.Palette.Text), theme.TextXS, theme.ShadowLG)
	tipLine = s.Of(s.Gap(6), s.NoWrap(true))
	tipDot  = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true))
)

// ringEntry is an account that has rolling windows, with the rings they make.
func ringsOf(accounts []limits.Account) []limits.Account {
	return slices.DeleteFunc(slices.Clone(accounts), func(a limits.Account) bool { return limits.RingOf(a.Limits.Windows) == nil })
}

// QuotaRing is the concentric ring that shows up to three accounts' quotas,
// with a tip of every group's usage on hover and a popover of the accounts'
// cards on click (QuotaRing.tsx). It shows nothing while no account has a
// rolling window.
func QuotaRing(m *state.App, act state.Actions, o RingOptions) {
	r := UseRates(m, act)
	entries := ui.NewMemoFunc(func() []limits.Account { return ringsOf(r.Accounts.Get()) }, slices.Equal[[]limits.Account])
	open := ui.NewSignal(false)
	n := nav.Use()
	size := o.Size
	compact := size <= compactSize
	ui.Dynamic(func() {
		all := entries.Get()
		if len(all) == 0 {
			return
		}
		rings := limits.RingAccounts(all, 3)
		layout := ringLayout[len(rings)]
		button := ui.Button("").Label("查看账号额度").Style(ringButton, s.Width(size), s.Height(size), o.Style)
		button.Children(func() {
			ui.Box().Style(s.Width(size), s.Height(size)).Draw(func(p *ui.Painter, box ui.Rect) { drawRings(p, box, rings, layout.radii, layout.stroke) })
			if tn := alert(all); tn != quiet {
				dot := float32(8)
				if compact {
					dot = 6
				}
				face, name := amberDot, "部分模型额度用尽"
				if tn == red {
					face, name = s.Palette.Danger, "额度告警"
				}
				ui.Box().Style(alertDot, s.Width(dot), s.Height(dot), s.Background(face)).Label(name)
			}
			if more := len(all) - len(rings); more > 0 {
				ui.Text(fmt.Sprintf("+%d", more)).Style(extra, s.FontSize(map[bool]float32{true: 7, false: 8}[compact]), s.FixedLineHeight(map[bool]float32{true: 7, false: 8}[compact]))
			}
		})
		button.OnClick(func() {
			if !open.Peek() {
				r.Tick()
			}
			open.Set(!open.Peek())
		})
		ui.TooltipBase(button, func() string {
			if open.Get() {
				return ""
			}
			return strings.Join(tipLines(all, r.Now.Peek()), "\n")
		}, func(tip ui.Element) {
			tip.Style(tipBox)
			for _, l := range tipRows(all, r.Now.Peek()) {
				ui.Row().Style(tipLine).Children(func() {
					ui.Box().Style(tipDot, s.Background(l.color))
					ui.Text(l.label).Style(oneLine)
					ui.Text(l.pct).Style(s.Margin(0, 0, 0, s.AutoMargin), s.FontWeight(s.Medium), s.TextColor(l.tone))
					if l.reset != "" {
						ui.Text(l.reset).Style(s.Opacity(0.7))
					}
				})
			}
		})
		ui.Popover(button, open, func(panel ui.Element) {
			panel.Style(pop)
			ui.Row().Style(popHead).Children(func() {
				ui.Text("账号额度").Style(theme.TextXS, s.FontWeight(s.Medium))
				ui.Row().Style(s.Gap(4)).Children(func() {
					ui.Button("用量统计").Style(popLink).OnClick(func() {
						open.Set(false)
						n.Go(nav.Route{Page: nav.Usage})
					})
					ui.Button("").Label("刷新额度").Style(theme.Ghost, theme.ButtonIconXS).Disabled(r.Refreshing).OnClick(r.Refresh).Children(func() {
						ui.Show(r.Refreshing, func() { icon.Spinner(14, "").Style(glyph) }, func() { icon.Of(icon.RefreshCw, 14).Style(glyph) })
					})
				})
			})
			ui.ScrollView().Style(popBody).Children(func() {
				ui.Column().Style(popCards).Children(func() {
					ui.For(r.Accounts, func(a limits.Account) string { return a.Key }, func(a limits.Account) { AccountCard(a, r.Now, popCard) })
				})
			})
		}, ui.Placement{Side: o.Side, Align: o.Align})
	})
}

// tone is how alarming the accounts are.
type tone uint8

const (
	quiet tone = iota
	// amber is for accounts some of whose groups are used up.
	warn
	// red is for an account whose ask failed or whose every group is used up.
	red
)

// alert is the tone of the dot over the ring: red takes precedence.
func alert(all []limits.Account) tone {
	t := quiet
	for _, a := range all {
		ring := limits.RingOf(a.Limits.Windows)
		if a.Limits.Status == nodev1.RateLimitStatus_RATE_LIMIT_STATUS_ERROR || ring.AllExhausted {
			return red
		}
		if ring.PartialExhausted {
			t = warn
		}
	}
	return t
}

// drawRings draws a ring for each account, the outermost first: a faint track
// all round, and the account's usage over it from the top, clockwise.
func drawRings(p *ui.Painter, box ui.Rect, rings []limits.Account, radii []float32, stroke float32) {
	k := box.W / 32
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	p.Fill(box, s.Hex(ringBack), box.W/2)
	for i, a := range rings {
		color := ringColor(a.Limits.Agent)
		used := float32(math.Max(0, math.Min(100, limits.RingOf(a.Limits.Windows).UsedPercent)))
		track := new(ui.Path).Circle(cx, cy, radii[i]*k)
		p.StrokePath(track, stroke*k, color.Alpha(0.24))
		if used > 0 {
			arc := new(ui.Path).Circle(cx, cy, radii[i]*k).Cap(ui.RoundCap).Trim(0, used/100)
			p.Transform(ui.Rotation(-90).Around(cx, cy), func() { p.StrokePath(arc, stroke*k, color) })
		}
	}
}

// tipRow is a line of the ring's tip: a group's name and usage, and when it
// resets.
type tipRow struct {
	color             s.Color
	label, pct, reset string
	tone              s.Color
}

func tipRows(all []limits.Account, now time.Time) []tipRow {
	var out []tipRow
	for _, a := range all {
		name := a.Limits.AccountLabel
		if name == "" {
			name = limits.Label(a.Limits.Agent)
		}
		ring := limits.RingOf(a.Limits.Windows)
		for _, g := range ring.Groups {
			label := name
			if len(ring.Groups) > 1 {
				group := g.Name
				if group == "" {
					group = "总额度"
				}
				label = name + " · " + group
			}
			tone := s.Palette.Text
			switch used := g.Window.UsedPercent; {
			case used >= 95:
				tone = s.Palette.Danger
			case used >= 80:
				tone = theme.WarningForeground
			}
			out = append(out, tipRow{ringColor(a.Limits.Agent), label, fmt.Sprintf("%d%%", format.Round(g.Window.UsedPercent)), limits.ResetsIn(g.Window.ResetTime, now), tone})
		}
	}
	return out
}

func tipLines(all []limits.Account, now time.Time) []string {
	var out []string
	for _, r := range tipRows(all, now) {
		out = append(out, strings.TrimSpace(r.label+" "+r.pct+" "+r.reset))
	}
	return out
}

package usage

import (
	"context"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/limits"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// tick is how often the limits are read against the clock again: their times
// are in whole minutes.
const tick = time.Minute

// Rates is what the page and the quota ring show of the account limits
// (useRateLimitsState): the accounts the nodes' limits merge into, the
// clock they are read at, and asking the nodes' agents again.
type Rates struct {
	Accounts   *ui.Memo[[]limits.Account]
	Now        *ui.Signal[time.Time]
	Refreshing *ui.Signal[bool]
	m          *state.App
	act        state.Actions
	scope      state.Scope
	c          *ui.Context
}

// UseRates makes the state of the limits for the component being made.
func UseRates(m *state.App, act state.Actions) *Rates {
	r := &Rates{Now: ui.NewSignal(time.Now()), Refreshing: ui.NewSignal(false), m: m, act: act, scope: act.Scope(), c: ui.Current()}
	r.Accounts = ui.NewMemoFunc(func() []limits.Account {
		var nodes []limits.Node
		for _, n := range m.Nodes.Get() {
			nodes = append(nodes, limits.Node{ID: n.ID, Title: n.Info.Get().Title, Limits: n.RateLimits.Get()})
		}
		return limits.Merge(nodes, r.Now.Get())
	}, slices.Equal[[]limits.Account])
	var stop func()
	var again func()
	again = func() {
		r.Now.Set(time.Now())
		stop = r.c.After(tick, again)
	}
	stop = r.c.After(tick, again)
	ui.OnCleanup(func() { stop() })
	return r
}

// Tick reads the limits against the clock now.
func (r *Rates) Tick() { r.Now.Set(time.Now()) }

// Refresh asks the agents of every online node for their limits again, and
// shows each answer as it arrives; a node that fails is told in a toast.
func (r *Rates) Refresh() {
	var online []*state.Node
	for _, n := range r.m.Nodes.Peek() {
		if n.Info.Peek().State == hubv1.NodeState_NODE_STATE_ONLINE {
			online = append(online, n)
		}
	}
	r.Refreshing.Set(true)
	pending := len(online)
	end := func() {
		r.Tick()
		r.Refreshing.Set(false)
	}
	if pending == 0 {
		end()
	}
	for _, n := range online {
		var res *nodev1.GetRateLimitsResponse
		r.scope.Do(func(ctx context.Context) (err error) {
			res, err = r.act.Node(n.ID).Usage.GetRateLimits(ctx, &nodev1.GetRateLimitsRequest{Refresh: true})
			return err
		}, func(err error) {
			if err != nil {
				toast.Show(r.c, toast.Toast{Title: "无法刷新额度", Description: toast.Message(err), Tone: toast.Error})
			} else {
				byAgent := make(map[string]*nodev1.AgentRateLimits, len(res.Agents))
				for _, a := range res.Agents {
					byAgent[a.Agent] = a
				}
				n.RateLimits.Set(byAgent)
			}
			if pending--; pending == 0 {
				end()
			}
		})
	}
}

var (
	// A window's line: its label, its usage, and when it resets.
	winLine  = s.Of(s.Gap(8), theme.TextXS)
	winLabel = s.Of(oneLine, s.Grow(1), muted)
	winPct   = s.Of(s.NoShrink(true), s.FontWeight(s.Medium))
	small    = s.Of(s.FontSize(11), muted, s.NoShrink(true))
	// The error banner of an account whose last ask failed: rounded-md
	// bg-warning-surface px-2 py-1 text-[11px].
	banner = s.Of(s.Align(s.Start), s.Gap(6), s.Padding(4, 8), s.Radius(theme.RadiusMD), s.Background(theme.WarningSurface), s.FontSize(11), s.TextColor(theme.WarningForeground))
	// The credits line under a card's windows: border-t pt-1.5 text-[11px].
	credits = s.Of(s.Justify(s.SpaceBetween), s.Padding(6, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider), s.FontSize(11))
)

// cardGap is the room between the parts of an account's card: gap-2.5.
const cardGap = 10

// AccountCard shows one account's limits: whose they are and how old, why the
// last ask failed, each window with its usage and pace, and the credits. look
// is the card's own style, which the usage page and the quota ring's popover
// give differently.
func AccountCard(a limits.Account, now *ui.Signal[time.Time], look s.Attr) {
	l := a.Limits
	title := l.AccountLabel
	if title == "" {
		title = limits.Label(l.Agent)
	}
	ui.Column().Style(s.Gap(cardGap), look).Label(title).Children(func() {
		ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
			icon.Agent(l.Agent, 16).Style(s.Margin(2, 0, 0, 0))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(theme.TextXS, s.FontWeight(s.Medium), oneLine).Tooltip(title)
				ui.Text(limits.Label(l.Agent)+" · "+a.NodeTitle).Style(s.FontSize(11), muted, oneLine)
			})
			if !a.UpdatedAt.IsZero() {
				ui.Text(func() string { return format.RelativeTime(a.UpdatedAt, now.Get()) }).Style(small)
			}
		})
		if l.Status == nodev1.RateLimitStatus_RATE_LIMIT_STATUS_ERROR {
			ui.Row().Style(banner).Children(func() {
				icon.Of(icon.TriangleAlert, 12).Style(s.Margin(2, 0, 0, 0))
				ui.Text(l.Error).Style(s.MinWidth(0))
			})
		}
		if len(l.Windows) > 0 {
			ui.Column().Style(s.Gap(8)).Children(func() {
				for _, w := range l.Windows {
					window(w, now)
				}
			})
		}
		if c := l.Credits; c != nil && (c.HasCredits || c.Unlimited) {
			ui.Row().Style(credits).Children(func() {
				ui.Text("额外额度").Style(muted)
				value := "可用"
				switch {
				case c.Unlimited:
					value = "不限量"
				case c.Balance != "":
					value = c.Balance
				}
				ui.Text(value).Style(s.FontWeight(s.Medium))
			})
		}
	})
}

// window is one rolling window of a card: its label, usage and time to its
// reset over the bar of its pace.
func window(w *nodev1.RateLimitWindow, now *ui.Signal[time.Time]) {
	label := limits.WindowLabel(w)
	reset := func() string { return limits.ResetsIn(w.ResetTime, now.Get()) }
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Row().Style(winLine).Children(func() {
			ui.Text(label).Style(winLabel).Tooltip(label)
			ui.Text(fmt.Sprintf("%d%%", format.Round(w.UsedPercent))).Style(winPct, s.TextColor(usedColor(w.UsedPercent)))
			ui.Text(reset).Style(small).Hidden(func() bool { return reset() == "" })
		})
		PaceBar(w, now, 5)
	})
}

// usedColor is the color of a usage figure: the warning's from 80%.
func usedColor(used float64) s.Color {
	if used >= 80 {
		return theme.WarningForeground
	}
	return s.Palette.Text
}

// PaceBar is the two-segment bar of a window's pace: its track is split by a
// 2 DIP gap at the share of the window already elapsed, and filled as far as
// the usage reaches (bg-foreground/60, the warning's color from 80%).
func PaceBar(w *nodev1.RateLimitWindow, now *ui.Signal[time.Time], height float32) {
	pace := ui.NewMemo(func() limits.Pace { return limits.PaceOf(w, now.Get()) })
	round := s.Of(s.Height(height), s.Radius(height/2), s.Overflow(s.Clip))
	ui.DynamicOn(pace.Get, func(p limits.Pace) {
		fill := s.Background(s.Palette.Text.Alpha(0.6))
		if p.Warn {
			fill = s.Background(s.Palette.Warning)
		}
		// bar is a segment's fill, share percent of it.
		bar := func(share float64) {
			ui.Box().Style(s.Height(s.Fill), s.Width(s.Percent(float32(share))), fill)
		}
		if !p.Timed || p.ExpectedPercent <= 0 || p.ExpectedPercent >= 100 {
			ui.Box().Style(round, s.Background(s.Palette.Text.Alpha(0.10))).Children(func() { bar(p.UsedPercent) })
			return
		}
		left := min(100, p.UsedPercent/p.ExpectedPercent*100)
		var right float64
		if p.UsedPercent > p.ExpectedPercent {
			right = min(100, (p.UsedPercent-p.ExpectedPercent)/(100-p.ExpectedPercent)*100)
		}
		ui.Row().Style(round, s.Gap(2), s.Align(s.Stretch)).Children(func() {
			segment := s.Of(s.Basis(0), s.Overflow(s.Clip))
			ui.Box().Style(segment, s.Grow(float32(p.ExpectedPercent)), s.Background(s.Palette.Text.Alpha(0.10))).Children(func() {
				if left > 0 {
					bar(left)
				}
			})
			ui.Box().Style(segment, s.Grow(float32(100-p.ExpectedPercent)), s.Background(s.Palette.Text.Alpha(0.03))).Children(func() {
				if right > 0 {
					bar(right)
				}
			})
		})
	})
}

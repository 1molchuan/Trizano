// Package machines is the machines page (web/src/components/machines/
// MachinesView.tsx): how this device reaches the hub and the machines the hub
// reaches, as a tree on a canvas or, narrow, as an indented list, and the live
// telemetry of the machine chosen in it. Adding and removing machines stays in
// the settings, which its button opens.
package machines

import (
	"fmt"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/health"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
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
}

// The widths of the web's breakpoints, which Tailwind measures on the
// viewport.
const (
	// sm is where the page's and the cards' padding grow, the small buttons
	// shrink, and the cores go eight to a row.
	sm = 640
	// md is where the IDE button shows, and the top programs go two to a row.
	md = 768
	// lg is where the processor and the memory, and the network and the
	// disks, go two to a row.
	lg = 1024
)

type page struct {
	m          *state.App
	act        state.Actions
	health     *health.Health
	nav        *nav.Nav
	sm, md, lg func() bool
	// selected is the id of the machine whose telemetry shows.
	selected *ui.Signal[string]
}

func isOnline(n *state.Node) bool { return n.Info.Get().State == hubv1.NodeState_NODE_STATE_ONLINE }

// View makes the page.
func View(m *state.App, act state.Actions, hooks Hooks) {
	size := ui.Current().Size()
	from := func(w float32) func() bool { return func() bool { return size.Get().Width >= w } }
	p := &page{
		m: m, act: act, health: health.For(m, act), nav: nav.Use(),
		sm: from(sm), md: from(md), lg: from(lg), selected: ui.NewSignal(""),
	}
	// The first machine online, or the first, is chosen while none is or the
	// one chosen went.
	ui.Watch(func() string {
		nodes, id := m.Nodes.Get(), p.selected.Get()
		if slices.ContainsFunc(nodes, func(n *state.Node) bool { return n.ID == id }) {
			return id
		}
		if i := slices.IndexFunc(nodes, isOnline); i >= 0 {
			return nodes[i].ID
		}
		if len(nodes) > 0 {
			return nodes[0].ID
		}
		return ""
	}, func(id, _ string) { p.selected.Set(id) })
	chosen := ui.NewMemo(func() *state.Node {
		if i := slices.IndexFunc(m.Nodes.Get(), func(n *state.Node) bool { return n.ID == p.selected.Get() }); i >= 0 {
			return m.Nodes.Get()[i]
		}
		return nil
	})

	ui.Column().Style(root).Children(func() {
		p.header(hooks)
		ui.ScrollView().Style(scrolls, either(p.sm, roomWide, roomNarrow)).Children(func() {
			ui.Column().Style(inner).Children(func() {
				p.topology()
				ui.DynamicOn(chosen.Get, func(n *state.Node) {
					if n != nil {
						p.detail(n)
					}
				})
			})
		})
	})
}

var (
	root    = s.Of(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background))
	scrolls = s.Of(s.Grow(1), s.MinHeight(0))
	// px-4 py-5, and px-8 from sm.
	roomNarrow = s.Padding(20, 16)
	roomWide   = s.Padding(20, 32)
	// The column keeps to max-w-6xl, centered, gap-5 between its parts.
	inner = s.Of(s.Width(s.Fill), s.MaxWidth(1152), s.Margin(0, s.AutoMargin), s.Gap(20))
	// The bar, as the session's header: px-3, and px-4 from sm.
	bar     = s.Of(s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background.Alpha(0.86)))
	barNarr = s.Padding(0, 12)
	barWide = s.Padding(0, 16)
	h1      = s.Of(theme.TextSM, s.FontWeight(s.Medium))
	// The count of machines online: a pill of rounded-full border bg-card
	// px-2 py-0.5 text-[11px], muted.
	countPill = s.Of(s.Gap(6), s.Padding(2, 8), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card),
		text11, s.TextColor(s.Palette.TextMuted))
	// Buttons of size xs: 28 high in text-sm under sm, 24 in text-xs from it.
	tall = s.Of(s.Height(28), theme.TextSM)
	none = s.Of()
	// An icon in a button: -mx-0.5, at 80%.
	glyph = s.Of(s.Margin(0, -2), s.Opacity(0.8))
	// The IDE button: a link of h-7 px-2 text-xs, muted till hovered.
	ide = s.Of(s.Height(28), s.Padding(0, 8), s.Gap(2), s.Radius(theme.RadiusMD), s.BorderWidth(0), s.Background(s.Transparent), theme.TextXS, s.FontWeight(s.Regular),
		s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfaceHover)))
	muted = s.TextColor(s.Palette.TextMuted)
	// text11 and text10 are text-[11px] and text-[10px], which keep the
	// page's line height, text-sm's 20.
	text11 = s.Of(s.FontSize(11), s.FixedLineHeight(20))
	text10 = s.Of(s.FontSize(10), s.FixedLineHeight(20))
)

func (p *page) header(hooks Hooks) {
	online := func() int {
		n := 0
		for _, node := range p.m.Nodes.Get() {
			if isOnline(node) {
				n++
			}
		}
		return n
	}
	ui.Row().Style(bar, either(p.sm, barWide, barNarr), titlebar.Inset(hooks.Away, titlebar.Always, 12, 12)).Children(func() {
		titlebar.Handle(nil)
		hooks.Trigger()
		icon.Of(icon.Server, 16).Style(s.TextColor(theme.ChartUsage))
		ui.Text("机器节点").Style(h1)
		ui.Row().Style(countPill).Hidden(func() bool { return len(p.m.Nodes.Get()) == 0 }).Children(func() {
			ui.Box().Style(theme.Dot, s.Background(func() s.Color {
				if online() > 0 {
					return theme.ChartUsage
				}
				return s.Palette.TextMuted.Alpha(0.4)
			}))
			ui.Text(func() string { return fmt.Sprintf("%d/%d 在线", online(), len(p.m.Nodes.Get())) })
		})
		ui.Row().Style(s.Gap(6), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
			ui.Button("").Label("管理机器").Style(theme.Outline, theme.ButtonXS, either(p.sm, none, tall)).OnClick(p.manage).Children(func() {
				icon.Of(icon.Settings2, 14).Style(glyph)
				ui.Text("管理机器")
			})
			ui.Button("").Label("IDE").Style(ide).Tooltip("打开 IDE 窗口").Hidden(not(p.md)).OnClick(func() { p.nav.Go(nav.Route{Page: nav.IDE}) }).Children(func() {
				ui.Text("IDE")
				icon.Of(icon.ArrowUpRight, 14)
			})
		})
	})
}

// manage opens the machines' settings over the page, in a new entry of the
// history or in place of the settings shown (useOpenSettings).
func (p *page) manage() {
	r := p.nav.Current()
	shown := r.Settings != ""
	r.Settings = "machines"
	if shown {
		p.nav.Replace(r)
	} else {
		p.nav.Go(r)
	}
}

// either is the style yes while on holds and no while it does not.
func either(on func() bool, yes, no s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		if on() {
			return yes
		}
		return no
	})
}

func not(f func() bool) func() bool { return func() bool { return !f() } }

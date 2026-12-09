package machines

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/health"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The map of the machines (MachinesMap.tsx): a canvas of cards and wires,
// zoomed and dragged, in a wide section, and an indented list in a narrow
// one.

// look is how a link state draws: its legend, its wire, its label's pill and
// its dot (LINKS).
type look struct {
	title string
	wire  s.Color
	width float32
	dash  []float32
	pill  s.Attr
	dot   s.Color
}

var links = [...]look{
	online: {"在线", theme.ChartUsage, 1.75, nil,
		s.Of(s.BorderColor(theme.ChartUsage.Alpha(0.7)), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text)), theme.ChartUsage},
	connecting: {"连接中", s.Palette.Warning, 1.25, []float32{1, 4},
		s.Of(s.BorderColor(s.Palette.Warning.Alpha(0.6)), s.TextColor(s.Palette.Text)), s.Palette.Warning},
	offline: {"离线", s.Palette.TextMuted.Alpha(0.6), 1.25, []float32{4, 4},
		s.Of(s.BorderStyle(s.Dashed), s.TextColor(s.Palette.TextMuted)), s.Palette.TextMuted.Alpha(0.5)},
}

const (
	// pad is the room around the canvas's cards (PAD).
	pad = 20
	// fitMin is the least scale the canvas fits the section's width at;
	// zoomMin and zoomMax bound the zoom (FIT_MIN, ZOOM_MIN, ZOOM_MAX).
	fitMin, zoomMin, zoomMax = 0.72, 0.45, 1.8
	// wideFrom is the section's width from which it shows the canvas rather
	// than the list (WIDE_BREAKPOINT).
	wideFrom = 720
	// dotStep is the spacing of the canvas's dots at a scale of 1, and dotSize
	// their width: radial-gradient(var(--border) 1px, transparent 1.5px).
	dotStep, dotSize = 24, 2.5
	// indent is how far a row of the list moves in at each depth.
	indent = 18
)

// shape is what of a node the tree is made of; the tree is made again only
// as one of them changes.
type shape struct {
	id                         string
	state                      hubv1.NodeState
	kind                       hubv1.NodeKind
	transport, sshHost, distro string
	entryHost                  bool
}

var (
	// The section: overflow-hidden rounded-card border bg-card; while the
	// nodes are not known yet, a spinner in its middle, py-12.
	section = s.Of(theme.CardBox, s.Overflow(s.Clip))
	syncing = s.Of(theme.CardBox, s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(48, 0), muted, theme.TextSM)
	// The canvas is dotted, and grabbed and dragged while it overflows.
	grab = s.Of(s.Cursor(s.CursorGrab), s.Pressed(s.Cursor(s.CursorGrabbing)))
	// A column's title: absolute top-0, font-medium text-xs, muted.
	colTitle = s.Of(s.Position(s.Absolute), s.Top(0), theme.TextXS, s.FontWeight(s.Medium), muted)
	// A wire's label: centered on its point, rounded-full border
	// bg-background px-2 py-0.5 text-[11px] leading-4.
	pillBox = s.Of(s.Position(s.Absolute), s.TranslatePercent(-50, -50), s.Padding(2, 8), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background), s.FontSize(11), s.FixedLineHeight(16), s.NoWrap(true))
	// The canvas's foot: the legend, and the zoom; border-t px-3 py-1.5.
	foot   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Padding(6, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	legend = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.MinWidth(0), s.Overflow(s.Clip), text11, muted)
	// The zoom's buttons: rounded-lg border border-border/60 bg-popover/90
	// p-0.5 shadow-xs/5, gap-1.
	zoomBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true), s.Gap(4), s.Padding(2), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Background(theme.Popover.Alpha(0.9)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	tallIcon = s.Of(s.Width(28), s.Height(28))

	// A card of the canvas: absolute, rounded-xl border bg-card px-3 py-2.5
	// shadow-xs/5.
	cardBox = s.Of(s.Position(s.Absolute), s.Width(card.w), s.Height(card.h), s.Padding(10, 12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	// A machine's card takes clicks, its border strong while hovered, and
	// is ringed in the accent while chosen.
	machineBox = s.Of(cardBox, s.Justify(s.SpaceBetween), s.Cursor(s.CursorPointer), fade)
	// fade is Tailwind's transition-all and transition-colors: 150 ms.
	fade      = ui.Animate(&ui.Transition{Colors: true, Shadow: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}})
	chosenBox = s.Of(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}, s.BoxShadow{Spread: 2, Color: s.Palette.Accent.Alpha(0.8)}))
	dashed    = s.Of(s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Text.Alpha(0.25)))
	hoverEdge = s.Hover(s.BorderColor(s.Palette.BorderStrong))
	// The icon's tile: relative size-7 rounded-lg bg-muted, muted; size-8 on
	// this device's card.
	tile = s.Of(s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(theme.RadiusLG), s.Background(theme.Muted), s.Align(s.Center), s.Justify(s.Center), muted)
	// The state's dot on the tile's corner: size-2 ring-2 ring-card at
	// -right-0.5 -bottom-0.5, the ring drawn as a border.
	cornerDot = s.Of(s.Position(s.Absolute), s.Right(-4), s.Bottom(-4), s.Width(12), s.Height(12), s.Radius(6), s.BorderWidth(2), s.BorderColor(theme.Card))
	// The spinner of a machine connecting: size-3 at -right-1 -bottom-1 on
	// the card's face.
	cornerSpin = s.Of(s.Position(s.Absolute), s.Right(-4), s.Bottom(-4), s.Radius(6), s.Background(theme.Card))
	oneLine    = s.Of(s.SingleLine(true), s.MinWidth(0))
	cardTitle  = s.Of(oneLine, theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	cardSub    = s.Of(oneLine, text10, muted)
	// A badge beside a title: rounded-sm bg-accent px-1 text-[10px] leading-4.
	badge = s.Of(s.NoShrink(true), s.Padding(0, 4), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.FontSize(10), s.FixedLineHeight(16), muted)
	// "待更新": rounded-sm bg-warning/8 (/16 in the dark) px-1 text-[10px]
	// leading-4 text-warning-foreground.
	updateBadge = s.Of(s.NoShrink(true), s.Padding(0, 4), s.Radius(theme.RadiusSM), s.FontSize(10), s.FixedLineHeight(16), s.TextColor(theme.WarningForeground))

	// The narrow list: p-3 gap-2; a row's card rounded-xl border
	// bg-background/70 p-3, gap-2 in a machine's, gap-1 in the entry's.
	list    = s.Of(s.Gap(8), s.Padding(12))
	route   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(0, 4), text11, muted)
	rowCard = s.Of(s.Width(s.Fill), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background.Alpha(0.7)))
	rowBox  = s.Of(rowCard, s.Gap(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.4))), fade)
	rowOn   = s.Of(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Accent}))
	rowOff  = s.Of(s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Text.Alpha(0.2)))
	rowName = s.Of(oneLine, s.Grow(1), theme.TextSM, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	// A badge of the list: rounded-sm bg-accent px-1.5 py-0.5 text-[10px].
	rowBadge = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), text10, muted)
	// A wire's label in the list: rounded-full border bg-background px-2
	// py-0.5 text-[10px].
	rowPill = s.Of(s.NoShrink(true), s.Padding(2, 8), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background), text10)
	// The line down the left of a nested row: w-px bg-border.
	rail = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Width(1), s.Background(s.Palette.Border))
	dot2 = s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true))

	// The meters of a card: the three bars, font-mono, gap-2 between them.
	meterGrid = s.Of(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(8))
	meterHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(4), s.FontSize(10), s.FixedLineHeight(10))
	// leadingNone takes a text of 10 to the height of leading-none, which
	// MyGo draws no shorter than the font, 14: its glyphs stay where the
	// web's are.
	leadingNone = s.Margin(-2, 0, -2, 0)
	meterValue  = s.TextColor(s.Palette.Text.Alpha(0.85))
	rates       = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), text10, muted)
)

// node is the node of an id the model holds.
func (p *page) node(id string) *state.Node {
	nodes := p.m.Nodes.Peek()
	return nodes[slices.IndexFunc(nodes, func(n *state.Node) bool { return n.ID == id })]
}

// topology makes the section of the map.
func (p *page) topology() {
	hub := p.act.Hub().URL
	u, err := url.Parse(hub)
	if err != nil {
		panic(err)
	}
	via := routeVia(u)
	shapes := ui.NewMemoFunc(func() []shape {
		var out []shape
		for _, n := range p.m.Nodes.Get() {
			i := n.Info.Get()
			out = append(out, shape{n.ID, i.State, i.Kind, i.Transport, i.SshHost, i.WslDistro, i.EntryHost})
		}
		return out
	}, slices.Equal[[]shape])
	entry := ui.NewMemo(func() entryRoot {
		title := "入口"
		if i := slices.IndexFunc(p.m.Entries.Get(), func(e *hubv1.Entry) bool { return e.Origin == hub }); i >= 0 && p.m.Entries.Get()[i].Title != "" {
			title = p.m.Entries.Get()[i].Title
		}
		return entryRoot{title, hub}
	})
	tree := ui.NewMemoFunc(func() *topoNode {
		nodes, order := map[string]*hubv1.Node{}, []string{}
		for _, sh := range shapes.Get() {
			nodes[sh.id] = &hubv1.Node{State: sh.state, Kind: sh.kind, Transport: sh.transport, SshHost: sh.sshHost, WslDistro: sh.distro, EntryHost: sh.entryHost}
			order = append(order, sh.id)
		}
		return buildTopology(nodes, order, entry.Get())
	}, nil)

	ui.Show(func() bool { return p.m.Stream.Get() == state.Connecting && len(p.m.Nodes.Get()) == 0 }, func() {
		ui.Row().Style(syncing).Children(func() {
			icon.Spinner(16, "")
			ui.Text("正在同步节点拓扑…")
		})
	}, func() {
		box := ui.Column().Label("机器拓扑").Style(section)
		size := box.Size()
		// The width inside the section's border.
		width := func() float32 { return max(0, size.Get().Width-2) }
		box.Children(func() {
			ui.DynamicOn(func() bool { return width() > 0 && width() < wideFrom }, func(narrow bool) {
				if narrow {
					p.narrowList(tree, via)
				} else {
					p.canvas(tree, via, width)
				}
			})
		})
	})
}

// canvas is the wide map: the tree's cards at their places, scaled to fit
// the section or zoomed, and dragged while wider than it.
func (p *page) canvas(tree *ui.Memo[*topoNode], via string, width func() float32) {
	lay := ui.NewMemoFunc(func() layout { return layoutTopology(tree.Get(), via) }, nil)
	// zoom is the scale chosen, 0 for the one that fits.
	zoom := ui.NewSignal[float32](0)
	scale := ui.NewMemo(func() float32 {
		if z := zoom.Get(); z > 0 {
			return z
		}
		if w := width(); w > 0 {
			return min(1, max(fitMin, (w-2*pad)/lay.Get().width))
		}
		return 1
	})
	overflows := ui.NewMemo(func() bool { return lay.Get().width*scale.Get()+2*pad > width() || zoom.Get() > 0 })
	zoomBy := func(f float32) { zoom.Set(min(zoomMax, max(zoomMin, scale.Peek()*f))) }
	scroll := ui.NewScrollState()
	// dragFrom is where a drag of the mouse began, and the scroll then;
	// nil while none drags.
	var dragFrom *struct{ x, left float32 }

	var view ui.Element
	ui.Box().Ref(&view).Label("拓扑画布").TrackScroll(scroll).Style(s.Overflow(s.ScrollX), s.When(overflows, grab)).Draw(func(pt *ui.Painter, r ui.Rect) {
		step := dotStep * scale.Peek()
		for y := r.Y + step/2; y < r.Y+r.H; y += step {
			for x := r.X + step/2; x < r.X+r.W; x += step {
				pt.Fill(ui.Rect{X: x - dotSize/2, Y: y - dotSize/2, W: dotSize, H: dotSize}, s.Palette.Border, dotSize/2)
			}
		}
	}).OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if overflows.Peek() && ev.Pointer == ui.PointerMouse && ev.Button == 0 {
				dragFrom = &struct{ x, left float32 }{ev.Window.X, scroll.X()}
			}
		case ui.PointerMove:
			if dragFrom != nil {
				view.ScrollTo(dragFrom.left-(ev.Window.X-dragFrom.x), 0)
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragFrom = nil
		}
	}).Children(func() {
		// mx-auto: in a container that scrolls sideways, the room left is
		// given by hand.
		ui.Box().Style(s.MarginLeft(func() float32 { return max(0, (width()-lay.Get().width*scale.Get()-2*pad)/2) }), s.Overflow(s.Clip),
			s.Width(func() s.Length { return s.Px(lay.Get().width*scale.Get() + 2*pad) }),
			s.Height(func() s.Length { return s.Px(lay.Get().height*scale.Get() + 2*pad) })).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(pad), s.Top(pad), s.Origin(0, 0), s.Scale(scale.Get),
				s.Width(func() s.Length { return s.Px(lay.Get().width) }), s.Height(func() s.Length { return s.Px(lay.Get().height) })).Children(func() {
				ui.For(func() []column { return lay.Get().columns }, func(c column) string { return c.title }, func(c column) {
					ui.Text(c.title).Style(colTitle, s.Left(c.x))
				})
				p.wires(lay)
				p.clientCard(lay)
				ui.For(func() []placed { return lay.Get().nodes }, func(pl placed) string { return pl.id }, func(pl placed) {
					if pl.root {
						entryCard(pl)
					} else {
						p.machineCard(p.node(pl.id), pl)
					}
				})
				ui.For(func() []edge { return lay.Get().edges }, func(e edge) string { return e.id }, func(e edge) {
					if e.label != "" {
						ui.Text(e.label).Style(pillBox, links[e.state].pill, s.Left(e.wire.label.x), s.Top(e.wire.label.y)).IgnoreInput(true)
					}
				})
			})
		})
	})
	ui.Effect(func() {
		scale.Get()
		view.Repaint()
	})

	ui.Row().Style(foot).Children(func() {
		ui.Row().Style(legend).Label("连线图例").Children(func() {
			for _, l := range links {
				ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
					ui.Box().Style(s.Width(18), s.Height(4)).Draw(func(pt *ui.Painter, r ui.Rect) {
						line := new(ui.Path).MoveTo(r.X, r.Y+r.H/2).LineTo(r.X+r.W, r.Y+r.H/2).Cap(ui.ButtCap)
						if l.dash != nil {
							line.Dash(0, l.dash...)
						}
						pt.StrokePath(line, l.width+0.25, l.wire)
					})
					ui.Text(l.title)
				})
			}
		})
		ui.Row().Style(zoomBox).Children(func() {
			zoomButton := func(name string, ico *ui.SVG, disabled func() bool, onClick func()) {
				ui.Button("").Label(name).Style(theme.Ghost, theme.ButtonIconXS, either(p.sm, none, tallIcon)).Disabled(disabled).OnClick(onClick).Children(func() {
					icon.Of(ico, 14).Style(s.Opacity(0.8))
				})
			}
			zoomButton("缩小", icon.Minus, func() bool { return scale.Get() <= zoomMin }, func() { zoomBy(0.85) })
			zoomButton("放大", icon.Plus, func() bool { return scale.Get() >= zoomMax }, func() { zoomBy(1.2) })
			zoomButton("适应宽度", icon.Maximize, func() bool { return zoom.Get() == 0 }, func() { zoom.Set(0) })
		})
	})
}

// wires draws the canvas's wires, under its cards.
func (p *page) wires(lay *ui.Memo[layout]) {
	type drawn struct {
		path *ui.Path
		look look
	}
	paths := ui.NewMemoFunc(func() []drawn {
		var out []drawn
		for _, e := range lay.Get().edges {
			path := ui.MustParsePath(e.wire.d)
			if l := links[e.state]; l.dash != nil {
				path.Dash(0, l.dash...)
			}
			out = append(out, drawn{path, links[e.state]})
		}
		return out
	}, nil)
	var el ui.Element
	ui.Box().Ref(&el).IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.Transform(ui.Translation(r.X, r.Y), func() {
			for _, d := range paths.Peek() {
				pt.StrokePath(d.path, d.look.width, d.look.wire)
			}
		})
	})
	ui.Effect(func() {
		paths.Get()
		el.Repaint()
	})
}

// clientCard is this device's card, at the left of the canvas.
func (p *page) clientCard(lay *ui.Memo[layout]) {
	title := func() string {
		if me := p.m.Me.Get(); me != nil {
			return me.Title
		}
		return deviceTitle()
	}
	ui.Row().Label("此设备").Tooltip(title).Style(cardBox, s.Width(client.w), s.Height(client.h), s.Padding(0, 12), s.Gap(10),
		s.Left(0), s.Top(func() s.Length { return s.Px(lay.Get().client.y) })).Children(func() {
		ui.Box().Style(tile, s.Width(32), s.Height(32)).Children(func() {
			icon.Of(deviceIcon, 16)
			ui.Box().Style(cornerDot, s.Background(theme.ChartUsage))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(cardTitle)
			ui.Text(deviceKind()).Style(oneLine, text11, muted)
		})
	})
}

// entryCard is the card of the entry that roots the tree when it runs no
// node.
func entryCard(pl placed) {
	tip := pl.entry.origin
	if tip == "" {
		tip = pl.entry.title
	}
	ui.Column().Label(pl.entry.title).Tooltip(tip).Style(cardBox, s.Justify(s.Center), s.Gap(8), s.Left(pl.at.x), s.Top(pl.at.y)).Children(func() {
		ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
			ui.Box().Style(tile).Children(func() {
				icon.Of(icon.Server, 14)
				ui.Box().Style(cornerDot, s.Background(links[online].dot))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
					ui.Text(pl.entry.title).Style(cardTitle)
					ui.Text("入口").Style(badge)
				})
				if pl.entry.origin != "" {
					ui.Text(pl.entry.origin).Style(cardSub)
				}
			})
		})
	})
}

// machine is what a card of a machine follows.
type machine struct {
	n     *state.Node
	e     *health.Entry
	info  func() *hubv1.Node
	state func() linkState
	// current is the last sample: streamed, else the one the hub had.
	current func() *nodev1.NodeHealth
	// measured says the sample has figures to show.
	measured func() bool
}

func (p *page) machine(n *state.Node) machine {
	e := p.health.Watch(n, false)
	mc := machine{n: n, e: e, info: n.Info.Get, state: func() linkState { return linkStateOf(n.Info.Get().State) }}
	mc.current = func() *nodev1.NodeHealth {
		if h := e.Health.Get(); h != nil {
			return h
		}
		return n.Info.Get().Info.GetHealth()
	}
	mc.measured = func() bool { return mc.state() == online && mc.current().GetMemTotalBytes() > 0 }
	return mc
}

// pending is what tells that a node online waits for another build, "" for
// none (pendingUpdate).
func pending(n *hubv1.Node) string {
	if n.State != hubv1.NodeState_NODE_STATE_ONLINE || n.PendingBuild == "" {
		return ""
	}
	return fmt.Sprintf("节点有新版本（%s），当前对话结束后自动更新", n.PendingBuild)
}

// pendingBadge is "待更新", told in full in its tip, while the node waits
// for another build.
func pendingBadge(n *state.Node) {
	c := ui.Current()
	note := func() string { return pending(n.Info.Get()) }
	ui.Text("待更新").Tooltip(note).Hidden(func() bool { return note() == "" }).Style(updateBadge, s.Background(func() s.Color {
		if c.Theme().Dark {
			return s.Palette.Warning.Alpha(0.16)
		}
		return s.Palette.Warning.Alpha(0.08)
	}))
}

// machineCard is a machine's card on the canvas, which chooses it.
func (p *page) machineCard(n *state.Node, pl placed) {
	mc := p.machine(n)
	chosen := func() bool { return p.selected.Get() == n.ID }
	ui.Column().Role(ui.RoleButton).Focusable().Label(func() string { return mc.info().Title }).Checked(chosen).
		Style(machineBox, s.Left(pl.at.x), s.Top(pl.at.y), s.When(func() bool { return mc.state() == offline }, dashed), s.When(chosen, chosenBox), hoverEdge).
		OnClick(func() { p.selected.Set(n.ID) }).Children(func() {
		ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
			ui.Box().Style(tile).Children(func() {
				ui.Icon(func() *ui.SVG {
					if pl.isHub || mc.info().Info.GetOs() == "linux" {
						return icon.Server
					}
					return icon.Monitor
				}).Style(s.Width(14), s.Height(14))
				ui.DynamicOn(mc.state, func(st linkState) {
					if st == connecting {
						icon.Spinner(12, "").Style(cornerSpin)
					} else {
						ui.Box().Style(cornerDot, s.Background(links[st].dot))
					}
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Row().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
					ui.Text(func() string { return mc.info().Title }).Style(cardTitle)
					if pl.isHub {
						ui.Text("本机").Style(badge)
					}
					pendingBadge(n)
				})
				ui.Text(func() string {
					info := mc.info()
					switch mc.state() {
					case online:
						if up := mc.current().GetUptimeSeconds(); up > 0 {
							return "运行 " + health.FormatCompactUptime(up)
						}
						return info.Info.GetOs() + "/" + info.Info.GetArch()
					case connecting:
						return cmp.Or(info.Phase, "连接中") + "…"
					}
					return cmp.Or(info.Error, "离线")
				}).Style(cardSub, s.When(func() bool { return mc.state() == offline }, s.TextColor(theme.DestructiveForeground)))
			})
		})
		ui.Show(mc.measured, func() { meters(mc.current, true) }, func() {
			ui.Text(func() string {
				if mc.state() == online {
					return "正在采集遥测…"
				}
				return mc.info().Transport
			}).Style(cardSub)
		})
	})
}

// meters are the bars of a sample's processor, memory and disk, and its
// throughput unless compact (CardMeters).
func meters(cur func() *nodev1.NodeHealth, compact bool) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Box().Style(meterGrid).Children(func() {
			miniMeter("CPU", func() int { return min(100, max(0, format.Round(cur().GetCpuPercent()))) })
			miniMeter("内存", func() int { return health.PercentOf(cur().GetMemUsedBytes(), cur().GetMemTotalBytes()) })
			miniMeter("磁盘", func() int { return health.PercentOf(cur().GetDiskUsedBytes(), cur().GetDiskTotalBytes()) })
		})
		if !compact {
			ui.Row().Style(rates).Hidden(func() bool { return cur().GetNetRxBytesPerSec() <= 0 && cur().GetNetTxBytesPerSec() <= 0 }).Children(func() {
				rate(icon.ArrowDown, theme.ChartNetDown, 10, func() float64 { return cur().GetNetRxBytesPerSec() }).Style(s.Gap(2))
				rate(icon.ArrowUp, theme.ChartNetUp, 10, func() float64 { return cur().GetNetTxBytesPerSec() }).Style(s.Gap(2))
			})
		}
	})
}

// rate is a throughput after its arrow.
func rate(arrow *ui.SVG, color s.Color, size float32, bytesPerSec func() float64) ui.Element {
	return ui.Row().Children(func() {
		icon.Of(arrow, size).Style(s.TextColor(color))
		ui.Text(func() string { return health.FormatBinaryRate(bytesPerSec()) })
	})
}

func miniMeter(label string, pct func() int) {
	ui.Column().Style(s.Gap(2), s.MinWidth(0)).Children(func() {
		ui.Row().Style(meterHead).Children(func() {
			ui.Text(label).Style(muted, leadingNone)
			ui.Text(func() string { return fmt.Sprintf("%d%%", pct()) }).Style(meterValue, leadingNone)
		})
		usageBar(func() float64 { return float64(pct()) }).Style(s.Height(4))
	})
}

// narrowList is the narrow map: the tree's rows, indented by depth.
func (p *page) narrowList(tree *ui.Memo[*topoNode], via string) {
	rows := ui.NewMemoFunc(func() []flatRow { return flattenTopology(tree.Get()) }, slices.Equal[[]flatRow])
	ui.Column().Style(list).Children(func() {
		ui.Row().Style(route).Children(func() {
			ui.Box().Style(theme.Dot, s.Background(theme.ChartUsage))
			ui.Text("此设备通过 " + via + " 连接 Hub")
		})
		ui.For(rows, func(r flatRow) string { return r.id }, func(r flatRow) {
			if r.root {
				entryRow(r.entry)
			} else {
				p.machineRow(p.node(r.id), r)
			}
		})
	})
}

func entryRow(e entryRoot) {
	ui.Column().Label(e.title).Style(rowCard, s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Box().Style(dot2, s.Background(links[online].dot))
			ui.Text(e.title).Style(rowName)
			ui.Text("入口").Style(rowBadge)
		})
		if e.origin != "" {
			ui.Text(e.origin).Style(oneLine, theme.TextXS, muted)
		}
	})
}

// machineRow is a machine's row of the narrow list, which chooses it.
func (p *page) machineRow(n *state.Node, r flatRow) {
	mc := p.machine(n)
	chosen := func() bool { return p.selected.Get() == n.ID }
	ui.Box().Style(s.Padding(0, 0, 0, float32(r.depth)*indent)).Children(func() {
		if r.depth > 0 {
			ui.Box().Style(rail, s.Left(float32(r.depth-1)*indent+8))
		}
		ui.Column().Role(ui.RoleButton).Focusable().Label(func() string { return mc.info().Title }).Checked(chosen).
			Style(rowBox, s.When(func() bool { return mc.state() == offline }, rowOff), s.When(chosen, rowOn)).
			OnClick(func() { p.selected.Set(n.ID) }).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Box().Style(dot2, s.Background(func() s.Color { return links[mc.state()].dot }))
				ui.Text(func() string { return mc.info().Title }).Style(rowName)
				if r.isHub {
					ui.Text("Hub").Style(rowBadge)
				}
				pendingBadge(n)
				if r.linkLabel != "" {
					ui.Text(r.linkLabel).Style(rowPill, s.Dynamic(func() s.Attr { return links[mc.state()].pill }))
				}
				ui.Text(func() string { return health.FormatCompactUptime(mc.current().GetUptimeSeconds()) }).Style(s.NoShrink(true), text11, muted).
					Hidden(func() bool { return mc.state() != online || mc.current().GetUptimeSeconds() == 0 })
			})
			ui.DynamicOn(func() int {
				switch {
				case mc.measured():
					return 0
				case mc.state() == online:
					return 1
				}
				return 2
			}, func(k int) {
				switch k {
				case 0:
					meters(mc.current, false)
				case 1:
					ui.Text("正在采集遥测…").Style(text11, muted)
				default:
					ui.Text(func() string {
						if mc.state() == connecting {
							return cmp.Or(mc.info().Phase, "连接中") + "…"
						}
						return cmp.Or(mc.info().Error, "离线")
					}).Style(oneLine, theme.TextXS, muted)
				}
			})
		})
	})
}

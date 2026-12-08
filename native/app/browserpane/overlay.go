package browserpane

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/webannotations"
)

const (
	// hoverEvery is how often at most the pointer asks what is under it, as
	// the web's 60 ms.
	hoverEvery = 60 * time.Millisecond
	// dragMin is how far, in the page's pixels, the pointer goes for a press
	// to be a region and not a click.
	dragMin = 6
	// pinSide is a pin's size, size-5.
	pinSide = 20
	// cardMax is the comment card's max-w-sm.
	cardMax = 384
)

var (
	pinStyle = s.Of(s.Position(s.Absolute), s.Width(pinSide), s.Height(pinSide), s.Radius(pinSide/2), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent),
		s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Background}, s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.1)}))
	pinNumber = s.Of(s.TextColor(s.Palette.AccentText), s.FontSize(11), s.FontWeight(s.Semibold), s.FontFeatures("tnum"))
	capture   = s.Of(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.Cursor(s.CursorCrosshair))
	// The hover box: border-2 border-primary on bg-primary/12, rounded-xs.
	hoverBox   = s.Of(s.Position(s.Absolute), s.Radius(2), s.BorderWidth(2), s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.12)))
	dragStyle  = s.Of(s.Position(s.Absolute), s.BorderWidth(2), s.BorderStyle(s.Dashed), s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.15)))
	boxLabel   = s.Of(s.Position(s.Absolute), s.Top(-20), s.Left(0), s.MaxWidth(240), s.SingleLine(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.Accent), theme.Mono, s.FontSize(10), s.FixedLineHeight(14), s.TextColor(s.Palette.AccentText), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.1)}))
	commentBox = s.Of(s.Position(s.Absolute), s.Bottom(12), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowPanel)
	cardHead   = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(8), s.Margin(0, 0, 12, 0))
	cardTitle  = s.Of(theme.TextXS, s.FontWeight(s.Medium), s.SingleLine(true))
	cardDetail = s.Of(s.Margin(2, 0, 0, 0), theme.Mono, s.FontSize(10), s.FixedLineHeight(14), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	cardClose  = s.Of(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// The comment field: rounded-lg border on the card, px-2.5 py-1.5 text-xs.
	commentField = s.Of(s.Width(s.Fill), s.MinHeight(0), s.Padding(6, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), theme.TextXS,
		s.PlaceholderColor(s.Palette.TextMuted), s.Focused(s.BorderColor(s.Palette.BorderStrong), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus.Alpha(0.25)})))
	cardButtons = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(6), s.Margin(12, 0, 0, 0))
	// The pill: rounded-full border on the popover at 95%, px-2.5 py-1 text-xs.
	pillRow = s.Of(s.Position(s.Absolute), s.Top(8), s.Left(0), s.Right(0), s.Direction(s.Horizontal), s.Justify(s.Center))
	pillBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover.Alpha(0.95)),
		theme.TextXS, s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
)

// pill is a round note over the page, with a spinner while spinning.
func pill(text func() string, spinning bool) {
	ui.Row().Style(pillRow).Children(func() {
		ui.Row().Style(pillBox).Children(func() {
			if spinning {
				icon.Spinner(12, "加载中")
			}
			ui.Text(text)
		})
	})
}

// hit is the element under the pointer, which the page told: its box, and
// a label for it.
type hit struct {
	rect  webannotations.Rect
	label string
}

// noteLayer is what the notes draw over a page, for the stream and the
// forwarded page alike (AnnotationOverlay): the numbered pins of the notes
// taken on this page, the layer that takes the pointer while annotating,
// the box under it, the comment card, and a pill while a note is taken.
type noteLayer struct {
	scope, tab string
	url        func() string
	// page is the page's size, scale how many of the surface's DIPs a pixel
	// of the page takes, and size the surface's.
	page       func() (w, h float32)
	scale      func() float32
	size       ui.Reader[ui.Size]
	annotating *ui.Signal[bool]
	spaceHeld  func() bool
	hover      *ui.Signal[*hit]
	// clear takes the box under the pointer away, as the pointer leaves or
	// Space is held.
	clear func()
	// ask has the page tell what is at a point; point and area have it tell
	// what a click and a drag take, and call done with nothing when it
	// failed, which they say.
	ask   func(x, y float32)
	point func(x, y float32, done func(*webannotations.Annotation))
	area  func(r webannotations.Rect, done func(*webannotations.Annotation))
}

func (o *noteLayer) view() {
	pending := ui.NewSignal[*webannotations.Annotation](nil)
	comment := ui.NewSignal("")
	capturing := ui.NewSignal(false)
	drag := ui.NewSignal[*webannotations.Rect](nil)
	var origin *struct{ x, y float32 }
	var last time.Time
	// Leaving annotation, or the tab, lets go of what was begun.
	ui.Watch(o.annotating.Get, func(bool, bool) {
		drag.Set(nil)
		pending.Set(nil)
		comment.Set("")
	})
	ui.Watch(func() bool { return o.spaceHeld() }, func(held, _ bool) {
		if held {
			o.clear()
		}
	})
	anns := webannotations.Of(o.scope)

	// The pins: each note of this page, numbered as the dock numbers it.
	ui.For(func() []*webannotations.Annotation {
		var mine []*webannotations.Annotation
		for _, a := range anns.Get() {
			if a.TabName == o.tab && a.URL == o.url() {
				mine = append(mine, a)
			}
		}
		return mine
	}, func(a *webannotations.Annotation) *webannotations.Annotation { return a }, func(a *webannotations.Annotation) {
		number := func() int {
			for i, b := range anns.Get() {
				if b == a {
					return i + 1
				}
			}
			return 0
		}
		tip := a.Comment
		if tip == "" {
			tip = "框选批注"
			if a.Element != nil {
				tip = "<" + a.Element.Tag + ">"
			}
		}
		ui.Box().Style(pinStyle, s.Left(func() s.Length { return s.Px(max(4, a.Bounds.X*o.scale()) - pinSide/2) }),
			s.Top(func() s.Length { return s.Px(max(4, a.Bounds.Y*o.scale()) - pinSide/2) })).Tooltip(tip).Children(func() {
			ui.Text(func() string { return strconv.Itoa(number()) }).Style(pinNumber)
		})
	})

	toPage := func(x, y float32) (float32, float32) {
		pw, ph := o.page()
		w, h := max(1, o.size.Peek().Width), max(1, o.size.Peek().Height)
		return min(max(x/w*pw, 0), pw), min(max(y/h*ph, 0), ph)
	}
	run := func(fn func(done func(*webannotations.Annotation))) {
		if capturing.Peek() {
			return
		}
		capturing.Set(true)
		fn(func(res *webannotations.Annotation) {
			capturing.Set(false)
			if res != nil {
				pending.Set(res)
				comment.Set("")
			}
		})
	}
	ui.Show(func() bool { return o.annotating.Get() && !o.spaceHeld() }, func() {
		ui.Box().Style(capture).Label("网页批注覆盖层").
			OnPointerMove(func(x, y float32) {
				if now := time.Now(); now.Sub(last) >= hoverEvery {
					last = now
					px, py := toPage(x, y)
					o.ask(px, py)
				}
			}).OnHover(func(in bool) {
			if !in && origin == nil {
				o.clear()
			}
		}).OnPointer(func(ev ui.PointerEvent) {
			px, py := toPage(ev.X, ev.Y)
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				pending.Set(nil)
				origin = &struct{ x, y float32 }{px, py}
				drag.Set(nil)
			case ui.PointerMove:
				if origin != nil {
					drag.Set(&webannotations.Rect{X: min(origin.x, px), Y: min(origin.y, py), Width: abs(px - origin.x), Height: abs(py - origin.y)})
				}
			case ui.PointerRelease:
				if origin == nil {
					return
				}
				from := *origin
				origin = nil
				dx, dy := abs(px-from.x), abs(py-from.y)
				drag.Set(nil)
				if dx > dragMin || dy > dragMin {
					rect := webannotations.Rect{X: min(from.x, px), Y: min(from.y, py), Width: dx, Height: dy}
					run(func(done func(*webannotations.Annotation)) { o.area(rect, done) })
				} else {
					run(func(done func(*webannotations.Annotation)) { o.point(px, py, done) })
				}
			}
		}).Children(func() {
			ui.Show(func() bool { return drag.Get() == nil && o.hover.Get() != nil }, func() {
				ui.Box().Style(hoverBox, s.Left(func() s.Length { return s.Px(o.hover.Get().rect.X * o.scale()) }), s.Top(func() s.Length { return s.Px(o.hover.Get().rect.Y * o.scale()) }),
					s.Width(func() s.Length { return s.Px(o.hover.Get().rect.Width * o.scale()) }), s.Height(func() s.Length { return s.Px(o.hover.Get().rect.Height * o.scale()) })).Children(func() {
					ui.Show(func() bool { return o.hover.Get().label != "" }, func() { ui.Text(func() string { return o.hover.Get().label }).Style(boxLabel) })
				})
			})
			ui.Show(func() bool { return drag.Get() != nil }, func() {
				ui.Box().Style(dragStyle, s.Left(func() s.Length { return s.Px(drag.Get().X * o.scale()) }), s.Top(func() s.Length { return s.Px(drag.Get().Y * o.scale()) }),
					s.Width(func() s.Length { return s.Px(drag.Get().Width * o.scale()) }), s.Height(func() s.Length { return s.Px(drag.Get().Height * o.scale()) })).Children(func() {
					ui.Text(func() string {
						d := drag.Get()
						return strconv.Itoa(round(d.Width)) + "×" + strconv.Itoa(round(d.Height))
					}).Style(boxLabel, s.FontFeatures("tnum"))
				})
			})
		})
	})

	// The comment card, once a point or a region was taken.
	ui.Show(func() bool { return pending.Get() != nil }, func() {
		cancel := func() { pending.Set(nil) }
		submit := func() {
			a := *pending.Peek()
			a.Comment = strings.TrimSpace(comment.Peek())
			a.IncludeScreenshot = a.Attachment != nil
			webannotations.Add(o.scope, a)
			pending.Set(nil)
			comment.Set("")
		}
		width := func() float32 { return min(cardMax, o.size.Get().Width-24) }
		ui.Column().Style(commentBox, s.Width(func() s.Length { return s.Px(width()) }), s.Left(func() s.Length { return s.Px((o.size.Get().Width - width()) / 2) })).
			Role(ui.RoleDialog).Label("添加网页批注").Children(func() {
			p := pending.Peek()
			ui.Row().Style(cardHead).Children(func() {
				ui.Column().Style(s.MinWidth(0), s.Grow(1)).Children(func() {
					ui.Text(webannotations.Title(p)).Style(cardTitle)
					ui.Text(webannotations.Detail(p, " 个命中元素")).Style(cardDetail)
				})
				ui.ButtonBase().Style(cardClose).Label("取消批注").OnClick(cancel).Children(func() { icon.Of(icon.X, 14) })
			})
			ui.TextArea(comment).Placeholder("写下修改意见…（"+keys.Caps("mod+enter")[0]+"+Enter 提交）").Lines(2, 2).OnTextKey(func(ev ui.TextKey) bool {
				switch {
				case ev.Key == ui.KeyEscape:
					cancel()
				case ev.Key == ui.KeyEnter && ev.Mods == ui.Cmd:
					submit()
				default:
					return false
				}
				return true
			}).AutoFocus().Label("批注内容").Style(commentField)
			ui.Row().Style(cardButtons).Children(func() {
				ui.Button("取消").Style(theme.Ghost, theme.ButtonXS).OnClick(cancel)
				ui.Button("添加批注").Style(theme.Primary, theme.ButtonXS).OnClick(submit)
			})
		})
	})

	ui.Show(capturing.Get, func() { pill(func() string { return "正在截取批注…" }, true) })
}

func abs(v float32) float32 { return max(v, -v) }

func round(v float32) int { return int(v + 0.5) }

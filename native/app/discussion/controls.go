package discussion

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The controls of the setup: the selects and the switch the web draws as the
// browser's own and as ui/switch.tsx.

// option is a choice of a select: its value, and what it says.
type option struct{ value, label string }

var (
	// A select of the participants' rows: rounded-md border border-border/70
	// bg-card px-2 py-1 text-xs.
	selectLook = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(4, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)),
		s.Background(theme.Card), theme.TextXS, s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer), s.MinWidth(0),
		s.Focused(), s.FocusVisible(s.BorderColor(theme.Clay.Alpha(0.5))), s.Hover(s.BorderColor(theme.Clay.Alpha(0.3))))
	// The select of an agent's option, inside the label that names it: no
	// frame of its own.
	bareSelect = s.Of(s.BorderWidth(0), s.Background(s.Transparent), s.Padding(2, 0), s.Hover(s.BorderColor(s.Transparent)), s.FocusVisible(s.BorderColor(s.Transparent)))
	// The popup: rounded-lg border bg-popover shadow-lg/5 p-1, an item
	// min-h-7 text-xs.
	popupLook  = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.MaxHeight(320))
	optionLook = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinHeight(28), s.Padding(4, 16, 4, 8), s.Radius(theme.RadiusSM), theme.TextXS,
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.Background(s.Palette.SurfaceHover)))
	// A switch: p-0.5, a knob size-4 on a track twice as wide, bg-primary on.
	track = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2), s.Radius(999), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Width(32), s.Height(20),
		s.Background(theme.Input), s.Checked(s.Background(s.Palette.Accent)), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}))
	knob = s.Of(s.Width(16), s.Height(16), s.Radius(999), s.Background(s.Palette.Background), theme.ShadowSM, ui.Animate(&ui.Transition{Pose: true, Colors: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}))
)

// pick is a select choosing into value among options, the one whose value
// it is shown; a value none has shows blank.
func pick(value *ui.Signal[string], options []option, name func() string, look ...s.Attr) ui.Element {
	sel := ui.SelectBase(value)
	label := func(v string) string {
		for _, o := range options {
			if o.value == v {
				return o.label
			}
		}
		return ""
	}
	sel.Trigger.Label(name).FocusRing(false).Style(selectLook).Style(look...).Children(func() {
		ui.Text(func() string { return label(value.Get()) }).Style(s.SingleLine(true), s.MinWidth(0), s.Grow(1))
		icon.Of(icon.ChevronDown, 12).Style(s.Opacity(0.5))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(popupLook)
		for _, o := range options {
			sel.Item(o.value).Label(o.label).Style(optionLook).Children(func() {
				icon.Of(icon.Check, 14).Style(s.Invisible(func() bool { return value.Get() != o.value }))
				ui.Text(o.label)
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start})
	return sel.Trigger
}

// toggle is a switch turning on on and off.
func toggle(on *ui.Signal[bool], name string) {
	ui.SwitchBase(on).Label(name).Style(track).Children(func() {
		ui.Box().Style(knob, s.Dynamic(func() s.Attr {
			if on.Get() {
				return s.X(12)
			}
			if theme.Current().Dark.Get() {
				return s.Background(s.Palette.TextMuted)
			}
			return s.Of()
		}))
	})
}

// bridge is a signal for a control: it follows get, and what the control
// sets in it goes to set.
func bridge[T comparable](get func() T, set func(T)) *ui.Signal[T] {
	sig := ui.NewSignal(ui.Untrack(get))
	ui.Watch(get, func(v, _ T) { sig.Set(v) })
	ui.Watch(sig.Get, func(v, _ T) {
		if v != ui.Untrack(get) {
			set(v)
		}
	})
	return sig
}

package settingsui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The blocks of a settings page and the controls of their rows, as
// SettingsSection.tsx and controls.tsx draw them.

// roomyRow is the width from which a row puts its control beside its
// title, the @[32rem] of its container query.
const roomyRow = 512

// switchTime is how long a switch's knob takes to cross, its
// transition's .15s.
const switchTime = 150 * time.Millisecond

var (
	// A section's head: min-h-7, its title and action apart, gap-4, mb-3;
	// the title font-semibold text-base.
	sectionHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.MinHeight(28), s.Gap(16), s.Margin(0, 0, 12, 0))
	sectionTitle = s.Of(s.FontSize(16), s.FixedLineHeight(24), s.FontWeight(s.Semibold))
	// The rows' group: rounded-xl, border-border/60, bg-card/40, shadow-xs/5;
	// a line of border-border/50 between its rows.
	groupBox  = s.Of(s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Background(theme.Card.Alpha(0.4)), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}), s.Gap(1))
	groupRule = s.Rule{Width: 1, Color: s.Palette.Border.Alpha(0.5)}
	// A row: py-3, px-3 (px-4 from sm). Its title and control stack, gap-3,
	// or stand side by side, centered, gap-8 when the row is roomy.
	rowBox     = s.Of(s.PaddingY(12))
	padNarrow  = s.PaddingX(12)
	padWide    = s.PaddingX(16)
	stacked    = s.Of(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(12))
	beside     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12))
	besideWide = s.Of(beside, s.Gap(32))
	lead       = s.Of(s.Grow(1), s.Shrink(1), s.MinWidth(0))
	// Its title: min-h-5, gap-1.5, font-medium text-sm; what it explains
	// below, mt-0.5, at most max-w-2xl, text-xs muted.
	titleRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(20), s.Gap(6))
	titleText = s.Of(theme.TextSM, s.FontWeight(s.Medium))
	descText  = s.Of(s.Margin(2, 0, 0, 0), s.MaxWidth(672), theme.TextXS, muted)
	// The control's place: gap-2, at the start, or at the end beside the title.
	controlBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true))
	atEnd      = s.Justify(s.End)
	// The row flashing as a link names it: ring-2 ring-ring/50 rounded-xl.
	flash = s.Of(s.Radius(theme.RadiusXL), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus.Alpha(0.5)}))
	// The row's button back to the default: a ghost size-5, its icon
	// size-3, muted.
	resetLook = s.Of(theme.ButtonIconXS, s.Width(20), s.Height(20), s.TextColor(s.Palette.TextMuted))
	// What a group shows with nothing to list: px-4 py-8, text-sm muted,
	// centered.
	emptyBox  = s.Of(s.Padding(32, 16), s.Align(s.Center))
	emptyText = s.Of(theme.TextSM, muted, s.TextAlign(s.Center))
	muted     = s.TextColor(s.Palette.TextMuted)

	// A select's button: a field's look, min-h-7 (min-h-8 under sm), gap-1.5,
	// px-[9px], at least min-w-36, w-44 (the row's width under sm), its
	// icon chevron-down size-3 at 50%; the focus ring only from the keyboard.
	trigger = s.Of(theme.Field, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, 9), s.MinWidth(144), s.Cursor(s.CursorPointer),
		s.Focused(), s.FocusVisible(s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Focus.Alpha(0.24)})))
	triggerWide   = s.Of(s.Height(28), s.Width(176), theme.TextSM)
	triggerNarrow = s.Of(s.Height(32), s.Width(s.Fill), s.FontSize(16), s.FixedLineHeight(24))
	triggerValue  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Grow(1), s.MinWidth(0))
	chevron       = s.Opacity(0.5)
	// Its options: rounded-lg border bg-popover shadow-lg/5, p-1; an option
	// min-h-7 (min-h-8 under sm), rounded-sm, py-1 ps-2 pe-4, gap-2, its
	// check in a column of 1rem, highlighted on bg-accent.
	popup        = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG)
	option       = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(4, 16, 4, 8), s.Radius(theme.RadiusSM), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Focused(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.64)))
	optionWide   = s.Of(s.MinHeight(28), theme.TextSM)
	optionNarrow = s.Of(s.MinHeight(32), s.FontSize(16), s.FixedLineHeight(24))
	oneLine      = s.Of(s.SingleLine(true), s.MinWidth(0))

	// A switch: rounded-full, p-0.5, as wide as two knobs and as high as
	// one and 4; bg-primary on, bg-input off. Its knob: rounded-full,
	// bg-background (bg-muted-foreground off in the dark), shadow-sm/5. The
	// knob is size-4 from sm, size-5 under it.
	track = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(2), s.Radius(999), s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.Background(theme.Input), s.Checked(s.Background(s.Palette.Accent)), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}))
	knob = s.Of(s.Radius(999), theme.ShadowSM, ui.Animate(&ui.Transition{Pose: true, Colors: true, Animation: ui.Animation{Duration: switchTime}}))

	// A segmented control: rounded-lg bg-foreground/[0.06] p-0.5 gap-0.5; a
	// segment h-6 px-2 rounded-md, font-medium text-xs muted, the chosen one
	// on bg-card in the foreground with shadow-xs.
	segGroup = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Padding(2), s.Radius(theme.RadiusLG), s.Background(s.Palette.Text.Alpha(0.06)))
	segment  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Height(24), s.Padding(0, 8), s.Radius(theme.RadiusMD),
		theme.TextXS, s.FontWeight(s.Medium), s.NoWrap(true), muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)),
		s.Checked(s.Background(theme.Card), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS})))

	// A number: [−] n [+], h-8 rounded-lg border-input bg-background; the
	// steps size-8, muted till hovered, their icons size-3.5; the number
	// w-10, centered, text-sm.
	numberBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background))
	stepButton = s.Of(s.Width(32), s.Height(32), s.Padding(0), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Transparent), s.BorderWidth(0),
		muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.4)))
	numberText = s.Of(s.Width(40), s.Height(30), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.TextAlign(s.Center), theme.TextSM, s.FontFeatures("tnum"))

	// A text field: h-8, w-64; under sm the row's width, in text-base.
	fieldWide   = s.Of(s.Width(256))
	fieldNarrow = s.Of(s.Width(s.Fill), s.FontSize(16))
)

// The web's xs and icon-sm buttons as they grow under sm: h-7 text-sm, and
// size-8.
var (
	xsNarrow     = s.Of(s.Height(28), s.Padding(0, 7), s.Gap(4), s.Radius(theme.RadiusMD), theme.TextSM)
	iconSMNarrow = s.Of(s.Width(32), s.Height(32), s.Padding(0))
)

// xs is the size of an xs button, which grows under sm.
func (sh *shell) xs() s.Attr { return pick(sh.sm, theme.ButtonXS, xsNarrow) }

// none is the style that changes nothing.
var none = s.Of()

// pick is the style yes while on holds and no while it does not.
func pick(on func() bool, yes, no s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		if on() {
			return yes
		}
		return no
	})
}

// label is a text of a string, or of a function that it follows.
func label(v any) ui.Element {
	if f, ok := v.(func() string); ok {
		return ui.Text(f)
	}
	return ui.Text(v.(string))
}

// section is a titled block of rows (SettingsSection). id names it for
// the links to it, "" for none; action, unless nil, makes what stands at
// the end of its title.
func (p *page) section(id, title string, action func(), rows func()) {
	el := ui.Column().Style(s.When(p.flashes(id), flash)).Children(func() {
		ui.Row().Style(sectionHead, pick(p.sm, padWide, padNarrow)).Children(func() {
			ui.Text(title).Style(sectionTitle)
			if action != nil {
				action()
			}
		})
		p.group(rows)
	})
	if id != "" {
		p.rows[id] = el
	}
}

// group is the frame of a block's rows (SettingsGroup).
func (p *page) group(rows func()) {
	ui.Column().Style(groupBox).Dividers(groupRule).Children(rows)
}

// row is one setting (SettingsRow).
type row struct {
	// id names it for the links to it.
	id string
	// title and desc are strings, or functions giving them, which the row
	// follows; desc "" or nil shows none.
	title, desc any
	// setting, unless nil, is the device setting the control changes,
	// offered back to its default once changed.
	setting device
	// control makes the control, nil for none.
	control func()
	// toggle says the control is a switch, which stays beside the title in
	// a narrow row.
	toggle bool
	// under makes what shows under the row, nil for nothing.
	under func()
}

func (p *page) row(r row) {
	side := func() bool { return r.toggle || p.roomy() }
	el := ui.Column().Style(rowBox, pick(p.sm, padWide, padNarrow), s.When(p.flashes(r.id), flash)).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			switch {
			case p.roomy():
				return besideWide
			case r.toggle:
				return beside
			}
			return stacked
		})).Children(func() {
			ui.Column().Style(lead).Children(func() {
				ui.Row().Style(titleRow).Children(func() {
					label(r.title).Style(titleText)
					if r.setting != nil {
						resetButton(r.setting)
					}
				})
				if r.desc != nil && r.desc != "" {
					d := label(r.desc).Style(descText)
					if f, ok := r.desc.(func() string); ok {
						d.Hidden(func() bool { return f() == "" })
					}
				}
			})
			if r.control != nil {
				ui.Row().Style(controlBox, s.When(side, atEnd)).Children(r.control)
			}
		})
		if r.under != nil {
			r.under()
		}
	})
	p.rows[r.id] = el
}

// empty is what a group shows with nothing to list (SettingsEmpty).
func empty(text string) {
	ui.Column().Style(emptyBox).Children(func() { ui.Text(text).Style(emptyText) })
}

// device is a device setting a row offers back to its default.
type device interface {
	// changed reports whether the setting is not its default; a binding
	// calling it follows the setting.
	changed() bool
	reset()
}

type deviceSetting[T any] struct {
	cur *settings.Setting[T]
	def T
}

func (d deviceSetting[T]) changed() bool { d.cur.Get(); return !d.cur.IsDefault() }
func (d deviceSetting[T]) reset()        { d.cur.Set(d.def) }

// dev is a device setting of the page's settings, for a row to offer back
// to its default.
func dev[T any](p *page, st *settings.Setting[T]) device {
	return deviceSetting[T]{st, st.Default()}
}

// resetButton shows, while the setting is not its default, the button
// that sets it back.
func resetButton(d device) {
	ui.Show(d.changed, func() {
		ui.Button("").Label("恢复默认").Tooltip("恢复默认").Style(theme.Ghost, resetLook).OnClick(d.reset).Children(func() { icon.Of(icon.Undo2, 12) })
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

// of is the signal of a control of a device setting.
func of[T comparable](st *settings.Setting[T]) *ui.Signal[T] { return bridge(st.Get, st.Set) }

// choice is an option of a select or a segmented control: its value, its
// label, a mark drawn before it (nil for none), and whether it is off.
type choice[T comparable] struct {
	value    T
	label    string
	mark     func()
	disabled bool
}

// choices are options of the values with the labels, in order.
func choices[T comparable](values []T, labels ...string) []choice[T] {
	out := make([]choice[T], len(values))
	for i, v := range values {
		out[i] = choice[T]{value: v, label: labels[i]}
	}
	return out
}

// selectOf is a select of the settings-row size (ChoiceSelect), choosing
// into value, its options opening at its end.
func selectOf[T comparable](p *shell, value *ui.Signal[T], options []choice[T], name string) ui.Element {
	sel := ui.SelectBase(value)
	// A value none of the options has shows blank, as the web's select does:
	// a notification plugin's update may drop the option a channel was saved
	// with, and the hub passes a plugin's fields on as the plugin gives them.
	of := func(v T) choice[T] {
		i := slices.IndexFunc(options, func(o choice[T]) bool { return o.value == v })
		if i < 0 {
			return choice[T]{}
		}
		return options[i]
	}
	sel.Trigger.Label(name).FocusRing(false).Style(trigger, pick(p.sm, triggerWide, triggerNarrow)).Children(func() {
		ui.Row().Style(triggerValue).Children(func() {
			ui.DynamicOn(value.Get, func(v T) {
				o := of(v)
				if o.mark != nil {
					o.mark()
				}
				ui.Text(o.label).Style(oneLine)
			})
		})
		icon.Of(icon.ChevronDown, 12).Style(chevron)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(popup)
		for _, o := range options {
			sel.Item(o.value).Label(o.label).Disabled(o.disabled).Style(option, pick(p.sm, optionWide, optionNarrow)).Children(func() {
				icon.Of(icon.Check, 16).Style(s.Invisible(func() bool { return value.Get() != o.value }))
				if o.mark != nil {
					o.mark()
				}
				ui.Text(o.label)
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End})
	return sel.Trigger
}

// segmented is a segmented control choosing into value (Segmented).
func segmented[T comparable](value *ui.Signal[T], options []choice[T], name string) {
	at := bridge(func() int {
		v := value.Get()
		return slices.IndexFunc(options, func(o choice[T]) bool { return o.value == v })
	}, func(i int) { value.Set(options[i].value) })
	seg := ui.SegmentedBase(at)
	seg.Group.Label(name).Style(segGroup).Children(func() {
		for _, o := range options {
			seg.Segment().Label(o.label).Style(segment).Children(func() { ui.Text(o.label) })
		}
	})
}

// toggle is a switch turning on on and off (Switch).
func toggle(p *shell, on *ui.Signal[bool], name string) ui.Element {
	return ui.SwitchBase(on).Label(name).Style(track, s.Dynamic(func() s.Attr {
		k := float32(20)
		if p.sm() {
			k = 16
		}
		return s.Of(s.Width(2*k), s.Height(k+4))
	})).Children(func() {
		ui.Box().Style(knob, s.Dynamic(func() s.Attr {
			k := float32(20)
			if p.sm() {
				k = 16
			}
			look := s.Of(s.Width(k), s.Height(k), s.Background(s.Palette.Background))
			if on.Get() {
				return s.Of(look, s.X(k-4))
			}
			if theme.Current().Dark.Get() {
				return s.Of(look, s.Background(s.Palette.TextMuted))
			}
			return look
		}))
	})
}

// number is a whole number from lo to hi, which a step or the end of
// typing sets (NumberField).
func number(st *settings.Setting[int], lo, hi int, name string) {
	text := ui.NewSignal(strconv.Itoa(st.Peek()))
	ui.Watch(st.Get, func(v, _ int) { text.Set(strconv.Itoa(v)) })
	set := func(v int) {
		st.Set(min(max(v, lo), hi))
		text.Set(strconv.Itoa(st.Peek()))
	}
	typed := func() {
		if v, err := strconv.Atoi(strings.TrimSpace(text.Peek())); err == nil {
			set(v)
		} else {
			text.Set(strconv.Itoa(st.Peek()))
		}
	}
	ui.Row().Style(numberBox).Children(func() {
		ui.Button("").Label("减小").Style(stepButton).Disabled(func() bool { return st.Get() <= lo }).OnClick(func() { set(st.Peek() - 1) }).
			Children(func() { icon.Of(icon.Minus, 14) })
		ui.TextInput(text).OnSubmit(typed).OnFocus(func(in bool) {
			if !in {
				typed()
			}
		}).Label(name).Style(numberText)
		ui.Button("").Label("增大").Style(stepButton).Disabled(func() bool { return st.Get() >= hi }).OnClick(func() { set(st.Peek() + 1) }).
			Children(func() { icon.Of(icon.Plus, 14) })
	})
}

// textField is text that takes effect once typing ends, on Enter or as the
// field loses the focus, trimmed, and only if it changed (TextField).
func textField(p *shell, value func() string, commit func(string), placeholder func() string, name string) ui.Element {
	text := ui.NewSignal(ui.Untrack(value))
	ui.Watch(value, func(v, _ string) { text.Set(v) })
	done := func() {
		if next := strings.TrimSpace(text.Peek()); next != ui.Untrack(value) {
			commit(next)
		}
	}
	return ui.TextInput(text).Placeholder(placeholder).OnSubmit(func() {
		done()
		p.panel.Focus()
	}).OnFocus(func(in bool) {
		if !in {
			done()
		}
	}).Label(name).Style(theme.Field, pick(p.sm, fieldWide, fieldNarrow))
}

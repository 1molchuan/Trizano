package settingsui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// What the devices, notifications and about pages share: rows whose title
// and words are elements, sections that explain themselves, badges, the
// dialogs they open, and copying.

var (
	// A section's head over what it explains has mb-1; the words, mb-3, px-3
	// (px-4 from sm), text-xs muted.
	headOverDesc = s.Margin(0, 0, 4, 0)
	sectionDesc  = s.Of(s.Margin(0, 0, 12, 0), theme.TextXS, muted)
	// A row's title of elements: gap-1.5, items centered, its words cut.
	titleOf = s.Of(titleRow, titleText)
	// Words of code: font-mono.
	mono = theme.Mono
	// A badge: gap-1 between its icon and its words; under sm h-5.5,
	// text-sm.
	badgeRow    = s.Of(theme.Badge, s.Direction(s.Horizontal), s.Gap(4), s.NoWrap(true))
	badgeNarrow = s.Of(s.Height(22), s.MinWidth(22), theme.TextSM)
	// A field under sm: h-9 (its border's and h-8.5), text-base.
	fieldTall = s.Of(s.Height(36), s.FontSize(16), s.FixedLineHeight(24))
	// A destructive ghost button's words: text-destructive-foreground.
	danger = s.TextColor(theme.DestructiveForeground)
	// A note under the sections: px-3 (px-4 from sm), text-xs muted.
	pageNote = s.Of(theme.TextXS, muted)
)

// described is a section with what it explains under its title
// (SettingsSection's description): desc makes the words.
func (p *page) described(id, title string, desc, action, rows func()) {
	pad := pick(p.sm, padWide, padNarrow)
	el := ui.Column().Style(s.When(p.flashes(id), flash)).Children(func() {
		ui.Row().Style(sectionHead, headOverDesc, pad).Children(func() {
			ui.Text(title).Style(sectionTitle)
			action()
		})
		ui.RichText(desc).Style(sectionDesc, pad)
		p.group(rows)
	})
	p.rows[id] = el
}

// item is a row whose parts are elements (SettingsRow with nodes): its
// title, what it explains under it, its control and what shows under the
// row, each nil for none.
type item struct {
	id                          string
	title, desc, control, under func()
}

func (p *page) item(r item) {
	el := ui.Column().Style(rowBox, pick(p.sm, padWide, padNarrow), s.When(p.flashes(r.id), flash)).Children(func() {
		ui.Box().Style(pick(p.roomy, besideWide, stacked)).Children(func() {
			ui.Column().Style(lead).Children(func() {
				ui.Row().Style(titleOf).Children(r.title)
				if r.desc != nil {
					ui.Column().Style(descText).Children(r.desc)
				}
			})
			if r.control != nil {
				ui.Row().Style(controlBox, s.When(p.roomy, atEnd)).Children(r.control)
			}
		})
		if r.under != nil {
			r.under()
		}
	})
	p.rows[r.id] = el
}

// badge is a badge of a variant (Badge): its words, a string or a function
// giving them, and a mark before them unless nil.
func (p *page) badge(words any, variant s.Attr, mark func()) ui.Element {
	return ui.Row().Style(badgeRow, pick(p.sm, s.Of(), badgeNarrow), variant).Children(func() {
		if mark != nil {
			mark()
		}
		label(words)
	})
}

// muteIcon is a muted icon of 16 DIPs before a row's title.
func muteIcon(ic *ui.SVG) { icon.Of(ic, 16).Style(muted) }

// button is a button of a look with an icon of 14 DIPs before its words.
func button(look s.Attr, words string, ic *ui.SVG) ui.Element {
	return ui.Button("").Label(words).Style(look).Children(func() {
		icon.Of(ic, 14)
		ui.Text(words)
	})
}

// copier copies a text, then says so for a while (copied); fail tells why it
// could not.
func (p *page) copier(d time.Duration, fail func(error)) (copied func() bool, copy func(text string)) {
	on := ui.NewSignal(false)
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	return on.Get, func(text string) {
		p.c.WriteClipboardThen(text, func(err error) {
			if err != nil {
				fail(err)
				return
			}
			stop()
			on.Set(true)
			stop = p.c.After(d, func() { on.Set(false) })
		})
	}
}

// copiedTime is how long a copy button shows its check (copyJoin, the
// bind prompt's copy).
const copiedTime = 1800 * time.Millisecond

// formatClock is the time of day as the settings say, with the day before
// it when it is not today (formatClock).
func formatClock(t, now time.Time, f settings.TimeFormat) string {
	t, now = t.Local(), now.Local()
	at := t.Format("15:04")
	if f == settings.Time12h {
		half := "上午"
		if t.Hour() >= 12 {
			half = "下午"
		}
		at = half + t.Format("3:04")
	}
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return at
	}
	return fmt.Sprintf("%d月%d日 %s", t.Month(), t.Day(), at)
}

// formatBytes is a size in its largest unit, to a tenth (formatBytes).
func formatBytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, unit := float64(n), 0
	for v >= 1024 && unit < len(units)-1 {
		v /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + " " + units[unit]
}

// The dialogs the pages open, as DialogPopup draws them: the window dimmed,
// and on it a popup of at most 32rem (sm:max-w-lg), which under sm sticks
// to the bottom as a sheet of at most 86% of the window's height.
const (
	dialogWidth = 512
	sheetShare  = 0.86
)

var (
	scrim     = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	backdrop  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(scrim), s.Align(s.Center))
	padded    = s.Padding(16)
	sheetRoom = s.Padding(32, 0, 0, 0)
	// rounded-2xl border bg-popover shadow-lg/5, clipped to its corners.
	dialogBox = s.Of(s.Width(s.Fill), s.MaxWidth(dialogWidth), s.MinWidth(0), s.MinHeight(0), s.BorderColor(s.Palette.Border), s.Background(theme.Popover),
		theme.ShadowLG, s.Overflow(s.Clip))
	boxed = s.Of(s.Radius(theme.Radius2XL), s.BorderWidth(1))
	sheet = s.Of(s.Radius(theme.Radius2XL, theme.Radius2XL, 0, 0), s.BorderWidth(1, 0, 0, 0))
	grip  = s.Of(s.AlignSelf(s.Center), s.NoShrink(true), s.Margin(10, 0, 0, 0), s.Width(36), s.Height(4), s.Radius(2), s.Background(s.Palette.TextMuted.Alpha(0.3)))
	// The header: p-6 pb-3 over a panel (pe-12 pb-4 under sm), gap-2; its
	// title text-xl semibold, leading-none.
	dialogHead      = s.Of(s.Gap(8), s.NoShrink(true))
	dialogHeadWide  = s.Padding(24, 24, 12, 24)
	dialogHeadSheet = s.Padding(24, 48, 16, 24)
	dialogTitle     = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	dialogExplain   = s.Of(theme.TextSM, muted)
	// The panel, p-6 pt-1, which scrolls.
	dialogBody = s.Of(s.Padding(4, 24, 24, 24))
	// The footer: border-t bg-muted/72 py-4 px-6, its buttons at the end;
	// under sm a column from the bottom, buttons min-h-11.
	dialogFoot      = s.Of(s.Gap(8), s.NoShrink(true), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
	dialogFootWide  = s.Of(s.Direction(s.Horizontal), s.Justify(s.End))
	dialogFootSheet = s.Of(s.Direction(s.Vertical), s.Reverse(true), s.Align(s.Stretch))
	tallButton      = s.Of(s.MinHeight(44), s.FontSize(16), s.FixedLineHeight(24))
	// The close button, ghost icon size-8 (size-11 under sm), at end-2 top-2.
	shutBox   = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Width(32), s.Height(32), s.Padding(0))
	shutSheet = s.Of(s.Width(44), s.Height(44))
)

// dialog is a dialog over the settings, labeled label: content fills it
// with dialogHeader, dialogPanel and dialogFooter, told whether the window
// is as wide as sm. Escape, a press outside and its close button call
// close, unless busy holds.
func dialog(c *ui.Context, label string, close func(), busy func() bool, content func(wide func() bool)) {
	size := c.Size()
	wide := func() bool { return size.Get().Width >= sm }
	shut := func() {
		if !busy() {
			close()
		}
	}
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(backdrop, pick(wide, padded, sheetRoom)).Modal().OverlayShortcut(0, ui.KeyEscape, shut).Children(func() {
			ui.Spacer()
			ui.Column().Style(dialogBox, pick(wide, boxed, sheet), s.MaxHeight(func() s.Length {
				if wide() {
					return s.Px(size.Get().Height - 32)
				}
				return s.Px(size.Get().Height * sheetShare)
			})).Label(label).OnPressOutside(shut).Children(func() {
				ui.Box().Style(grip).Hidden(wide)
				content(wide)
				ui.Button("").Label("Close").Style(theme.Ghost, shutBox, pick(wide, s.Of(), shutSheet)).OnClick(shut).Children(func() { icon.Of(icon.X, 16) })
			})
			ui.Box().Style(s.Grow(3)).Hidden(func() bool { return !wide() })
		})
	})
}

// dialogHeader is the popup's title and what it explains, "" for nothing:
// strings, or functions giving them.
func dialogHeader(wide func() bool, title, explain any) {
	ui.Column().Style(dialogHead, pick(wide, dialogHeadWide, dialogHeadSheet)).Children(func() {
		label(title).Style(dialogTitle)
		if explain != "" {
			label(explain).Style(dialogExplain)
		}
	})
}

// dialogPanel is the popup's body, which scrolls where the popup has no
// room for it.
func dialogPanel(look s.Attr, content func()) {
	ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).Children(func() {
		ui.Column().Style(dialogBody, look).Children(content)
	})
}

// dialogFooter is the popup's buttons, which take tall under sm, where they
// stack, the first at the bottom.
func dialogFooter(wide func() bool, buttons func(tall s.Attr)) {
	ui.Row().Style(dialogFoot, pick(wide, dialogFootWide, dialogFootSheet)).Children(func() { buttons(pick(wide, s.Of(), tallButton)) })
}

// field is a field's size: the window's under sm.
func (p *page) field() s.Attr { return pick(p.sm, s.Of(), fieldTall) }

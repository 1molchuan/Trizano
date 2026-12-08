package settingsui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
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
	// A badge: gap-1 between its icon and its words; under sm h-5.5,
	// text-sm.
	badgeRow = s.Of(theme.Badge, s.Direction(s.Horizontal), s.Gap(4), s.NoWrap(true))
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

// closeUnless is close, which does nothing while busy holds.
func closeUnless(busy func() bool, close func()) func() {
	return func() {
		if !busy() {
			close()
		}
	}
}

// field is a field's size: the window's under sm.
func (p *page) field() s.Attr { return pick(p.sm, s.Of(), fieldTall) }

// Package settingsui is the settings, the web client's
// web/src/components/settings: a dialog over the page the route shows,
// while the route names a section (SettingsModal), with the pages and
// their search on its left (SettingsNav) and the page of the section on
// its right, whose rows bind the device settings (package settings) and the
// theme. The route's Row brings a row of the page into view and flashes it.
//
// The pages are those of pages; the others show that they are still to
// come. Where a page reaches into parts of the client that are not here
// yet, it asks through Hooks, which the window fills.
package settingsui

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/hubupdate"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/settingsui/sections"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// Hooks are what the settings ask of the parts of the client still to
// come.
type Hooks struct {
	// Pickers makes the controls choosing what a new session on the node
	// starts with, as the composer's ModelPicker, ModeMenu and PlanToggle:
	// value is the choice now, which it follows, and choose changes it.
	Pickers func(node *state.Node, value func() *settings.NewSessionPrefs, choose func(*settings.NewSessionPrefs))
	// OpenSettingsJSON opens the IDE's settings.json in the IDE
	// (useOpenSettingsJson).
	OpenSettingsJSON func()
	// OpenUserSnippets opens the user's code snippets in the IDE.
	OpenUserSnippets func()
	// Beep plays the sound of a finished session, and Notify shows a system
	// notification, whose failure goes to fail: the test of the session
	// notifications.
	Beep   func()
	Notify func(title, body string, fail func(error))
	// DesktopVersion is the desktop app's release and how it reaches its
	// hub, for the about page to tell a hub older than it (the web's
	// desktopVersion and desktopState.mode). Nil in a browser.
	DesktopVersion func() (version string, mode hubupdate.Mode)
}

// pages make the pages of the settings, by their sections' ids. A page is
// added here alone.
var pages = map[string]func(*page){
	"general": general, "appearance": appearance, "chat": chat, "terminal": terminal, "diffs": diffs,
	"keybindings": keybindings, "ide": ide, "editor": editor,
	"machines": machines, "workspaces": workspaces, "archived": archived,
	"devices": devicesPage, "notify": notifyPage, "about": aboutPage,
}

// Tailwind's breakpoints, which the web measures on the window: sm, from
// which the dialog floats and the controls take their desktop sizes; md,
// from which the navigation shows; lg, from which the dialog's margin
// grows.
const sm, md, lg = 640, 768, 1024

// The dialog's room: inset-6 from sm and inset-10 from lg, at most 80rem by
// 60rem; the navigation's w-64; the page's max-w-4xl, padded px-5 (px-6
// from sm).
const (
	insetSM, insetLG       = 24, 40
	dialogMaxW, dialogMaxH = 1280, 960
	navWidth               = 256
	pageMax                = 896
	padNarrowX, padWideX   = 20, 24
)

// flashTime is how long a row the route names stays lit, the web's 1200 ms.
const flashTime = 1200 * time.Millisecond

// ideExtraKey is where the web keeps the keys of the IDE's settings.json it
// does not know (lib/ideSettings.ts), which restoring the defaults removes.
const ideExtraKey = "trizano:ide-settings-extra:v1"

var (
	// The dialog: bg-background, its parts side by side, clipped; floating,
	// rounded-2xl with a border and shadow-2xl/40, growing from 98.5% in 150
	// ms over its scrim fading in (theme.DialogMotion), and gone at once as
	// the scrim fades out.
	box    = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Background(s.Palette.Background), s.Overflow(s.Clip), s.Padding(0))
	framed = s.Of(s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.Shadow2XL)
	full   = s.Of(s.Radius(0), s.BorderWidth(0))
	motion = s.Of(s.Enter(s.Scale(0.985)), ui.Animate(&ui.Transition{Pose: true, Animation: dialogTime}))
	// dialogTime is how long the dialog takes to come and go.
	dialogTime = ui.Animation{Duration: 150 * time.Millisecond}
	main       = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	// The header: h-12, a line below, ps-5 pe-2, gap-2; the place
	// "设置 / page", gap-2 text-sm.
	head       = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(48), s.NoShrink(true), s.Gap(8), s.Padding(0, 8, 0, 20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	crumbs     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), theme.TextSM)
	crumbSlash = s.TextColor(s.Palette.TextMuted.Alpha(0.6))
	pushEnd    = s.Margin(0, 0, 0, s.AutoMargin)
	scroll     = s.Of(s.Grow(1), s.MinHeight(0))
	// The page: as wide as max-w-4xl, centered, gap-8, pt-6 pb-12.
	content = s.Of(s.Width(s.Fill), s.MaxWidth(pageMax), s.AlignSelf(s.Center), s.Gap(32))
)

// shell is the settings dialog while it shows.
type shell struct {
	m     *state.App
	act   state.Actions
	hooks Hooks
	c     *ui.Context
	n     *nav.Nav
	set   *settings.Settings
	st    *store.Store
	// sm, md and lg follow the window's breakpoints; roomy whether a row is
	// 32rem wide.
	sm, md, lg func() bool
	roomy      func() bool
	section    *ui.Memo[sections.Section]
	close      func()
	panel      ui.Element
	search     ui.Element
}

// page is a page being made: the rows the route may name, and the row lit.
type page struct {
	*shell
	// id is the page's section.
	id    string
	scope state.Scope
	rows  map[string]ui.Element
	// cards open the cards of a page that folds its rows in them, by key; a
	// page of cards says in reveal which card a row is in, opening it, and
	// what row it comes to (the index names some rows for any machine).
	cards  map[string]func(open bool)
	reveal func(row string) string
	// folds are the rows of each foldSection of a page that has them.
	folds   map[string][]string
	flashes func(id string) func() bool
}

// View mounts the settings, which show over the page while the route names
// a section, and the shortcuts that open them. Call it once in the
// window's view.
func View(m *state.App, act state.Actions, hooks Hooks) {
	c := ui.Current()
	n := nav.Use()
	shown := func() bool { return n.Current().Settings != "" }
	// Settings take one entry of the history (navigation.ts): opened over
	// the page in an entry of their own, as all the client's ways to them
	// open them, closing goes back over it, so that Back from any section
	// closes them and leaves no second copy of the page; opened from a link,
	// closing replaces their entry. over is the page under the settings
	// shown in an entry of their own, nil for none.
	var over *nav.Route
	started := false
	ui.Watch(n.Current, func(r, prev nav.Route) {
		under := r
		under.Settings, under.Row = "", ""
		if started && r.Settings != "" && prev.Settings == "" {
			over = nil
			if prev == under {
				over = &prev
			}
		}
		started = true
	})
	closeSettings := func() {
		r := n.Current()
		r.Settings, r.Row = "", ""
		if over != nil && *over == r {
			n.Back()
			return
		}
		n.Replace(r)
	}
	open := ui.NewSignal(false)
	ui.Watch(shown, func(v, _ bool) { open.Set(v) })
	// Escape and a press on the backdrop close the dialog: the route follows.
	ui.Watch(open.Get, func(o, _ bool) {
		if !o && shown() {
			closeSettings()
		}
	})
	keys.Handle(keys.SettingsOpen, func() { sections.Open(n, "general", "") })
	keys.Handle(keys.ShortcutsShow, func() { sections.Open(n, "keybindings", "") })
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		set := settings.Use()
		size := c.Size()
		from := func(w float32) func() bool { return func() bool { return size.Get().Width >= w } }
		sh := &shell{m: m, act: act, hooks: hooks, c: c, n: n, set: set, st: store.Use(),
			sm: from(sm), md: from(md), lg: from(lg), panel: panel, close: closeSettings}
		sh.section = ui.NewMemo(func() sections.Section {
			if sec, ok := sections.Of(n.Current().Settings); ok {
				return sec
			}
			// An unknown section shows the first page.
			return sections.All[0]
		})
		sh.roomy = ui.NewMemo(sh.roomyRow).Get
		sh.view(backdrop)
	})
}

// inset is the dialog's margin from the window's edges, from sm.
func (sh *shell) inset() float32 {
	if sh.lg() {
		return insetLG
	}
	return insetSM
}

// roomyRow reports whether a row of the page is 32rem wide, the web's
// container query, from the window's width: the dialog's, but its border
// and the navigation, as wide as the page's column, but its padding and the
// group's border.
func (sh *shell) roomyRow() bool {
	w := sh.c.Size().Get().Width
	if w < sm {
		return w-2*padNarrowX-2 >= roomyRow
	}
	room := min(w-2*sh.inset(), dialogMaxW) - 2
	if w >= md {
		room -= navWidth
	}
	return min(room, pageMax)-2*padWideX-2 >= roomyRow
}

func (sh *shell) view(backdrop ui.Element) {
	overlay.Cover()
	size, safe := sh.c.Size(), sh.c.SafeArea()
	// Under sm the dialog is the whole window, inside its safe area.
	backdrop.Style(theme.ScrimMotion(theme.Scrim, dialogTime), s.Justify(s.Start), s.Dynamic(func() s.Attr {
		if !sh.sm() {
			return s.Padding(0)
		}
		return s.Padding(sh.inset(), 0, 0, 0)
	}))
	sh.panel.Label("设置").TabStop(false).FocusRing(false).AutoFocus().Style(box, motion, s.Dynamic(func() s.Attr {
		w := size.Get()
		if !sh.sm() {
			a := safe.Get()
			return s.Of(full, s.Width(w.Width), s.Height(w.Height), s.PaddingTop(a.Top), s.PaddingBottom(a.Bottom))
		}
		i := sh.inset()
		return s.Of(framed, s.Width(min(w.Width-2*i, dialogMaxW)), s.Height(min(w.Height-2*i, dialogMaxH)))
	})).OnKey(sh.slash)
	sh.nav()
	ui.Column().Style(main).Children(func() {
		sh.header()
		ui.ScrollView().Style(scroll).Children(func() {
			ui.Column().Style(content, s.Dynamic(func() s.Attr {
				x := float32(padNarrowX)
				if sh.sm() {
					x = padWideX
				}
				return s.Padding(24, x, 48, x)
			})).Children(func() {
				ui.DynamicOn(func() string { return sh.section.Get().ID }, sh.page)
			})
		})
	})
}

// header has where the settings are (a select of the pages while the
// navigation hides), restoring the defaults and closing.
func (sh *shell) header() {
	ui.Row().Style(head).Children(func() {
		ui.Row().Style(crumbs).Label("位置").Hidden(func() bool { return !sh.md() }).Children(func() {
			ui.Text("设置").Style(muted)
			ui.Text("/").Style(crumbSlash)
			ui.Text(func() string { return sh.section.Get().Title }).Style(s.FontWeight(s.Medium))
		})
		ui.Box().Hidden(sh.md).Children(func() {
			var all []choice[string]
			for _, sec := range sections.All {
				all = append(all, choice[string]{value: sec.ID, label: sec.Title})
			}
			at := bridge(func() string { return sh.section.Get().ID }, func(id string) { sections.Open(sh.n, id, "") })
			selectOf(sh, at, all, "设置页面")
		})
		ui.Button("").Label("恢复设备默认设置").Style(theme.Ghost, sh.xs(), pushEnd).Disabled(sh.pristine).OnClick(sh.restore).Children(func() {
			icon.Of(icon.RotateCcw, 14)
			ui.Text("恢复设备默认设置")
		})
		ui.Button("").Label("关闭设置").Style(theme.Ghost, pick(sh.sm, theme.ButtonIconSM, iconSMNarrow)).OnClick(sh.close).Children(func() { icon.Of(icon.X, 16) })
	})
}

// pristine reports whether this device's settings and theme are their
// defaults, following them.
func (sh *shell) pristine() bool {
	a := theme.Current()
	return sh.set.Pristine() && a.Mode.Get() == theme.System && a.Variant.Get() == theme.Codex && a.Custom.Get() == (theme.Custom{})
}

// restore puts this device back to its defaults, once confirmed: its
// settings, the IDE's settings.json keys it keeps and its theme, not the
// machines' settings or new-session choices.
func (sh *shell) restore() {
	toast.Confirm(sh.c, toast.Request{
		Title:       "恢复设备默认设置？",
		Description: "这台设备上的全部设置和主题都会回到默认值，且无法撤销。机器上的设置和新会话的选择不受影响。",
		Action:      "恢复默认", Destructive: true,
	}, func(yes bool) {
		if !yes {
			return
		}
		sh.set.Reset()
		sh.st.Local.Remove(ideExtraKey)
		a := theme.Current()
		a.Custom.Set(theme.Custom{})
		a.Variant.Set(theme.Codex)
		a.Mode.Set(theme.System)
	})
}

// slash takes "/" to the search, outside a field, without modifiers, while
// the navigation shows.
func (sh *shell) slash(k ui.KeyEvent) bool {
	if k.Key != ui.KeySlash || k.Mods != 0 || sh.c.FocusTakesText() || !sh.md() {
		return false
	}
	sh.search.Focus()
	return true
}

// page makes the page of a section, and brings the row the route names
// into view.
func (sh *shell) page(id string) {
	lit := ui.NewSignal("")
	is := ui.NewSelector(lit)
	p := &page{shell: sh, id: id, scope: sh.act.Scope(), rows: map[string]ui.Element{}, cards: map[string]func(bool){}, flashes: func(id string) func() bool {
		return func() bool { return id != "" && is.Is(id) }
	}}
	pages[id](p)
	p.focusRow(lit)
}

// focusRow brings the row the route names into view and lights it for a
// while (RowFocus): centered, or at the top when taller than half the
// window, as a page's own anchor is.
func (p *page) focusRow(lit *ui.Signal[string]) {
	show := func(id string) {
		el, ok := p.rows[id]
		if !ok {
			return
		}
		// A row of a page made anew is laid out once brought into view: a
		// row out of the scrolled view has no box until then, nor a size.
		el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
		lit.Set(id)
		ui.OnCleanup(p.c.After(flashTime, func() { lit.Set("") }))
		placed, size := false, el.Size()
		ui.Watch(func() float32 { return size.Get().Height }, func(h, _ float32) {
			if !placed && h > 0 {
				placed = true
				if h > p.c.Size().Peek().Height/2 {
					el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start})
				}
			}
		})
	}
	// later is a row to show once the frame made what the link opened; each
	// link counts, so that a row of the same name is shown again.
	type pending struct {
		id string
		n  int
	}
	later := ui.NewSignal(pending{})
	ui.Watch(later.Get, func(l, _ pending) {
		if l.id != "" {
			show(l.id)
		}
	})
	ui.Watch(func() string { return p.n.Current().Row }, func(id, _ string) {
		lit.Set("")
		if p.reveal != nil && id != "" {
			id = p.reveal(id)
		}
		if _, ok := p.rows[id]; ok {
			show(id)
			return
		}
		// A card or section the link opened makes its rows as the frame ends,
		// when the page was made by this very link.
		gone := false
		ui.OnCleanup(func() { gone = true })
		p.c.Post(func() {
			if !gone {
				later.Set(pending{id, later.Peek().n + 1})
			}
		})
	})
}

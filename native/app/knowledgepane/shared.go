package knowledgepane

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// The pieces the views share (shared.tsx): the search's marks, the bar
// adding an item, the banner of a file changed on disk, the dock undoing
// deletes, badges, buttons and menus with the web's look.

const (
	// copiedFor is how long the toast of a copy shows, as copyText's 2500.
	copiedFor = 2500 * time.Millisecond
	// sm is Tailwind's breakpoint, under which badges and menu items grow.
	sm = 640
	// tickEvery is how often the undo dock's bars shrink, as its 100 ms.
	tickEvery = 100 * time.Millisecond
)

var (
	muted   = s.TextColor(s.Palette.TextMuted)
	grow    = s.Of(s.Grow(1), s.MinWidth(0))
	one     = s.SingleLine(true)
	tabular = s.FontFeatures("tnum")
	// mark is a search's hit: rounded bg-warning-surface px-0.5.
	mark = s.Of(s.Background(theme.WarningSurface), s.Radius(theme.RadiusSM), s.Padding(0, 2), s.TextColor(s.Palette.Text))
	// The bar adding an item: rounded-[10px] border-input bg-card ps-2.5 pe-1
	// py-1, its border the ring's while typed in; its field text-[12.5px].
	adder      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 10, 0), s.Padding(4, 4, 4, 10), s.Radius(10), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(theme.Card), s.FocusWithin(s.BorderColor(s.Palette.Focus)))
	bare       = s.Of(s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.Shadow([]s.BoxShadow{}), s.PlaceholderColor(s.Palette.TextMuted), s.Hover(), s.Focused(s.BorderWidth(0), s.Shadow([]s.BoxShadow{})))
	adderField = s.Of(bare, grow, s.MinHeight(26), s.FontSize(12.5), s.TextColor(s.Palette.Text))
	adderArea  = s.Of(adderField, s.Padding(4, 0), s.MaxHeight(112), s.LineHeight(1.375))
	// The banner of a file changed on disk: mx-3 mt-2.5, rounded-[10px]
	// border bg-warning-surface px-3 py-2, text-[11.5px] warning.
	conflictBox  = s.Of(s.Margin(10, 12, 0, 12), s.Gap(8), s.Padding(8, 12), s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.WarningSurface), s.FontSize(11.5), s.TextColor(theme.WarningForeground))
	conflictHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.FontWeight(s.Medium))
	conflictText = s.Of(s.TextColor(theme.WarningForeground.Alpha(0.9)), s.LineHeight(1.625))
	// The dock of the deletes waiting: inset-x-3 bottom-3, each a popover
	// rounded-xl px-3 py-2 with a bar of h-0.5 under its words.
	dock     = s.Of(s.Position(s.Absolute), s.Left(12), s.Right(12), s.Bottom(12), s.ZIndex(20), s.Gap(6))
	dockCard = s.Of(s.Padding(8, 12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong), s.Background(theme.Popover), theme.ShadowPanel)
	dockBar  = s.Of(s.Margin(6, 0, 0, 0), s.Height(2), s.Radius(1), s.Overflow(s.Clip), s.Background(s.Palette.SurfaceHover), s.Direction(s.Horizontal))
	// Badge's outline at sm: h-4 rounded-[.25rem] px-[3px] text-[10px]
	// medium, bordered with --input on the background (input/32 dark); h-5
	// and text-xs under sm. Its warning is bg-warning/8 in warning's words.
	badgeBox     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Radius(4), s.BorderWidth(1), s.FontWeight(s.Medium))
	badgeOutline = s.Of(s.BorderColor(theme.Input), s.Background(theme.FieldFace), s.TextColor(s.Palette.Text))
	badgeWarning = s.Of(s.BorderColor(s.Transparent), s.Background(theme.WarningBadge), s.TextColor(theme.WarningForeground))
	badgeWide    = s.Of(s.Height(16), s.MinWidth(16), s.Padding(0, 3), s.FontSize(10), s.FixedLineHeight(14))
	badgeNarrow  = s.Of(s.Height(20), s.MinWidth(20), s.Padding(0, 3), theme.TextXS)
	// A small square button of the rows (size-5 or size-6, rounded-md).
	iconButton = s.Of(s.Padding(0), s.BorderWidth(0), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(s.Transparent),
		s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer))
	// The centered words of an empty list: py-8 text-center text-xs muted.
	emptyText = s.Of(s.Padding(32, 0), s.TextAlign(s.Center), theme.TextXS, muted)
	// A detail's placeholder beside the list: centered text-xs muted.
	placeholder = s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Center), theme.TextXS, muted)
	// The list beside a detail: w-[360px] border-r, px-3 pt-2.5 pb-4.
	listPad  = s.Padding(10, 12, 16, 12)
	listSide = s.Of(s.Width(360), s.NoShrink(true), s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.Divider))
	// A detail's bar: border-b px-3 py-2 gap-1.5.
	detailBar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true), s.Padding(8, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	// An editor of Markdown: the code font, text-[12.5px] leading-relaxed,
	// px-4 py-3, with no frame.
	editor = s.Of(bare, s.Grow(1), s.MinHeight(0), s.Padding(12, 16), theme.Mono, s.FontSize(12.5), s.LineHeight(1.625), s.TextColor(s.Palette.Text), s.Radius(0))
	center = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	// A failure in a detail: centered gap-2 p-4 text-xs.
	failed     = s.Of(center, s.Gap(8), s.Padding(16), theme.TextXS)
	failedText = s.Of(s.TextAlign(s.Center), s.TextColor(theme.DestructiveForeground))
	// A plan's progress pill: rounded-full px-1.5 py-px mono text-[11px];
	// green once every step is done.
	pill     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true), s.Radius(999), s.Padding(1, 6), theme.Mono, s.FontSize(11), s.FixedLineHeight(16), tabular)
	pillOpen = s.Of(s.Background(s.Palette.SurfaceHover), muted)
	pillDone = s.Of(s.Background(theme.SuccessSurface), s.TextColor(theme.SuccessForeground))
)

// narrow returns whether the window is under sm, read in a binding.
func narrow(c *ui.Context) func() bool { return func() bool { return c.Size().Get().Width < sm } }

// badge is a small outlined word (Badge variant outline size sm), or a
// warning's.
func badge(c *ui.Context, text string, warning bool) ui.Element {
	tone := badgeOutline
	if warning {
		tone = badgeWarning
	}
	small := narrow(c)
	return ui.Row().Style(badgeBox, tone, s.Dynamic(func() s.Attr {
		if small() {
			return badgeNarrow
		}
		return badgeWide
	})).Children(func() { ui.Text(text) })
}

// highlight is text with each case-insensitive match of query marked.
func highlight(text func() string, query func() string) ui.Element {
	return ui.Spans(func() []ui.Span {
		t, q := text(), strings.TrimSpace(query())
		if q == "" {
			return []ui.Span{{Text: t}}
		}
		var out []ui.Span
		lower, needle := strings.ToLower(t), strings.ToLower(q)
		for {
			i := strings.Index(lower, needle)
			if i < 0 {
				break
			}
			out = append(out, ui.Span{Text: t[:i]}, ui.Span{Text: t[i : i+len(needle)], Style: mark})
			t, lower = t[i+len(needle):], lower[i+len(needle):]
		}
		return append(out, ui.Span{Text: t})
	})
}

// progress is a plan's pill, its steps done of all.
func progress(p func() (done, total int32, ok bool)) {
	ui.Row().Style(s.Dynamic(func() s.Attr {
		if d, t, _ := p(); t > 0 && d == t {
			return s.Of(pill, pillDone)
		}
		return s.Of(pill, pillOpen)
	})).Hidden(func() bool { _, _, ok := p(); return !ok }).Children(func() {
		icon.Of(icon.Check, 10).Hidden(func() bool { d, t, _ := p(); return t == 0 || d != t })
		ui.Text(func() string { d, t, _ := p(); return fmt.Sprintf("%d/%d", d, t) })
	})
}

// unsent is what was typed while text was sent, as unsentText.
func unsent(now, sent string) string {
	if now == sent {
		return ""
	}
	if rest, ok := strings.CutPrefix(now, sent); ok {
		return strings.TrimLeft(rest, " \t\r\n")
	}
	return now
}

// adderBar is the bar adding a note, a todo or a plan (KnowledgeComposer):
// what it holds is a draft of scope, kept as the composer's are, and it
// stays editable while a save is under way. submit is given the trimmed
// text and says whether it was taken.
func adderBar(scope, placeholder string, multiline bool, readOnly func() bool, submit func(text string, done func(ok bool))) ui.Element {
	drafts := composer.UseDrafts()
	text := ui.NewSignal(drafts.Of(scope).Text)
	ui.Watch(func() string { return drafts.Signal(scope).Get().Text }, func(t, _ string) { text.Set(t) })
	ui.Watch(text.Get, func(t, _ string) {
		if drafts.Of(scope).Text != t {
			drafts.Update(scope, func(d composer.Draft) composer.Draft { d.Text = t; return d })
		}
	})
	saving := ui.NewSignal(false)
	send := func() {
		trimmed := strings.TrimSpace(text.Peek())
		if trimmed == "" || saving.Peek() || readOnly() {
			return
		}
		sent := text.Peek()
		saving.Set(true)
		submit(trimmed, func(ok bool) {
			saving.Set(false)
			if ok {
				text.Set(unsent(text.Peek(), sent))
			}
		})
	}
	return ui.Row().Style(adder).Children(func() {
		if multiline {
			ui.TextArea(text).Placeholder(placeholder).Lines(1, 6).ReadOnly(readOnly).OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods&ui.Shift == 0 {
					send()
					return true
				}
				return false
			}).Label(placeholder).Style(adderArea)
		} else {
			ui.TextInput(text).Placeholder(placeholder).ReadOnly(readOnly).OnSubmit(send).Label(placeholder).Style(adderField, s.Height(26))
		}
		ui.Button(func() string {
			if saving.Get() {
				return "保存中…"
			}
			return "添加"
		}).Style(theme.Primary, theme.ButtonXS, s.NoShrink(true)).
			Disabled(func() bool { return readOnly() || strings.TrimSpace(text.Get()) == "" || saving.Get() }).OnClick(send)
	})
}

// conflictBanner says a file changed on disk since it was read, offering to
// read it again or to write over it.
func conflictBanner(busy func() bool, reload, overwrite func()) {
	ui.Column().Style(conflictBox).Role(ui.RoleAlert).Children(func() {
		ui.Row().Style(conflictHead).Children(func() {
			icon.Of(icon.TriangleAlert, 14)
			ui.Text("磁盘上的文件已被别处修改")
		})
		ui.Text("当前编辑区内容尚未落盘。请选择拉取最新磁盘版本，或用你的修改覆盖。").Style(conflictText)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("重新载入").Style(theme.Outline, theme.ButtonXS).Disabled(busy).OnClick(reload)
			ui.Button("仍然覆盖").Style(theme.Destructive, theme.ButtonXS).Disabled(busy).OnClick(overwrite)
		})
	})
}

// undoDock shows the deletes of key waiting, each with what is left of its
// window and a way to undo it.
func undoDock(c *ui.Context, k *knowledge.Knowledge, key string) {
	items := func() []*knowledge.PendingDelete {
		var out []*knowledge.PendingDelete
		for _, d := range k.Pending.Get() {
			if d.Key == key {
				out = append(out, d)
			}
		}
		return out
	}
	ui.Show(func() bool { return len(items()) > 0 }, func() {
		now := ui.NewSignal(c.Now())
		var tick func()
		stop := func() {}
		tick = func() { stop = c.After(tickEvery, func() { now.Set(c.Now()); tick() }) }
		tick()
		ui.OnCleanup(func() { stop() })
		ui.Column().Style(dock).PassThrough(true).Children(func() {
			ui.For(items, func(d *knowledge.PendingDelete) int { return d.ID }, func(d *knowledge.PendingDelete) {
				ui.Column().Style(dockCard).Role(ui.RoleStatus).Children(func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Text("已删除「"+d.Label+"」").Style(grow, one, theme.TextXS)
						ui.Button("撤销").Style(theme.Primary, theme.ButtonXS).OnClick(func() { k.Undo(d.ID) })
					})
					ui.Row().Style(dockBar).Children(func() {
						ui.Box().Style(s.Background(theme.Clay), s.Height(2), s.Width(func() s.Length {
							left := float32(d.Expires.Sub(now.Get())) / float32(knowledge.UndoDelete)
							return s.Percent(100 * min(1, max(0, left)))
						}))
					})
				})
			})
		})
	})
}

// attempt runs call in scope, and says what failed under title, as the
// web's attempt; then runs with whether it succeeded.
func attempt(c *ui.Context, scope state.Scope, title string, call func(ctx context.Context) error, then func(ok bool)) {
	scope.Do(call, func(err error) {
		if err != nil {
			toast.Show(c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
		}
		if then != nil {
			then(err == nil)
		}
	})
}

// copyText copies text and says so with done, as the web's copyText.
func copyText(c *ui.Context, text, done string) {
	c.WriteClipboardThen(text, func(err error) {
		if err != nil {
			toast.Show(c, toast.Toast{Title: "无法复制", Description: err.Error(), Tone: toast.Error})
			return
		}
		toast.Show(c, toast.Toast{Title: done, Description: text, Tone: toast.Success, Duration: copiedFor})
	})
}

// The menus have the look of web/src/components/ui/menu.tsx, on MyGo's
// menus without a look, as the sidebar's.
var (
	menuPanel  = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.MinWidth(128))
	menuRow    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(28), s.Gap(8), s.Padding(4, 8), s.Radius(theme.RadiusSM), theme.TextSM, s.TextColor(s.Palette.Text), s.Focused(s.Background(s.Palette.SurfaceHover)))
	menuPhone  = s.Of(s.MinHeight(32), s.FontSize(16), s.FixedLineHeight(24))
	menuMarked = s.Padding(4, 16, 4, 8)
	menuMark   = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	menuDanger = s.TextColor(theme.DestructiveForeground)
	menuGlyph  = s.Of(s.Opacity(0.8), s.Margin(0, -2))
	menuArrow  = s.Of(s.Opacity(0.8), s.Margin(0, -2, 0, s.AutoMargin))
	menuSep    = s.Of(s.Height(1), s.NoShrink(true), s.Margin(4, 8), s.Background(s.Palette.Border))
)

// menu are the parts of a menu being made, and whether the window is a
// phone's.
type menu struct {
	*ui.MenuParts
	small func() bool
}

func (m menu) rowSize() s.Attr {
	return s.Dynamic(func() s.Attr {
		if m.small() {
			return menuPhone
		}
		return s.Of()
	})
}

// panel styles a menu's panel, w wide, which covers the page while it shows.
func panel(p ui.Element, w float32) {
	p.Style(menuPanel, s.Width(w))
	overlay.Cover()
}

// popup gives a menu its panel, w wide, at the trigger's end.
func popupMenu(parts *ui.MenuParts, c *ui.Context, w float32, fn func(m menu)) {
	parts.Popup(func(p ui.Element) {
		panel(p, w)
		build(fn, menu{parts, narrow(c)})
	}, ui.Placement{Align: s.End})
}

// contextMenu gives target a menu of the items fn makes, opening where it is
// clicked with the secondary button, 5 above the pointer.
func contextMenu(c *ui.Context, target ui.Element, w float32, fn func(m menu)) {
	cm := ui.ContextMenuBase(target, ui.NewSignal(false))
	cm.Popup(func(p ui.Element) {
		panel(p, w)
		build(fn, menu{cm, narrow(c)})
	}, ui.Placement{Offset: -5})
}

// build makes a menu's items as it opens, reading the state as it is then.
func build(fn func(m menu), m menu) {
	ui.Untrack(func() struct{} {
		fn(m)
		return struct{}{}
	})
}

// item is an item with its icon and label.
func (m menu) item(ic *ui.SVG, label string, run func()) ui.Element {
	return m.Item().Style(menuRow, m.rowSize()).FocusRing(false).Label(label).OnClick(run).Children(func() {
		icon.Of(ic, 16).Style(menuGlyph)
		ui.Text(label).Style(grow)
	})
}

// danger is an item in the destructive's color.
func (m menu) danger(ic *ui.SVG, label string, run func()) ui.Element {
	return m.item(ic, label, run).Style(menuDanger)
}

// marked is a radio or a check item, its mark showing while on, which keeps
// the menu open as it is chosen.
func (m menu) marked(label string, on func() bool, run func()) ui.Element {
	return m.Item().Style(menuRow, menuMarked, m.rowSize()).FocusRing(false).Checked(on).KeepOpen().Label(label).OnClick(run).Children(func() {
		ui.Box().Style(menuMark).Children(func() {
			icon.Of(icon.Check, 16).Hidden(func() bool { return !on() })
		})
		ui.Text(label).Style(grow, one)
	})
}

// sub is an item opening a submenu w wide of the items fn makes.
func (m menu) sub(ic *ui.SVG, label string, w float32, fn func(sub menu)) {
	sub := m.Submenu()
	sub.Trigger.Style(menuRow, m.rowSize()).FocusRing(false).Label(label).Children(func() {
		icon.Of(ic, 16).Style(menuGlyph)
		ui.Text(label).Style(grow)
		icon.Of(icon.ChevronRight, 16).Style(menuArrow)
	})
	sub.Popup(func(p ui.Element) {
		panel(p, w)
		build(fn, menu{sub, m.small})
	})
}

func (m menu) separator() { m.Separator().Style(menuSep) }

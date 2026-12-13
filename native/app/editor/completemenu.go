package editor

import (
	"slices"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The list of completions, as the web's (Monaco's suggest widget): a row a
// completion, the icon of its kind in the color of its kind of token, its
// label in the code's font with the letters typed in the accent, and what it
// is, muted, at the end; the one chosen has a button that shows its
// documentation beside the list, which stays shown for the next ones.

const (
	// menuRows is how many rows the list shows before it scrolls, as
	// Monaco's 12.
	menuRows = 12
	// menuWidth and docsWidth are the list's width and its documentation's,
	// as Monaco's 430 and 330.
	menuWidth, docsWidth = 430, 330
)

var (
	menuBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Divider), s.Background(theme.Popover), theme.ShadowPanel, s.Overflow(s.Clip))
	menuRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(0, 4, 0, 6), s.Cursor(s.CursorPointer))
	menuOn   = s.Of(s.Background(s.Palette.SurfaceHover))
	menuInfo = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0), s.Grow(1), s.TextAlign(s.End))
	menuMore = s.Of(s.Width(18), s.Height(18), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(theme.Popover), s.TextColor(s.Palette.Text)))
	docsBox = s.Of(s.Width(docsWidth), s.Padding(8, 10), s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.Divider), theme.TextXS)
)

// kindIcons are the icons of the servers' kinds of completion (LSP's
// CompletionItemKind); a word of the file's, or one of no kind, is text.
var kindIcons = map[int32]*ui.SVG{
	0: icon.WholeWord, 1: icon.WholeWord, 2: icon.SquareFunction, 3: icon.SquareFunction, 4: icon.SquareFunction, 5: icon.Tag, 6: icon.Variable, 7: icon.Box,
	8: icon.Blocks, 9: icon.Package, 10: icon.Wrench, 11: icon.Hash, 12: icon.Hash, 13: icon.ListOrdered, 14: icon.KeyRound, 15: icon.Code,
	16: icon.Palette, 17: icon.File, 18: icon.Link2, 19: icon.Folder, 20: icon.ListOrdered, 21: icon.Hash, 22: icon.Box, 23: icon.Zap,
	24: icon.Code, 25: icon.Braces,
}

// menu draws the completions the editor shows (RenderCompletions).
func (c *completer) menu(panel ui.Element, m *editor.CompletionMenu) {
	ls, items := c.ls, m.Items()
	var l *shownList
	if ls != nil {
		ls.menu, l = m, ls.list
		ui.OnCleanup(func() {
			if ls.menu == m {
				ls.menu = nil
			}
		})
	}
	ct, font, height := m.Theme(), m.Font(), m.LineHeight()+6
	sel := m.Selected()
	// what each row is of the server's list, -1 for a word of the file's.
	index := make([]int, len(items))
	rows := make([]int, len(items))
	for i, it := range items {
		rows[i], index[i] = i, -1
		if l != nil {
			index[i] = slices.Index(l.items, it)
		}
	}
	// A row not of the server's list is a snippet or a word, whose
	// documentation, a snippet's text, is plain.
	docs := func(i int) (string, bool) {
		if i >= len(index) {
			return "", false
		}
		if index[i] < 0 {
			return items[i].Documentation, false
		}
		l.rev.Get()
		it := l.res.GetItems()[index[i]]
		if r, ok := l.resolved[index[i]]; ok {
			it = r.item
		}
		return it.GetDocumentation(), it.GetMarkdown()
	}
	choose := func(i int) {
		if l != nil {
			ls.accept(i, false)
			return
		}
		m.Choose(i)
	}
	panel.Style(menuBox)
	list := ui.List(rows, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		it := items[i]
		on := func() bool { return sel.Get() == i }
		kind := int32(1)
		switch {
		case index[i] >= 0:
			kind = l.res.GetItems()[index[i]].GetKind()
		case it.Kind == editor.CompletionSnippet:
			kind = 15
		}
		ui.Row().Role(ui.RoleListItem).Label(it.Label).Checked(on).Style(menuRow, s.Height(height), s.When(on, menuOn)).OnClick(func() { choose(i) }).Children(func() {
			icon.Of(kindIcons[kind], 14).Style(s.NoShrink(true), s.TextColor(ct.TokenColor(it.Kind.Token())))
			ui.Spans(matched(it.Label, m.Prefix())).Style(s.Font(font.Family), s.FontSize(font.Size), s.TextColor(ct.Text), s.SingleLine(true), s.NoShrink(true))
			ui.Text(it.Detail).Style(menuInfo)
			if index[i] >= 0 && (l.res.GetResolvable() || l.res.GetItems()[index[i]].GetDocumentation() != "") || index[i] < 0 && it.Documentation != "" {
				ui.Show(on, func() {
					// A press leaves the editor, whose list closes once it has
					// not the keyboard: it is given it back.
					ui.Box().Role(ui.RoleButton).Label("说明").Tooltip(func() string {
						words := map[bool]string{true: "收起说明", false: "展开说明"}[c.docs.Get()]
						if k := keys.KeysOf("editor.showCompletions"); k != "" {
							return words + " (" + keys.Label(k) + ")"
						}
						return words
					}).Style(menuMore).OnPointer(func(e ui.PointerEvent) {
						if e.Kind == ui.PointerPress {
							c.focus()
						}
					}).OnClick(func() { c.docs.Set(!c.docs.Peek()) }).Children(func() {
						icon.Of(icon.ChevronRight, 14).Style(s.Rotate(func() float32 {
							if c.docs.Get() {
								return 180
							}
							return 0
						}))
					})
				})
			}
		})
	}).Label("补全").EstimatedRowHeight(height).Style(s.Width(menuWidth), s.MaxHeight(height*menuRows))
	ui.Watch(sel.Get, func(i, _ int) {
		list.ScrollTo(i, 0)
		if l != nil && i < len(index) && index[i] >= 0 {
			ls.resolve(l, index[i], func(resolution) {})
		}
	})
	ui.Show(func() bool { text, _ := docs(sel.Get()); return c.docs.Get() && text != "" }, func() {
		ui.ScrollView().Style(docsBox, s.MaxHeight(height*menuRows)).Children(func() {
			ui.DynamicOn(sel.Get, func(i int) {
				text, md := docs(i)
				if i < len(index) && index[i] < 0 {
					ui.Text(text).Style(s.Font(font.Family), s.FontSize(font.Size-1), s.TextColor(ct.Text)).Selectable()
					return
				}
				if !md {
					ui.Text(text).Style(s.TextColor(s.Palette.TextMuted)).Selectable()
					return
				}
				markdown.View(text, &markdown.Options{Size: 12, LineHeight: 18, App: ls.v.m, Act: ls.v.act}).DragAxis(s.Horizontal)
			})
		})
	})
}

// matched is a label with the letters a prefix matches in the accent, as the
// editor matches them: each of the prefix's in turn, the case aside.
func matched(label, prefix string) []ui.Span {
	var out []ui.Span
	hit := s.Of(s.TextColor(s.Palette.Accent), s.FontWeight(s.Semibold))
	rest, from, was := prefix, 0, false
	for at, r := range label {
		q, size := utf8.DecodeRuneInString(rest)
		is := size > 0 && unicode.ToLower(q) == unicode.ToLower(r)
		if is {
			rest = rest[size:]
		}
		if at > 0 && is != was {
			out = append(out, span(label[from:at], was, hit))
			from = at
		}
		was = is
	}
	return append(out, span(label[from:], was, hit))
}

func span(text string, hit bool, look s.Attr) ui.Span {
	if hit {
		return ui.Span{Text: text, Style: look}
	}
	return ui.Span{Text: text}
}

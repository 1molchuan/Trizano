package timeline

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
)

// picked is text the person selected of a reply, which the selection menu
// offers to quote: the item, the text, and where it is in the window, as
// the pointer pressed and let go of it: from the top of the higher line to
// the bottom of the lower, lineH high each, and the middle between them.
type picked struct {
	item, text          string
	top, bottom, middle float32
	coarse              bool
}

const (
	// cardGap and viewPad are the note card's room from the selection and
	// from the window's edges (CARD_GAP, VIEWPORT_PAD).
	cardGap, viewPad = 8, 12
	// lineH is the height of a line of a reply, the selection's around the
	// points the pointer pressed and let go of it.
	lineH = 22
	// barHalf is half the bar's width, with the side chat's button and
	// without, as the web keeps it inside the window.
	barHalf, barHalfAlone = 152, 76
)

var (
	// The bar (SelectionMenu): a pill of glass, p-1, its buttons h-8 px-3.
	selBar = s.Of(s.Position(s.Absolute), s.ZIndex(40), s.Gap(4), s.Padding(4), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(theme.Glass), theme.ShadowPanel, s.Align(s.Center))
	selButton = s.Of(s.Height(32), s.Gap(6), s.Padding(0, 12), s.Radius(999), theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), pointer,
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	selDivider = s.Of(s.Width(1), s.Height(16), s.Background(theme.Divider))
	// The note card: w-88 rounded-xl, p-3, on the popover.
	noteCard = s.Of(s.Position(s.Absolute), s.ZIndex(40), s.Width(352), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowPanel)
	noteQuote = s.Of(s.MaxHeight(80), theme.TextXS, s.LineHeight(1.625), s.TextColor(s.Palette.Text))
	noteClose = s.Of(s.Width(20), s.Height(20), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), muted, pointer, s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	noteInput = s.Of(s.Width(s.Fill), s.MinHeight(0), s.Padding(6, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), theme.TextXS, s.TextColor(s.Palette.Text), s.PlaceholderColor(theme.Placeholder),
		s.Focused(s.BorderColor(s.Palette.BorderStrong)))
)

// quotable shows a reply's Markdown, whose selected text the selection
// menu offers to quote: in the page's timeline alone.
func (v *view) quotable(id string, src any, streaming func() bool) ui.Element {
	if v.o.inner {
		return v.markdown(src, streaming, lookReply)
	}
	o := *v.md[lookReply]
	o.Text = func(text ui.Element) { v.follow(id, text) }
	return v.markdownWith(src, streaming, &o)
}

// follow offers what the person selects of a reply's text once the pointer
// lets go of it, and takes the offer back as the selection goes.
func (v *view) follow(id string, text ui.Element) {
	ui.WatchFunc(func() [2]any {
		// Each release of the pointer looks again, as the web's pointerup.
		v.ups.Get()
		var b strings.Builder
		for i, p := range text.SelectedTexts() {
			if i > 0 {
				b.WriteByte('\n')
			}
			r := []rune(p.Text)
			b.WriteString(string(r[p.Start:p.End]))
		}
		return [2]any{strings.TrimSpace(b.String()), text.Selecting()}
	}, func(k, _ [2]any) {
		if v.annotating.Peek() {
			return
		}
		quote, selecting := k[0].(string), k[1].(bool)
		switch cur := v.picked.Peek(); {
		case quote == "":
			if cur != nil && cur.item == id {
				v.picked.Set(nil)
			}
		case selecting:
		case utf8.RuneCountInString(quote) < 2:
			v.picked.Set(nil)
		default:
			down, up := v.lastDown, v.lastUp
			v.picked.Set(&picked{item: id, text: quote, top: min(down.Y, up.Y) - lineH/2, bottom: max(down.Y, up.Y) + lineH/2,
				middle: (down.X + up.X) / 2, coarse: v.coarse})
		}
	}, nil)
}

// selectionMenu is the bar over text selected of a reply (below it on a
// touch screen, clear of the system's menu): it quotes the text into the
// composer with a note, or asks about it in the side chat. Annotating
// turns it into a card where the note is written.
func (v *view) selectionMenu() {
	v.area.ObserveInput(func(ev ui.InputEvent) {
		b := v.area.Bounds()
		at := ui.Point{X: b.X + ev.X, Y: b.Y + ev.Y}
		switch ev.Kind {
		case ui.InputPointerDown:
			v.lastDown = at
		case ui.InputPointerUp:
			v.lastUp, v.coarse = at, ev.Pointer == ui.PointerTouch
			v.ups.Set(v.ups.Peek() + 1)
		}
	})
	note := ui.NewSignal("")
	close := func() {
		v.annotating.Set(false)
		note.Set("")
		v.picked.Set(nil)
	}
	// The bar sits where the selection was: scrolling closes it, not the
	// card.
	ui.Watch(v.scroll.Y, func(float32, float32) {
		if !v.annotating.Peek() {
			v.picked.Set(nil)
		}
	})
	side := func() bool {
		return (v.h.AskSide != nil || v.h.QuoteToMain != nil) && v.info.Get().GetAgent() != discussionAgent
	}
	size := v.c.Size()
	ui.DynamicOn(func() [2]any { return [2]any{v.picked.Get(), v.annotating.Get()} }, func(k [2]any) {
		p, annotating := k[0].(*picked), k[1].(bool)
		if p == nil {
			return
		}
		if annotating {
			overlay.Use(overlay.Bar, close, nil)
			submit := func() {
				annotations.Add(scopeOf(v.key), p.item, p.text, strings.TrimSpace(note.Peek()), nil)
				close()
			}
			ui.Overlay(func() {
				// A size is followed once taken as the view is made.
				card := ui.Column()
				cardSize := card.Size()
				card.Style(noteCard, s.MaxWidth(func() s.Length { return s.Px(size.Get().Width - 2*viewPad) }),
					s.Left(func() s.Length {
						w := cardSize.Get().Width
						return s.Px(max(viewPad, min(size.Get().Width-w-viewPad, p.middle-w/2)))
					}),
					s.Top(func() s.Length {
						h, wh := cardSize.Get().Height, size.Get().Height
						above, below := p.top-h-cardGap, p.bottom+cardGap
						top := above
						if above < viewPad && below+h <= wh-viewPad {
							top = below
						}
						return s.Px(max(viewPad, min(wh-h-viewPad, top)))
					})).Role(ui.RoleDialog).Label("批注并加入对话").Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Start), s.Gap(8), s.Margin(0, 0, 8, 0)).Children(func() {
						ui.Row().Style(s.Align(s.Start), s.Gap(6), s.MinWidth(0)).Children(func() {
							icon.Of(icon.Quote, 14).Style(s.Margin(2, 0, 0, 0), s.TextColor(theme.Clay), s.NoShrink(true))
							ui.ScrollView().Style(noteQuote).Children(func() { ui.Text(p.text) })
						})
						ui.ButtonBase().Style(noteClose).Label("取消批注").OnClick(close).Children(func() { icon.Of(icon.X, 14) })
					})
					ui.TextArea(note).Placeholder("写下批注…（"+keys.Caps("mod+enter")[0]+"+Enter 加入对话）").Lines(2, 2).OnTextKey(func(ev ui.TextKey) bool {
						switch {
						case ev.Key == ui.KeyEscape:
							close()
						case ev.Key == ui.KeyEnter && ev.Mods == ui.Cmd:
							submit()
						default:
							return false
						}
						return true
					}).AutoFocus().Label("批注").Style(noteInput)
					ui.Row().Style(s.Justify(s.End), s.Gap(6), s.Margin(8, 0, 0, 0)).Children(func() {
						ui.Button("取消").Style(theme.Ghost, theme.ButtonXS).OnClick(close)
						ui.Button("加入对话").Style(theme.Primary, theme.ButtonXS).OnClick(submit)
					})
				})
			})
			return
		}
		half := float32(barHalfAlone)
		if ui.Untrack(side) {
			half = barHalf
		}
		ui.Overlay(func() {
			bar := ui.Row()
			barSize := bar.Size()
			bar.Style(selBar, s.Left(func() s.Length {
				w := size.Get().Width
				x := min(w-half-12, max(half+12, p.middle))
				if w <= 2*half+24 {
					x = w / 2
				}
				return s.Px(x - barSize.Get().Width/2)
			}), s.Top(func() s.Length {
				if p.coarse || p.top < 72 {
					return s.Px(min(size.Get().Height-64, p.bottom+10))
				}
				return s.Px(max(12, p.top-44))
			})).Role(ui.RoleToolbar).Label("划词操作").KeepFocus().OnPressOutside(close).Children(func() {
				ui.ButtonBase().Style(selButton).OnClick(func() { v.annotating.Set(true) }).Children(func() {
					icon.Of(icon.Quote, 14).Style(s.TextColor(theme.Clay))
					ui.Text("批注并加入对话")
				})
				if ui.Untrack(side) {
					ui.Box().Style(selDivider)
					ui.ButtonBase().Style(selButton).OnClick(func() {
						if v.h.QuoteToMain != nil {
							v.h.QuoteToMain(p.item, p.text)
						} else {
							v.h.AskSide(p.item, p.text)
						}
						close()
					}).Children(func() {
						icon.Of(icon.MessageCircle, 14).Style(s.TextColor(theme.InfoForeground))
						if v.h.QuoteToMain != nil {
							ui.Text("引用到主会话")
						} else {
							ui.Text("在侧栏对话中提问")
						}
					})
				}
			})
		})
	})
}

// markdownWith is markdown in options of the caller's.
func (v *view) markdownWith(src any, streaming func() bool, o *markdown.Options) ui.Element {
	switch src := src.(type) {
	case string:
		return markdown.View(src, o)
	case func() string:
		return markdown.View(src, o)
	}
	text := src.(*ui.Signal[string])
	if streaming == nil {
		return markdown.View(text, o)
	}
	return markdown.Stream(text, func() bool { return !streaming() }, o)
}

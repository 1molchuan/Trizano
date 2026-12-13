package sidechat

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The input sits under a rule, p-2.
	foot = s.Of(s.NoShrink(true), s.Padding(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	// The box is rounded-xl border-input bg-card px-2.5 py-1.5, its top
	// square under a panel.
	box    = s.Of(s.Direction(s.Horizontal), s.Align(s.End), s.Gap(6), s.Padding(6, 10), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(theme.Card))
	joined = s.Radius(0, 0, theme.RadiusXL, theme.RadiusXL)
	// The panel is rounded-t-xl, open below, at most half the pane.
	panel    = s.Of(s.MaxHeight(260), s.Radius(theme.RadiusXL, theme.RadiusXL, 0, 0), s.BorderWidth(1, 1, 0, 1), s.BorderColor(theme.Input), s.Background(theme.Card), s.Padding(0, 0, 8, 0), theme.TextXS)
	noShadow = s.Shadow([]s.BoxShadow{})
	// The field grows with its text, one line to five, text-xs leading-relaxed.
	field = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(28), s.Padding(4, 0), s.BorderWidth(0), s.Background(s.Transparent), noShadow, theme.TextXS, s.FixedLineHeight(19.5),
		s.PlaceholderColor(theme.Placeholder), s.Hover(), s.Focused(s.BorderWidth(0), noShadow))
	// The buttons are size-6.
	send    = s.Of(theme.Primary, theme.ButtonIconXS, s.NoShrink(true), s.Disabled(s.Opacity(0.5), s.Cursor(s.CursorDefault)))
	stop    = s.Of(theme.Outline, theme.ButtonIconXS, s.NoShrink(true))
	chip    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.AlignSelf(s.Start), s.Padding(2, 2, 2, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), theme.Text2XS)
	toggle  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer))
	listed  = s.Of(s.MaxHeight(160), s.Gap(2), s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card))
	excerpt = s.Of(s.Grow(1), s.MinWidth(0), s.Padding(4, 6), s.Radius(theme.RadiusSM), theme.Text2XS, s.TextColor(s.Palette.Text.Alpha(0.9)), s.SingleLine(true), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	small = s.Of(s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	turned = s.Rotate(180)
	// A quote's note, after its words in the list.
	note = s.Of(s.MinWidth(0), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.TextMuted))
)

// pulsing is animate-pulse, which the stop button does while it stops.
func pulsing() s.Attr {
	return ui.LiveOpacity(theme.Loop(nil, 1, theme.Wave(2*time.Second, 0.5, 0)))
}

// footer is what is under the messages: the excerpts to ask about, the panel
// of what the agent asks, and the input with the button that sends or stops.
// It is made again as the side session changes, whose prompts the panel
// answers; the input takes the keyboard back if it had it.
func (k *chat) footer() {
	focus := false
	ui.DynamicOn(k.side.Get, func(se *state.Session) {
		var prompts *composer.Prompts
		if se != nil {
			prompts = composer.NewPrompts(k.p.M, k.p.Act, se, k.dscope, *k.md)
		}
		k.compose(prompts, &focus)
	})
}

// compose is the footer over the prompts of one side session, nil while there
// is none.
func (k *chat) compose(prompts *composer.Prompts, focus *bool) {
	scope := k.p.Scope
	qs := annotations.Of(k.dscope)
	pending := k.waiting.Get
	blank := func() bool { return strings.TrimSpace(k.text.Get()) == "" }
	// takes says Enter and the button answer a question of the agent's
	// instead of sending.
	takes := func() bool { return prompts != nil && prompts.TakesSubmit() }
	ui.Column().Style(foot).Children(func() {
		k.where()
		timeline.SourceHint(k.dscope, k.dir)
		ui.Show(func() bool { return len(qs.Get()) > 0 }, k.chips)
		ui.Show(pending, func() {
			ui.Box().Style(panel).Children(prompts.Panel)
		})
		ui.Row().Style(box, s.When(pending, joined)).Children(func() {
			placeholder := func() string {
				if pending() {
					if p := prompts.Placeholder(); p != "" {
						return p
					}
				}
				switch {
				case pending():
					return "回答侧栏智能体的提问…"
				case k.running.Get():
					return "侧栏智能体正在工作…"
				case len(qs.Get()) > 0:
					return "就所选片段提问…"
				case k.name.Get() != "":
					return "继续侧栏追问…"
				}
				return "输入独立问题，回车发送…"
			}
			input := ui.TextArea(k.text).Lines(1, 5).Placeholder(placeholder).OnTextKey(func(ev ui.TextKey) bool {
				if ev.Key != ui.KeyEnter || ev.Mods&ui.Shift != 0 || settings.Use().SendShortcut.Peek() != settings.SendOnEnter && ev.Mods&ui.Cmd == 0 {
					return false
				}
				if takes() {
					prompts.Submit()
				} else {
					k.send()
				}
				return true
			}).Label("侧栏输入").Style(field)
			if prompts != nil {
				prompts.Input(input)
			}
			ui.OnCleanup(func() { *focus = input.Focused() })
			if *focus {
				*focus = false
				input.Focus()
			}
			// Asked for, the pane takes the keyboard.
			ui.Watch(func() bool { return k.ps.View(scope).Asked == layout.Sidechat }, func(asked, _ bool) {
				if asked {
					input.Focus()
					k.ps.Focused(scope)
				}
			})
			ui.DynamicOn(func() int {
				switch {
				case prompts != nil && pending() && prompts.HasPrimary():
					return 2
				case k.running.Get() && k.name.Get() != "":
					return 1
				}
				return 0
			}, func(button int) {
				switch button {
				case 2:
					prompts.Primary()
				case 0:
					ui.Button("").Label("发送").Style(send).Disabled(func() bool { return blank() || k.busy.Get() }).OnClick(func() {
						if takes() {
							prompts.Submit()
						} else {
							k.send()
						}
					}).Children(func() { icon.Of(icon.ArrowUp, 14) })
				default:
					ui.DynamicOn(func() bool { return k.stops.Get() > 0 }, func(forcing bool) {
						say := func() string { return cond(forcing, "正在停止… 再按一次强制结束", "停止侧栏对话") }
						b := ui.Button("").Label(say).Tooltip(say).Style(stop).OnClick(k.stop).Children(func() { icon.Of(icon.Stop, 12) })
						if forcing {
							b.Style(pulsing())
						}
					})
				}
			})
		})
	})
}

func cond(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}

// chips folds the excerpts to ask about into one chip that opens their
// list; each leads back to where it was said in the conversation.
func (k *chat) chips() {
	scope := k.p.Scope
	qs := annotations.Of(k.dscope)
	open := ui.NewSignal(false)
	jump := func(q *annotations.Annotation) {
		// A pane over the conversation steps aside so the jump shows.
		if k.ps.View(scope).Mode != layout.ModeColumns {
			k.ps.SetAway(scope, true)
		}
		timeline.Reveal(k.p.M, k.ps, scope, k.p.WsKey(), q)
	}
	ui.Column().Style(s.Gap(4), s.Margin(0, 0, 6, 0)).Children(func() {
		ui.Show(open, func() {
			ui.ScrollView().Style(listed).Label("已选文本片段").Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.For(qs, func(q *annotations.Annotation) string { return q.ID }, func(q *annotations.Annotation) {
						label, tip := timeline.Named(q, 80), q.Quote
						if q.Note != "" {
							tip += "\n批注：" + q.Note
						}
						ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
							ui.Button("").Label(label).Tooltip(tip).Style(excerpt).OnClick(func() { jump(q) }).Children(func() {
								ui.Text(label)
								if q.Note != "" {
									ui.Text(q.Note).Style(note)
								}
							})
							ui.Button("").Label("移除片段").Style(small).OnClick(func() { annotations.Remove(k.dscope, q.ID) }).Children(func() { icon.Of(icon.X, 12) })
						})
					})
				})
			})
		})
		ui.Row().Style(chip).Children(func() {
			ui.ButtonBase().Style(toggle).Label("已选文本片段").OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
				icon.Of(icon.Quote, 12).Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return strconv.Itoa(len(qs.Get())) + " 个已选文本片段" })
				icon.Of(icon.ChevronDown, 12).Style(s.TextColor(s.Palette.TextMuted), s.When(open.Get, turned))
			})
			ui.Button("").Label("移除全部片段").Style(small).OnClick(func() { annotations.Clear(k.dscope) }).Children(func() { icon.Of(icon.X, 12) })
		})
	})
}

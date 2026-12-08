package terminal

import (
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
)

// phoneKeys are the phone bar's keys: what each shows, sends, and is named.
var phoneKeys = []struct{ label, seq, name string }{
	{"Esc", "\x1b", "Escape"},
	{"Tab", "\t", "Tab"},
	{"^C", "\x03", "Ctrl+C"},
	{"^D", "\x04", "Ctrl+D"},
	{"^L", "\x0c", "Ctrl+L"},
	{"↑", "\x1b[A", "上"},
	{"↓", "\x1b[B", "下"},
	{"←", "\x1b[D", "左"},
	{"→", "\x1b[C", "右"},
}

var (
	// MobileTerminalBar: the card's glass, a hairline over it, px-2 pt-1.5
	// pb-2, gap-1.5.
	phoneBox  = s.Of(s.NoShrink(true), s.Gap(6), s.Padding(6, 8, 8, 8), s.Background(theme.Glass), s.BorderWidth(0.5, 0, 0, 0), s.BorderColor(theme.Divider))
	phoneRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(0, 0, 2, 0), s.Overflow(s.ScrollX))
	monoXS    = s.Of(theme.TextXS, s.Font(func() string { return theme.Current().CodeFont.Get() }))
	keyButton = s.Of(s.Height(36), s.MinWidth(36), s.Padding(0, 8), s.NoShrink(true), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), s.TextColor(s.Palette.Text), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), monoXS,
		s.Pressed(s.Background(s.Palette.SurfaceHover)))
	ctrlOn    = s.Of(s.Padding(0, 10), s.BorderColor(theme.Clay), s.Background(theme.Clay.Alpha(0.15)), s.FontWeight(s.Semibold), s.TextColor(theme.ClayForeground), s.Pressed())
	ctrlOff   = s.Padding(0, 10)
	phoneSend = s.Of(s.Direction(s.Horizontal), s.Align(s.End), s.Gap(6))
	phoneText = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(40), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background),
		s.Padding(8, 12), theme.TextSM, s.Font(func() string { return theme.Current().CodeFont.Get() }), s.Focused(s.BorderColor(s.Palette.Focus)))
	squareButton = s.Of(s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(theme.RadiusLG), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
	enterOn      = s.Of(squareButton, s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.4)), s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	enterOff     = s.Of(squareButton, s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.TextColor(s.Palette.TextMuted))
	sendButton   = s.Of(squareButton, s.Background(theme.MessageAction), s.TextColor(theme.MessageActionText), s.Pressed(s.Opacity(0.9)))
)

// phoneBar types into a screen on a touch screen or in a narrow window,
// tablets included (MobileTerminalBar.tsx): keys a phone's keyboard lacks,
// a Ctrl that holds for one send, and a field whose text goes with Enter,
// a newline after it unless that is turned off. Its buttons leave the
// keyboard with the field, which raises a phone's own.
func phoneBar(sc func() *Screen) {
	c := ui.Current()
	size := c.Size()
	text, ctrl, enter := ui.NewSignal(""), ui.NewSignal(false), ui.NewSignal(true)
	// Ctrl holds for one send, whatever it is, so it cannot stay on
	// unnoticed: a single letter goes as its control character.
	payload := func(raw string, cr bool) {
		on := ctrl.Peek()
		ctrl.Set(false)
		r, _ := utf8.DecodeRuneInString(raw)
		r = unicode.ToUpper(r)
		switch {
		case on && utf8.RuneCountInString(raw) == 1 && r >= 64 && r <= 95:
			sc().Send(string(r - 64))
		case cr:
			sc().Send(raw + "\r")
		default:
			sc().Send(raw)
		}
	}
	submit := func() {
		if text.Peek() == "" && !enter.Peek() {
			return
		}
		payload(text.Peek(), enter.Peek())
		text.Set("")
	}
	hidden := func() bool {
		return sc() == nil || size.Get().Width >= panes.PhoneMax && c.Preferences().Pointer != ui.PointerCoarse
	}
	ui.Column().Style(phoneBox).Hidden(hidden).Children(func() {
		ui.Row().Style(phoneRow).KeepFocus().Children(func() {
			ui.Button("Ctrl").Style(keyButton, s.Dynamic(func() s.Attr {
				if ctrl.Get() {
					return ctrlOn
				}
				return ctrlOff
			})).Role(ui.RoleToggleButton).Checked(ctrl.Get).OnClick(func() { ctrl.Set(!ctrl.Peek()) })
			for _, k := range phoneKeys {
				ui.Button(k.label).Label(k.name).Style(keyButton).OnClick(func() {
					ctrl.Set(false)
					sc().Send(k.seq)
				})
			}
		})
		ui.Row().Style(phoneSend).Children(func() {
			ui.TextArea(text).Lines(1, 4).
				Placeholder(func() string {
					if ctrl.Get() {
						return "输入单字母发送 Ctrl+键…"
					}
					return "输入终端命令…"
				}).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Key != ui.KeyEnter || k.Mods != 0 {
						return false
					}
					submit()
					return true
				}).Label("终端命令").Style(phoneText)
			ui.Button("").Label(func() string {
				if enter.Get() {
					return "发送时自动附带回车"
				}
				return "仅发送文本（不附带回车）"
			}).Tooltip(func() string {
				if enter.Get() {
					return "发送时自动附带回车"
				}
				return "仅发送文本（不附带回车）"
			}).Role(ui.RoleToggleButton).Checked(enter.Get).KeepFocus().
				Style(s.Dynamic(func() s.Attr {
					if enter.Get() {
						return enterOn
					}
					return enterOff
				})).OnClick(func() { enter.Set(!enter.Peek()) }).Children(func() { icon.Of(icon.CornerDownLeft, 16) })
			ui.Button("").Label("发送到终端").KeepFocus().Style(sendButton).OnClick(submit).Children(func() { icon.Of(icon.SendHorizontal, 16) })
		})
	})
}

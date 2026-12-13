package settingsui

import (
	"fmt"
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

// look is what a preset's card shows of one side, light or dark: the page,
// the sidebar, a bubble and the accent, as hex colors.
type look struct{ background, sidebar, bubble, accent string }

// presets are the cards of the presets (VARIANTS): their titles and their
// light and dark looks, which are pictures of them, the web's data.
var presets = []struct {
	variant     theme.Variant
	title       string
	light, dark look
}{
	{theme.Codex, "星曜（Codex）", look{"#ffffff", "#f6f7f9", "#e9f1ff", "#2563eb"}, look{"#141518", "#0e0f12", "#22304a", "#5b8ef4"}},
	{theme.Oled, "极夜（纯黑）", look{"#ffffff", "#f5f5f7", "#eceef3", "#1d4ed8"}, look{"#000000", "#070709", "#182338", "#60a5fa"}},
	{theme.Claude, "暖纸（Claude）", look{"#faf9f5", "#f0eee6", "#e8e6dc", "#d97757"}, look{"#262624", "#1f1e1d", "#141413", "#d97757"}},
	{theme.ClaudeCode, "清灰（Code）", look{"#ffffff", "#f5f5f5", "#ececec", "#191919"}, look{"#191919", "#1f1f1f", "#2b2b2b", "#efefef"}},
	{theme.Ocean, "深海（Ocean）", look{"#f5f9ff", "#eaf2fd", "#dcebff", "#0284c7"}, look{"#0b1220", "#070d18", "#143252", "#38bdf8"}},
	{theme.Grove, "森影（Grove）", look{"#f4f9f6", "#e9f3ed", "#d9f2e4", "#059669"}, look{"#0d1612", "#08100d", "#143628", "#34d399"}},
	{theme.Iris, "鸢尾（Iris）", look{"#f7f5fc", "#efeaf9", "#e8dfff", "#7c3aed"}, look{"#13101d", "#0d0a15", "#2d214f", "#a78bfa"}},
	{theme.Ember, "余烬（Ember）", look{"#fdf7f3", "#f6ebe3", "#fde4d4", "#ea580c"}, look{"#18110e", "#110c09", "#3f2214", "#fb923c"}},
}

// swatch is a color offered to pick: its name and hex value.
type swatch struct{ label, hex string }

// The colors offered for the accent and the background (ACCENT_SWATCHES,
// BACKGROUND_SWATCHES), values the person picks.
var (
	accentSwatches = []swatch{
		{"钴蓝", "#2563eb"}, {"陶土", "#d97757"}, {"翠绿", "#10b981"}, {"紫罗兰", "#8b5cf6"},
		{"天青", "#0ea5e9"}, {"玫瑰", "#e11d48"}, {"琥珀", "#d97706"}, {"纯黑", "#18181b"},
	}
	backgroundSwatches = []swatch{
		{"纯黑 OLED", "#000000"}, {"星曜黑", "#141518"}, {"深海蓝", "#0b1220"}, {"暗森林", "#0d1612"},
		{"暗陶炭", "#1f1e1d"}, {"纯白", "#ffffff"}, {"暖纸白", "#faf9f5"}, {"冰蓝白", "#f4f8ff"},
	}
)

// hex6 is a whole #rrggbb, which a hex field takes as it is typed.
var hex6 = regexp.MustCompile(`(?i)^#?[0-9a-f]{6}$`)

var (
	// The presets: two columns (four from sm), gap-2.5, mt-3. A card:
	// rounded-xl border p-1.5 pb-2 gap-2, accent/50 hovered, ring and
	// border of --ring chosen; its picture h-12 rounded-lg
	// border-border/60, its title text-xs px-1, medium chosen.
	cards     = s.Of(s.Gap(10), s.Margin(12, 0, 0, 0))
	card      = s.Of(s.Direction(s.Vertical), s.Justify(s.Start), s.Gap(8), s.Padding(6, 6, 8, 6), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Transparent), s.Align(s.Stretch), s.Cursor(s.CursorPointer), s.MinWidth(0), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.5))))
	cardOn    = s.Of(s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Focus}))
	picture   = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Height(48), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Overflow(s.Clip))
	side      = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.Basis(0))
	pane      = s.Of(s.Width(s.Percent(100.0 / 3)))
	paneRest  = s.Of(s.Grow(1), s.Align(s.End), s.Justify(s.SpaceBetween), s.Padding(6))
	bubble    = s.Of(s.Height(8), s.Width(s.Percent(60)), s.Radius(999))
	accentDot = s.Of(s.Width(10), s.Height(10), s.Radius(999))
	cardTitle = s.Of(s.Padding(0, 4), theme.TextXS, s.SingleLine(true), s.MinWidth(0))

	// A color: mt-2.5, its parts wrapping, gap-2. A swatch size-7
	// rounded-full border-border/80, growing hovered, ringed chosen; the
	// picker's button h-8 rounded-lg border bg-card px-2.5 gap-2 text-xs; the
	// hex field h-8 w-24 rounded-lg border-input bg-card px-2 text-xs.
	colorRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(8), s.Margin(10, 0, 0, 0))
	swatchBox  = s.Of(s.Width(28), s.Height(28), s.Padding(0), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Cursor(s.CursorPointer), s.Hover(s.Scale(1.1)), ui.Animate(&ui.Transition{Pose: true}))
	swatchOn   = s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Background}, s.BoxShadow{Spread: 4, Color: s.Palette.Focus})
	pickButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(32), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.TextColor(s.Palette.Text), theme.TextXS, s.FontWeight(s.Regular), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.5))))
	// The color as a browser draws its color input at size-4: a bar inset
	// in a box of 16, with a line around it.
	pickChip   = s.Of(s.Width(14), s.Height(8), s.BorderWidth(1), s.BorderColor(s.Palette.BorderStrong))
	hexField   = s.Of(s.Height(32), s.Width(96), s.Padding(0, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(theme.Card), theme.TextXS, s.PlaceholderColor(s.Palette.TextMuted.Alpha(0.72)), s.Focused(s.BorderColor(s.Palette.Focus)))
	clearColor = s.Of(theme.Ghost, s.Gap(4), muted)
	pickerBox  = s.Of(s.Padding(8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG)
)

func appearance(p *page) {
	set, a := p.set, theme.Current()
	preset := func() (look, look) {
		for _, v := range presets {
			if v.variant == a.Variant.Get() {
				return v.light, v.dark
			}
		}
		return presets[0].light, presets[0].dark
	}
	// The preset's color of the look shown, where no custom color is set.
	fallback := func(of func(look) string) func() string {
		return func() string {
			light, dark := preset()
			if a.Dark.Get() {
				return of(dark)
			}
			return of(light)
		}
	}
	custom := ui.NewSignal(false)
	customized := func() bool { return a.Custom.Get() != (theme.Custom{}) }
	// A link to a custom color opens them.
	p.reveal = func(id string) string {
		if id == "system-accent-color" || id == "system-background-color" {
			custom.Set(true)
		}
		return id
	}
	p.section("", "外观", nil, func() {
		p.row(row{id: "color-scheme", title: "配色方案", desc: "浅色、深色，或跟随系统。", control: func() {
			segmented(a.Mode, []choice[theme.Mode]{{value: theme.Light, label: "浅色"}, {value: theme.Dark, label: "深色"}, {value: theme.System, label: "跟随系统"}}, "配色方案")
		}})
		p.row(row{id: "theme", title: "主题预设", desc: "内置星曜、纯黑极夜、Claude 暖纸、深海、森影、鸢尾等主题，切换后自动适配明暗高对比文字。", under: func() { p.presets(a) }})
		p.row(row{id: "custom-colors", title: "自定义颜色", desc: "单独指定强调色和背景底色，不用预设里的。", control: func() {
			p.badge("已自定义", theme.BadgeSecondary, nil).Hidden(func() bool { return !customized() })
			ui.Button("").Label(func() string { return pickText(custom.Get(), "收起", "展开") + "自定义颜色" }).Style(theme.Outline, p.xs()).OnClick(func() { custom.Set(!custom.Peek()) }).Children(func() {
				ui.Text(func() string { return pickText(custom.Get(), "收起", "展开") })
				icon.Of(icon.ChevronRight, 12).Style(s.Rotate(func() float32 {
					if custom.Get() {
						return 90
					}
					return 0
				}), ui.Animate(&ui.Transition{Pose: true}))
			})
		}})
		ui.Show(custom.Get, func() {
			p.row(row{id: "system-accent-color", title: "系统强调色", desc: "像 T3code 一样自由指定按钮、焦点环与消息气泡主题色，按钮文字自动保持高对比度。", under: func() {
				p.color("系统强调色", func() string { return a.Custom.Get().Accent }, fallback(func(l look) string { return l.accent }), accentSwatches, func(hex string) {
					a.Custom.Set(theme.Custom{Background: a.Custom.Peek().Background, Accent: hex})
				})
			}})
			p.row(row{id: "system-background-color", title: "背景底色", desc: func() string {
				if a.Dark.Get() {
					return "当前为深色底色：所有正文、卡片与侧栏文字自动切换为纯白高对比显示。"
				}
				return "当前为浅色底色：所有正文与卡片文字自动切换为深墨色显示；选纯黑或深色将自动翻白。"
			}, under: func() {
				p.color("背景底色", func() string { return a.Custom.Get().Background }, fallback(func(l look) string { return l.background }), backgroundSwatches, func(hex string) {
					a.Custom.Set(theme.Custom{Background: hex, Accent: a.Custom.Peek().Accent})
				})
			}})
		})
		selectRow(p, "chat-width", "对话宽度", "时间线和输入框的最大宽度。", set.ChatWidth, "舒适", "宽", "全宽")
		p.numberRow("ui-font-size", "界面字号", "整个界面等比缩放。", set.UIFontSize)
		p.numberRow("code-font-size", "代码字号", "代码块、文件预览和差异。", set.CodeFontSize)
		p.inputRow("code-font-family", "代码字体", "这台设备上装了的等宽字体名，留空用默认。", set.CodeFontFamily, "默认（Maple Mono）")
		p.switchRow("code-wrap", "代码自动换行", "代码块、文件预览和差异里的长行折到下一行，而不是横向滚动。", set.CodeWrap)
	})
}

// presets are the cards choosing a preset, which drops the custom colors.
func (p *page) presets(a *theme.Appearance) {
	ui.Box().Label("主题预设").Style(cards, pick(p.sm, s.Columns(s.Repeat(4, s.Fr(1))), s.Columns(s.Repeat(2, s.Fr(1))))).Children(func() {
		for _, v := range presets {
			chosen := func() bool { return a.Variant.Get() == v.variant }
			ui.Button("").Label(v.title).Checked(chosen).Style(card, s.When(chosen, cardOn)).OnClick(func() {
				a.Variant.Set(v.variant)
				a.Custom.Set(theme.Custom{})
			}).Children(func() {
				ui.Row().Style(picture).Children(func() {
					paint(v.light)
					paint(v.dark)
				})
				ui.Text(v.title).Style(cardTitle, s.When(chosen, s.FontWeight(s.Medium)))
			})
		}
	})
}

// paint is a picture of one side of a preset (Swatch).
func paint(l look) {
	ui.Row().Style(side, s.Background(s.Hex(l.background))).Children(func() {
		ui.Box().Style(pane, s.Background(s.Hex(l.sidebar)))
		ui.Column().Style(paneRest).Children(func() {
			ui.Box().Style(bubble, s.Background(s.Hex(l.bubble)))
			ui.Box().Style(accentDot, s.Background(s.Hex(l.accent)))
		})
	})
}

// color picks a custom color (ColorControl): a swatch, any color in a
// picker, or one typed in hex, which applies as soon as it is a whole
// #rrggbb, and as #rgb too once typing ends; and back to the preset's,
// fallback.
func (p *page) color(name string, value, fallback func() string, swatches []swatch, set func(hex string)) {
	draft := ui.NewSignal(ui.Untrack(value))
	ui.Watch(value, func(v, _ string) { draft.Set(v) })
	commit := func(text string, done bool) {
		hex, ok := "", false
		if done || hex6.MatchString(strings.TrimSpace(text)) {
			hex, ok = theme.NormalizeHex(text)
		}
		switch {
		case ok && hex != value():
			set(hex)
		case done:
			draft.Set(value())
		}
	}
	shown := func() string {
		if v := value(); v != "" {
			return v
		}
		return fallback()
	}
	ui.Row().Style(colorRow).Children(func() {
		for _, sw := range swatches {
			ui.Button("").Label(name+"："+sw.label).Tooltip(sw.label+" ("+sw.hex+")").
				Style(swatchBox, s.Background(s.Hex(sw.hex)), s.When(func() bool { return strings.EqualFold(value(), sw.hex) }, swatchOn)).
				OnClick(func() { set(sw.hex) })
		}
		open := ui.NewSignal(false)
		picker := ui.Button("").Label("自由拾取" + name).Tooltip("自由拾取" + name).Style(pickButton).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.Box().Style(pickChip, s.Background(func() s.Color { return s.Hex(shown()) }))
			ui.Text("自由拾色")
		})
		ui.Popover(picker, open, func(panel ui.Element) {
			panel.Style(pickerBox)
			ui.ColorPicker(bridge(func() s.Color { return s.Hex(shown()) }, func(c s.Color) { set(fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)) }))
		})
		ui.TextInput(draft).Placeholder(fallback).OnChange(func() { commit(draft.Peek(), false) }).OnSubmit(func() { commit(draft.Peek(), true) }).
			OnFocus(func(in bool) {
				if !in {
					commit(draft.Peek(), true)
				}
			}).Label(name + "十六进制色值").Style(hexField)
		ui.Show(func() bool { return value() != "" }, func() {
			ui.Button("").Label("恢复默认").Style(clearColor, p.xs()).OnClick(func() { set("") }).Children(func() {
				icon.Of(icon.RotateCcw, 12)
				ui.Text("恢复默认")
			})
		})
	})
}

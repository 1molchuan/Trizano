package theme

import s "github.com/egoist/mygo/style"

// Lengths of index.css and of the web's layout, in DIPs.
const (
	RadiusSM       = 4
	RadiusMD       = 6
	RadiusLG       = 8
	RadiusXL       = 12
	Radius2XL      = 16
	RadiusCard     = 14 // --radius-card
	RadiusComposer = 18 // --radius-composer
	RadiusMenu     = 14 // --radius-menu
	// TopBar is --workspace-topbar-height: the chat's header and the panes'
	// headers line up on it.
	TopBar = 48
	// SidebarWidth is the sidebar's 16rem.
	SidebarWidth = 256
	// ChatWidth is --chat-content-max-width at the "comfortable" setting, 46rem
	// (index.css's own 48rem never shows: useSettingsEffects always sets it);
	// ChatMax is the column's width as the setting has it.
	ChatWidth = 736
	// The chat column's gutter (.chat-lane): 0.75rem, and 3rem from a
	// window 640 wide (Tailwind's sm).
	LaneNarrow, LaneWide, LaneBreak = 12, 48, 640
)

// Sm is Tailwind's sm breakpoint: under it the web's controls are larger
// (h-9 where sm:h-8, text-base where sm:text-sm).
const Sm = 640

// OnPhone is phone while the window is narrower than Sm, and desktop from
// it.
func OnPhone(desktop, phone s.Attr) s.Attr {
	return s.Dynamic(func() s.Attr {
		if Current().Narrow.Get() {
			return phone
		}
		return desktop
	})
}

// Text sizes with the line heights Tailwind gives them.
var (
	Text3XS = s.Of(s.FontSize(10), s.FixedLineHeight(14))
	Text2XS = s.Of(s.FontSize(11), s.FixedLineHeight(16))
	TextXS  = s.Of(s.FontSize(12), s.FixedLineHeight(16))
	TextSM  = s.Of(s.FontSize(14), s.FixedLineHeight(20))
	// TextBase is text-base, which the web's controls have under sm.
	TextBase = s.Of(s.FontSize(16), s.FixedLineHeight(24))
	TextLG   = s.Of(s.FontSize(18), s.FixedLineHeight(28))
	Text3XL  = s.Of(s.FontSize(30), s.FixedLineHeight(36))
	// Body is the page's text: text-sm in the foreground.
	Body = s.Of(TextSM, s.TextColor(s.Palette.Text))
)

// Buttons, as web/src/components/ui/button.tsx draws them on a desktop:
// a variant, then a size.
//
//	ui.Button("允许一次").Style(theme.Primary, theme.ButtonXS)
var (
	button = s.Of(
		OnPhone(s.Height(32), s.Height(36)), s.Padding(0, 11), s.Gap(8), s.Radius(RadiusLG), s.BorderWidth(1),
		OnPhone(TextSM, TextBase), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer),
		s.Pressed(s.Scale(0.975)), s.Disabled(s.Opacity(0.64)),
	)
	Primary = s.Of(button,
		s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.Palette.Accent.Alpha(0.24)}, s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, 0.16), Inset: true}),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.9))),
		s.Pressed(s.Background(s.Palette.Accent.Alpha(0.9))),
	)
	Secondary = s.Of(button,
		s.Background(s.Palette.Surface), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Surface.Alpha(0.9))),
		s.Pressed(s.Background(s.Palette.Surface.Alpha(0.8))),
	)
	Outline = s.Of(button,
		s.Background(outlineFace), s.BorderColor(Input), s.TextColor(s.Palette.Text),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: ShadowXS}),
		s.Hover(s.Background(outlineHover)),
		s.Pressed(s.Background(outlineHover)),
	)
	Destructive = s.Of(button,
		s.Background(s.Palette.Danger), s.BorderColor(s.Palette.Danger), s.TextColor(s.Hex("#ffffff")),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: s.Palette.Danger.Alpha(0.24)}, s.BoxShadow{Y: 1, Color: s.RGBA(255, 255, 255, 0.16), Inset: true}),
		s.Hover(s.Background(s.Palette.Danger.Alpha(0.9))),
		s.Pressed(s.Background(s.Palette.Danger.Alpha(0.9))),
	)
	Ghost = s.Of(button,
		s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfaceHover)),
	)
	// The sizes, which are a step larger under sm: h-8 sm:h-7, h-7 sm:h-6
	// with text-sm sm:text-xs, size-7 sm:size-6, size-8 sm:size-7.
	ButtonSM     = s.Of(OnPhone(s.Height(28), s.Height(32)), s.Padding(0, 9), s.Gap(6))
	ButtonXS     = s.Of(OnPhone(s.Height(24), s.Height(28)), s.Padding(0, 7), s.Gap(4), s.Radius(RadiusMD), OnPhone(TextXS, TextSM))
	ButtonIconXS = s.Of(OnPhone(s.Of(s.Width(24), s.Height(24)), s.Of(s.Width(28), s.Height(28))), s.Padding(0), s.Radius(RadiusMD))
	ButtonIconSM = s.Of(OnPhone(s.Of(s.Width(28), s.Height(28)), s.Of(s.Width(32), s.Height(32))), s.Padding(0))
)

// The faces of outline buttons (the popover's, and in the dark --input at 32%)
// and of fields (the background's, and the same in the dark), and the hover of
// an outline button (--accent at 50%, and in the dark --input at 64%).
var (
	outlineFace  = dyn(func(v Vars, dark bool) s.Color { return darkInput(v, dark, "--popover", 0.32) })
	fieldFace    = dyn(func(v Vars, dark bool) s.Color { return darkInput(v, dark, "--background", 0.32) })
	outlineHover = dyn(func(v Vars, dark bool) s.Color {
		if dark {
			return v.Color("--input").Alpha(0.64)
		}
		return v.Color("--accent").Alpha(0.5)
	})
)

// darkInput is the property in a light palette and --input faded to a in a
// dark one.
func darkInput(v Vars, dark bool, light string, a float32) s.Color {
	if dark {
		return v.Color("--input").Alpha(a)
	}
	return v.Color(light)
}

// Field is a text field as web/src/components/ui/input.tsx draws it: a
// border of --input, which the focus turns to --ring with a halo of it.
var Field = s.Of(
	OnPhone(s.Height(32), s.Height(36)), s.Padding(0, 11), s.Radius(RadiusLG), s.BorderWidth(1), s.BorderColor(Input), s.Background(fieldFace),
	OnPhone(TextSM, TextBase), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: ShadowXS}), s.PlaceholderColor(s.Palette.TextMuted.Alpha(0.72)),
	s.Hover(), s.Focused(s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Focus.Alpha(0.24)})),
	s.Disabled(s.Opacity(0.64)),
)

// Shapes the components share.
var (
	// Mono is font-mono, which the code font setting sets.
	Mono = s.Font(codeFont)
	// PanelBox is a popover's face and --shadow-panel: a ring of --border
	// and --popover-drop.
	PanelBox = s.Of(s.Background(Popover), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.LightDark(s.RGBA(0, 0, 0, 0.12), s.RGBA(0, 0, 0, 0.32))},
			s.BoxShadow{Y: 2, Blur: 6, Color: s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(0, 0, 0, 0.2))}))
	// Dot is a status's dot, size-1.5.
	Dot = s.Of(s.Width(6), s.Height(6), s.Radius(3), s.NoShrink(true))
	// CardBox is a card of the timeline: rounded-card, a border, the card's
	// face.
	CardBox = s.Of(s.Radius(RadiusCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(Card))
	// ComposerBox is the composer's frame, --shadow-composer, which the
	// focus inside it deepens (--shadow-composer-focus).
	ComposerBox = s.Of(s.Radius(RadiusComposer), s.Background(Card), s.BorderWidth(1), s.BorderColor(Input),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.04)}, s.BoxShadow{Y: 12, Blur: 32, Spread: -10, Color: s.RGBA(0, 0, 0, 0.1)}),
		s.FocusWithin(s.BorderColor(s.Palette.BorderStrong),
			s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: s.RGBA(0, 0, 0, 0.06)}, s.BoxShadow{Y: 16, Blur: 38, Spread: -10, Color: s.RGBA(0, 0, 0, 0.16)})))
	// CodeBox is a block of a command and its output: .bg-code, a faint
	// border, text-xs on 20 in the code font.
	CodeBox = s.Of(s.Radius(RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Background(Code),
		s.Padding(10, 12), s.Gap(6), TextXS, s.FixedLineHeight(20), s.Font(codeFont), s.TextColor(codeFg), s.BreakAll(true))
)

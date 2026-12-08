// Package theme is the web client's look as MyGo's: the theme it shows by
// default ("codex" in web/src/hooks/useTheme.ts, over :root of
// web/src/index.css), light and dark, its fonts, and the styles its
// components share.
//
// Conversions:
//
//   - 1rem is 16 DIPs; Tailwind's spacing unit (p-1, gap-1, size-1) is
//     4 DIPs, so p-2.5 is 10. A text size sets its line height as Tailwind's
//     does (text-sm is 14 on 20), through FixedLineHeight; text-[13px] keeps
//     the line height around it, 20 for the body.
//   - Radii: rounded-sm 4, rounded-md 6, rounded-lg 8 (--radius), rounded-xl
//     12, rounded-2xl 16, rounded-card 14, rounded-composer 18.
//   - Colors take the dark variant where index.css gives one. Translucent
//     tokens stay translucent; "x/50" is the token at half its alpha.
//   - Tailwind's palette (amber-600 and the like, the status colors) is
//     oklch, as v4 defines it.
//   - lucide icons draw at a stroke of 1.75, as index.css makes them.
//
// Tokens of index.css and their names here:
//
//	--background            s.Palette.Background
//	--foreground            s.Palette.Text
//	--muted-foreground      s.Palette.TextMuted
//	--border                s.Palette.Border
//	--border-strong         s.Palette.BorderStrong
//	--primary               s.Palette.Accent (primary buttons, checked controls)
//	--primary-hover         s.Palette.AccentHover, AccentPressed
//	--primary-foreground    s.Palette.AccentText
//	--secondary             s.Palette.Surface
//	--accent                s.Palette.SurfaceHover (the hover of rows and ghost buttons)
//	--accent-selected       s.Palette.SurfacePressed
//	--destructive           s.Palette.Danger
//	--warning               s.Palette.Warning
//	--success               s.Palette.Success
//	--ring                  s.Palette.Focus; Selection is it at a quarter
//	--scrollbar-thumb       s.Palette.Scrollbar
//	--text-secondary        Subtle
//	--placeholder           Placeholder
//	--sidebar               Sidebar
//	--sidebar-selected      SidebarSelected
//	--sidebar-border        SidebarBorder
//	--card                  Card
//	--popover               Popover
//	--muted                 Muted
//	--border-line           Divider
//	--input                 Input
//	--code-background       Code
//	--inline-code           InlineCode
//	--clay-emphasized       ClayEmphasized
//	--info                  Info
//	--info-foreground       InfoForeground
//	--destructive-foreground DestructiveForeground
//	--warning-foreground    WarningForeground
//	--error-surface         ErrorSurface
//	--warning-surface       WarningSurface
//	--diff-addition-foreground, --diff-deletion-foreground  DiffAdd, DiffDel
//	STATUS in SessionBits.tsx  Status
//	--font-sans, --font-mono   Font
//	text-xs, text-sm, …        TextXS, TextSM, … (size and line height)
package theme

import (
	"embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	// MyGo's own strings, as the code editor's and the menus', in Chinese.
	_ "github.com/egoist/mygo/locales/zh-Hans"
)

// Locale is the language of the interface, for MyGo's own strings.
const Locale = "zh-Hans"

// Font is the family of all text, as --font-sans and --font-mono: Maple
// Mono CN where the system has it, else the Maple Mono embedded here, and
// the system's fonts for what it lacks, as Chinese.
const Font = "Maple Mono CN, Maple Mono"

//go:embed fonts/*.ttf
var fonts embed.FS

func init() {
	files, _ := fonts.ReadDir("fonts")
	for _, f := range files {
		data, _ := fonts.ReadFile("fonts/" + f.Name())
		if err := ui.RegisterFont(data, "Maple Mono"); err != nil {
			panic(err)
		}
	}
}

// Mode is how a window picks light or dark.
type Mode uint8

const (
	// System follows the system's appearance.
	System Mode = iota
	Light
	Dark
)

// Use gives the window the web's theme, and returns the mode it follows,
// System at first, which a setting changes. Call it once, at the top of the
// window's view.
func Use() *ui.Signal[Mode] {
	c := ui.Current()
	mode := ui.NewSignal(System)
	ui.Watch(mode.Get, func(m, _ Mode) {
		switch m {
		case Light:
			c.SetTheme(lightTheme)
		case Dark:
			c.SetTheme(darkTheme)
		default:
			c.SetThemes(lightTheme, darkTheme)
		}
	})
	return mode
}

// The window themes, light and dark, from index.css.
var lightTheme, darkTheme = &ui.Theme{
	Background:         s.Hex("#ffffff"),
	Surface:            s.Hex("#f1f3f7"),
	SurfaceHover:       s.Hex("#0f172a0d"),
	SurfacePressed:     s.Hex("#2563eb18"),
	Border:             s.Hex("#0f172a14"),
	BorderStrong:       s.Hex("#0f172a30"),
	Text:               s.Hex("#111318"),
	TextMuted:          s.Hex("#6b7280"),
	Accent:             s.Hex("#111318"),
	AccentHover:        s.Hex("#2c313c"),
	AccentPressed:      s.Hex("#2c313c"),
	AccentText:         s.Hex("#ffffff"),
	Danger:             s.Hex("#dc2626"),
	Warning:            s.Hex("#d97706"),
	Success:            s.Hex("#16a34a"),
	Selection:          s.Hex("#2563eb40"),
	Focus:              s.Hex("#2563eb"),
	Scrollbar:          s.Hex("#0f172a38"),
	Inverse:            s.Hex("#111318"),
	InverseText:        s.Hex("#ffffff"),
	FontSize:           14,
	Font:               Font,
	DisableAutoDimming: true,
	Radius:             8,
	Spacing:            4,
	// ::-webkit-scrollbar is 6 wide with a radius of 3.
	ScrollbarWidth:  6,
	FocusRingWidth:  2,
	FocusRingOffset: 1,
}, &ui.Theme{
	Dark:               true,
	Background:         s.Hex("#141518"),
	Surface:            s.Hex("#ffffff14"),
	SurfaceHover:       s.Hex("#ffffff0e"),
	SurfacePressed:     s.Hex("#ffffff1a"),
	Border:             s.Hex("#ffffff12"),
	BorderStrong:       s.Hex("#ffffff2e"),
	Text:               s.Hex("#eceef2"),
	TextMuted:          s.Hex("#7a8191"),
	Accent:             s.Hex("#eef0f4"),
	AccentHover:        s.Hex("#d8dce4"),
	AccentPressed:      s.Hex("#d8dce4"),
	AccentText:         s.Hex("#0e0f12"),
	Danger:             s.Hex("#ef4444"),
	Warning:            s.Hex("#f59e0b"),
	Success:            s.Hex("#22c55e"),
	Selection:          s.Hex("#5b8ef440"),
	Focus:              s.Hex("#5b8ef4"),
	Scrollbar:          s.Hex("#ffffff30"),
	Inverse:            s.Hex("#eceef2"),
	InverseText:        s.Hex("#141518"),
	FontSize:           14,
	Font:               Font,
	DisableAutoDimming: true,
	Radius:             8,
	Spacing:            4,
	ScrollbarWidth:     6,
	FocusRingWidth:     2,
	FocusRingOffset:    1,
}

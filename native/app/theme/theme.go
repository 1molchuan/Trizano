// Package theme is the web client's look as MyGo's: its palettes (the eight
// presets of web/src/index.css and the colors derived from a custom
// background and accent, web/src/lib/colorTheme.ts), the choice among them
// and the device settings that restyle the page (Use, Appearance), its fonts,
// and the styles its components share.
//
// The tokens below hold the codex palette, the web's default, until a window's
// choice changes them: the colors of s.Palette through the window's theme, the
// others through pairs written in place (pairs.go).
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
//	--sidebar-foreground    SidebarForeground
//	--sidebar-accent        SidebarAccent
//	--card                  Card
//	--popover               Popover
//	--muted                 Muted
//	--card-fill             CardFill
//	--message-surface, --message-foreground  Message, MessageForeground
//	--border-line           Divider
//	--input                 Input
//	--code-background       Code
//	--inline-code           InlineCode
//	--clay-emphasized       ClayEmphasized
//	--info                  Info
//	--info-foreground       InfoForeground
//	--info-surface          InfoSurface
//	--destructive-foreground DestructiveForeground
//	--warning-foreground    WarningForeground
//	--success-foreground    SuccessForeground
//	--error-surface         ErrorSurface
//	--warning-surface       WarningSurface
//	--diff-addition-foreground, --diff-deletion-foreground  DiffAdd, DiffDel
//	STATUS in SessionBits.tsx  Status
//	--font-sans, --font-mono   Font
//	text-xs, text-sm, …        TextXS, TextSM, … (size and line height)
package theme

import (
	"embed"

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
	// The tokens start as the codex palette, the web's default, until a
	// window's Use says otherwise.
	light, ld := Derive(Codex, Custom{}, false)
	dark, dd := Derive(Codex, Custom{}, true)
	write(light, dark, ld, dd)

	files, _ := fonts.ReadDir("fonts")
	for _, f := range files {
		data, _ := fonts.ReadFile("fonts/" + f.Name())
		if err := ui.RegisterFont(data, "Maple Mono"); err != nil {
			panic(err)
		}
	}
}

// themeOf is the window theme of a palette: the colors that follow s.Palette,
// and the sizes of the web's root.
func themeOf(v Vars, dark bool) *ui.Theme {
	focus := v.Color("--ring")
	selection := focus
	// The selection is the ring at a quarter of its opacity.
	selection.A = 0x40
	return &ui.Theme{
		Dark:               dark,
		Background:         v.Color("--background"),
		Surface:            v.Color("--secondary"),
		SurfaceHover:       v.Color("--accent"),
		SurfacePressed:     v.Color("--accent-selected"),
		Border:             v.Color("--border"),
		BorderStrong:       v.Color("--border-strong"),
		Text:               v.Color("--foreground"),
		TextMuted:          v.Color("--muted-foreground"),
		Accent:             v.Color("--primary"),
		AccentHover:        v.Color("--primary-hover"),
		AccentPressed:      v.Color("--primary-hover"),
		AccentText:         v.Color("--primary-foreground"),
		Danger:             v.Color("--destructive"),
		Warning:            v.Color("--warning"),
		Success:            v.Color("--success"),
		Selection:          selection,
		Focus:              focus,
		Scrollbar:          v.Color("--scrollbar-thumb"),
		Inverse:            v.Color("--foreground"),
		InverseText:        v.Color("--background"),
		FontSize:           14,
		Font:               Font,
		DisableAutoDimming: true,
		// MyGo's controls take their corners from it since beta.10, drawn
		// for 6: at 6 they keep the corners matched to the web, a menu's
		// panel the web's rounded-lg (8).
		Radius:  6,
		Spacing: 4,
		// ::-webkit-scrollbar is 6 wide with a radius of 3.
		ScrollbarWidth:  6,
		FocusRingWidth:  2,
		FocusRingOffset: 1,
	}
}

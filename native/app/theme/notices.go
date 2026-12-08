package theme

import s "github.com/egoist/mygo/style"

// Mono is the code font at the text's size.
var Mono = s.Of(s.Font(codeFont))

// WarningTint is bg-warning/8, and bg-warning/16 in the dark: the faces of a
// warning badge.
var WarningTint = dyn(func(v Vars, dark bool) s.Color {
	if dark {
		return v.Color("--warning").Alpha(0.16)
	}
	return v.Color("--warning").Alpha(0.08)
})

// Badges, as web/src/components/ui/badge.tsx draws them on a desktop (sm:h-4.5,
// sm:text-xs): a variant on Badge.
var (
	Badge = s.Of(
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Height(18), s.MinWidth(18), s.Padding(0, 3),
		s.Radius(RadiusSM), s.BorderWidth(1), s.BorderColor(s.Transparent), TextXS, s.FontWeight(s.Medium),
	)
	BadgeOutline   = s.Of(s.BorderColor(Input), s.Background(fieldFace), s.TextColor(s.Palette.Text))
	BadgeSecondary = s.Of(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text))
)

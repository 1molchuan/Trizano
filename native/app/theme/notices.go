package theme

import s "github.com/egoist/mygo/style"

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

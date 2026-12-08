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
	// The tinted badges: a tone at 8% (16% in the dark) behind its words.
	BadgeSuccess = s.Of(s.Background(tint("--success")), s.TextColor(SuccessForeground))
	BadgeInfo    = s.Of(s.Background(tint("--info")), s.TextColor(InfoForeground))
	BadgeWarning = s.Of(s.Background(WarningBadge), s.TextColor(WarningForeground))
	BadgeError   = s.Of(s.Background(tint("--destructive")), s.TextColor(DestructiveForeground))
)

// SuccessForeground is --success-foreground, the words of a success badge.
var SuccessForeground = prop("--success-foreground")

// An info alert (web/src/components/ui/alert.tsx): rounded-xl, border-info/32,
// bg-info/4, px-3.5 py-3, gap-2, text-sm; its icon in --info.
var AlertInfo = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), s.Padding(12, 14), s.Radius(RadiusXL), s.BorderWidth(1),
	s.BorderColor(Info.Alpha(0.32)), s.Background(Info.Alpha(0.04)), TextSM)

// tint is a token of the palette at 8%, or 16% in the dark.
func tint(name string) s.Color {
	return dyn(func(v Vars, dark bool) s.Color {
		if dark {
			return v.Color(name).Alpha(0.16)
		}
		return v.Color(name).Alpha(0.08)
	})
}

// White is Tailwind's white, behind a QR code to scan in a dark window too.
var White = s.Hex("#ffffff")

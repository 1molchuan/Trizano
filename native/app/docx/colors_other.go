//go:build !js

package docx

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
)

const (
	// minTextContrast is the minimum WCAG contrast ratio required to keep an
	// explicit document text color instead of falling back to theme body text.
	minTextContrast = 3.0
)

// wordHighlights maps OOXML ST_HighlightColor names to sRGB hex colors.
var wordHighlights = map[string]string{
	"yellow":      "FEF08A",
	"green":       "BBF7D0",
	"cyan":        "A5F3FC",
	"magenta":     "F5D0FE",
	"blue":        "BFDBFE",
	"red":         "FECACA",
	"darkblue":    "1E3A8A",
	"darkcyan":    "155E75",
	"darkgreen":   "166534",
	"darkmagenta": "701A75",
	"darkred":     "991B1B",
	"darkyellow":  "854D0E",
	"darkgray":    "52525B",
	"lightgray":   "E4E4E7",
	"black":       "18181B",
	"white":       "FFFFFF",
}

func parseRGBHex(hex string) (r, g, b uint8, ok bool) {
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), true
}

func relLuminance(r, g, b uint8) float64 {
	lin := func(c uint8) float64 {
		v := float64(c) / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrastRatio(fg, bg s.Color) float64 {
	l1 := relLuminance(fg.R, fg.G, fg.B)
	l2 := relLuminance(bg.R, bg.G, bg.B)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// resolveTextColor keeps an explicit OOXML hex text color only when it has
// sufficient contrast against effectiveBg; otherwise it falls back to theme text.
func resolveTextColor(hex string, effectiveBg s.Color) (s.Color, bool) {
	r, g, b, ok := parseRGBHex(hex)
	if !ok {
		return s.Color{}, false
	}
	c := s.RGB(r, g, b)
	if contrastRatio(c, effectiveBg) < minTextContrast {
		return s.Color{}, false
	}
	return c, true
}

// resolveSurfaceColor adapts an OOXML highlight name or hex shading color for
// the active light/dark theme: dark mode lowers lightness while preserving hue
// so bright yellow or light gray backgrounds never glare.
func resolveSurfaceColor(highlight, shadingHex string, dark bool) (s.Color, bool) {
	hex := shadingHex
	if highlight != "" {
		if h, ok := wordHighlights[strings.ToLower(highlight)]; ok {
			hex = h
		}
	}
	r, g, b, ok := parseRGBHex(hex)
	if !ok {
		return s.Color{}, false
	}
	if !dark {
		return s.RGB(r, g, b), true
	}
	return darkenForDarkTheme(r, g, b), true
}

func darkenForDarkTheme(r, g, b uint8) s.Color {
	h, sat, l := rgbToHSL(r, g, b)
	// Compress bright backgrounds into a subdued dark band while preserving hue.
	l = math.Min(l*0.36, 0.27)
	l = math.Max(l, 0.14)
	sat = math.Min(sat, 0.55)
	dr, dg, db := hslToRGB(h, sat, l)
	return s.RGB(dr, dg, db)
}

func rgbToHSL(r8, g8, b8 uint8) (h, sat, l float64) {
	r, g, b := float64(r8)/255.0, float64(g8)/255.0, float64(b8)/255.0
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2.0
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		sat = d / (2.0 - mx - mn)
	} else {
		sat = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h /= 6.0
	return h, sat, l
}

func hslToRGB(h, sat, l float64) (uint8, uint8, uint8) {
	if sat == 0 {
		v := uint8(math.Round(l * 255))
		return v, v, v
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + sat)
	} else {
		q = l + sat - l*sat
	}
	p := 2*l - q
	hue2rgb := func(t float64) float64 {
		for t < 0 {
			t++
		}
		for t > 1 {
			t--
		}
		switch {
		case t < 1.0/6.0:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3.0:
			return p + (q-p)*(2.0/3.0-t)*6
		default:
			return p
		}
	}
	return uint8(math.Round(hue2rgb(h+1.0/3.0) * 255)),
		uint8(math.Round(hue2rgb(h) * 255)),
		uint8(math.Round(hue2rgb(h-1.0/3.0) * 255))
}

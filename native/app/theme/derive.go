package theme

import (
	"math"
	"strconv"
	"strings"
)

// Custom is the user's own colors over the preset: a page background and an
// accent, each "#rrggbb" or "" for none (web/src/lib/colorTheme.ts
// CustomThemeColors).
type Custom struct{ Background, Accent string }

// NormalizeHex turns "#rgb", "rgb", "#rrggbb" or "rrggbb" in any case, with
// blanks around it, into "#rrggbb" in lowercase; ok is false for anything else
// (colorTheme.ts normalizeHex).
func NormalizeHex(raw string) (hex string, ok bool) {
	t := strings.TrimSpace(raw)
	t = strings.TrimPrefix(t, "#")
	if len(t) != 6 && len(t) != 3 {
		return "", false
	}
	if _, err := strconv.ParseUint(t, 16, 32); err != nil {
		return "", false
	}
	t = strings.ToLower(t)
	if len(t) == 3 {
		t = string([]byte{t[0], t[0], t[1], t[1], t[2], t[2]})
	}
	return "#" + t, true
}

func hexToRgb(hex string) [3]float64 {
	var c [3]float64
	for i := range c {
		n, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c[i] = float64(n)
	}
	return c
}

func rgbToHex(r, g, b float64) string {
	b8 := func(n float64) string {
		v := int(max(0, min(255, math.Floor(n+0.5))))
		return string([]byte{"0123456789abcdef"[v>>4], "0123456789abcdef"[v&15]})
	}
	return "#" + b8(r) + b8(g) + b8(b)
}

// relativeLuminance is WCAG 2.1's, in [0, 1].
func relativeLuminance(hex string) float64 {
	c := hexToRgb(hex)
	for i, v := range c {
		v /= 255
		if v <= 0.03928 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

// isDarkColor is whether text on the color must be white; 0.36 is the web's
// threshold.
func isDarkColor(hex string) bool { return relativeLuminance(hex) < 0.36 }

// contrastForeground is white on dark or saturated colors and the page's
// obsidian on bright ones; 0.45 is the web's threshold.
func contrastForeground(bg string) string {
	if relativeLuminance(bg) < 0.45 {
		return "#ffffff"
	}
	return "#111318"
}

// mixHex mixes a toward b by w in [0, 1], channel by channel in sRGB.
func mixHex(a, b string, w float64) string {
	ca, cb := hexToRgb(a), hexToRgb(b)
	w = math.Max(0, math.Min(1, w))
	return rgbToHex(ca[0]+(cb[0]-ca[0])*w, ca[1]+(cb[1]-ca[1])*w, ca[2]+(cb[2]-ca[2])*w)
}

// customVars derives the complete set of colors a custom background and
// accent override, as buildCustomCssVars of web/src/lib/colorTheme.ts does,
// and whether the result is dark: a custom background decides that itself,
// else baseDark does. c is normalized.
func customVars(c Custom, baseDark bool) (dark bool, vars map[string]string) {
	bg, accent := c.Background, c.Accent
	dark = baseDark
	if bg != "" {
		dark = isDarkColor(bg)
	}
	vars = map[string]string{}
	set := func(kv ...string) {
		for i := 0; i < len(kv); i += 2 {
			vars[kv[i]] = kv[i+1]
		}
	}
	if bg != "" && dark {
		set("--ring-outer", "0px", "--ring-inner", "1px", "--background", bg, "--app-chrome-background", bg)
		sidebar := mixHex(bg, "#000000", 0.25)
		if bg == "#000000" {
			sidebar = "#08090c"
		}
		set("--sidebar", sidebar,
			"--card", mixHex(bg, "#ffffff", 0.065),
			"--popover", mixHex(bg, "#ffffff", 0.095),
			"--code-background", mixHex(bg, "#ffffff", 0.045),
			"--code-background-raised", mixHex(bg, "#ffffff", 0.085),
			"--inline-code", "#ffffff18")
		for _, k := range []string{"--foreground", "--card-foreground", "--popover-foreground", "--message-foreground", "--code-foreground",
			"--sidebar-foreground", "--sidebar-accent-foreground", "--secondary-foreground", "--accent-foreground"} {
			vars[k] = "#ffffff"
		}
		set("--text-secondary", "#d4d8e2", "--muted-foreground", "#9ca3b5", "--sidebar-muted-foreground", "#9ca3b5", "--placeholder", "#7f8699",
			"--primary", "#ffffff", "--primary-hover", "#e5e8f0", "--primary-foreground", "#111318",
			"--secondary", mixHex(bg, "#ffffff", 0.09),
			"--muted", mixHex(bg, "#ffffff", 0.08),
			"--accent", "#ffffff14", "--accent-selected", "#ffffff22", "--sidebar-accent", "#ffffff12", "--sidebar-selected", "#ffffff1a",
			"--border", "#ffffff1a", "--border-line", "#ffffff1e", "--border-strong", "#ffffff3a", "--input", "#ffffff28", "--sidebar-border", "#ffffff18",
			"--message-surface", mixHex(bg, "#ffffff", 0.12),
			"--terminal-background", bg, "--terminal-foreground", "#ffffff")
	} else if bg != "" {
		set("--ring-outer", "1px", "--ring-inner", "0px", "--background", bg, "--app-chrome-background", bg,
			"--sidebar", mixHex(bg, "#000000", 0.035),
			"--card", mixHex(bg, "#ffffff", 0.65),
			"--popover", "#ffffff",
			"--code-background", mixHex(bg, "#000000", 0.045),
			"--code-background-raised", mixHex(bg, "#000000", 0.075),
			"--inline-code", "#0f172a12")
		for _, k := range []string{"--foreground", "--card-foreground", "--popover-foreground", "--message-foreground", "--code-foreground",
			"--sidebar-foreground", "--sidebar-accent-foreground", "--secondary-foreground", "--accent-foreground"} {
			vars[k] = "#111318"
		}
		set("--text-secondary", "#3f4654", "--muted-foreground", "#666e7d", "--sidebar-muted-foreground", "#666e7d", "--placeholder", "#838b9b",
			"--primary", "#111318", "--primary-hover", "#2c313c", "--primary-foreground", "#ffffff",
			"--secondary", mixHex(bg, "#000000", 0.055),
			"--muted", mixHex(bg, "#000000", 0.055),
			"--accent", "#0f172a0e", "--accent-selected", "#0f172a18", "--sidebar-accent", "#0f172a0d", "--sidebar-selected", "#0f172a14",
			"--border", "#0f172a16", "--border-line", "#0f172a1a", "--border-strong", "#0f172a34", "--input", "#0f172a24", "--sidebar-border", "#0f172a14",
			"--message-surface", mixHex(bg, "#000000", 0.065),
			"--terminal-background", bg, "--terminal-foreground", "#111318")
	}

	if accent != "" {
		effectiveBg := bg
		if bg == "" {
			effectiveBg = "#ffffff"
			if dark {
				effectiveBg = "#141518"
			}
		}
		// Each pair is the amount of the other color mixed in, in a dark
		// theme and a light one.
		hover, bubble, clay, info := mixHex(accent, "#000000", 0.12), 0.13, mixHex(accent, "#000000", 0.16), mixHex(accent, "#000000", 0.15)
		if dark {
			hover, bubble, clay, info = mixHex(accent, "#ffffff", 0.14), 0.24, mixHex(accent, "#ffffff", 0.25), mixHex(accent, "#ffffff", 0.28)
		}
		bubbleBg := mixHex(effectiveBg, accent, bubble)
		set("--ring", accent, "--clay", accent, "--clay-emphasized", accent, "--clay-foreground", clay,
			"--message-action", accent, "--message-action-hover", hover, "--message-action-foreground", contrastForeground(accent),
			"--info", accent, "--info-foreground", info, "--info-surface", accent+"26", "--accent-selected", accent+"24",
			"--terminal-cursor", accent, "--message-surface", bubbleBg, "--message-foreground", contrastForeground(bubbleBg))
	}
	return dark, vars
}

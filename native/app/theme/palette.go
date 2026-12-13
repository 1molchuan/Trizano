package theme

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
)

// Variant is a preset palette of the web's theme picker
// (web/src/hooks/useTheme.ts ThemeVariant).
type Variant string

const (
	Codex      Variant = "codex"
	Oled       Variant = "oled"
	Claude     Variant = "claude"
	ClaudeCode Variant = "claude-code"
	Ocean      Variant = "ocean"
	Grove      Variant = "grove"
	Iris       Variant = "iris"
	Ember      Variant = "ember"
)

// Variants are the presets in the order the web lists them.
var Variants = []Variant{Codex, Oled, Claude, ClaudeCode, Ocean, Grove, Iris, Ember}

// block is the declarations of one rule of index.css: a property and its
// value as the stylesheet writes it.
type block [][2]string

// presets are the rules of html[data-theme=…] and html.dark[data-theme=…] of a
// variant; the Claude palette is :root itself and has none.
var presets = map[Variant][2]block{
	Codex:      {codexLightBlock, codexDarkBlock},
	Oled:       {oledLightBlock, oledDarkBlock},
	ClaudeCode: {claudeCodeLightBlock, claudeCodeDarkBlock},
	Ocean:      {oceanLightBlock, oceanDarkBlock},
	Grove:      {groveLightBlock, groveDarkBlock},
	Iris:       {irisLightBlock, irisDarkBlock},
	Ember:      {emberLightBlock, emberDarkBlock},
}

// Vars are the custom properties of the page's root as the browser computes
// them, a var() replaced by what it names.
type Vars map[string]string

// Derive is what the web computes for the root element of a palette: the
// stylesheet's cascade, a dark page taking the dark variant of :root, then the
// preset's rule and its dark rule, over which the custom colors' inline
// properties win. baseDark is the mode asking for dark; dark is whether the
// page is, which a custom background decides itself. c is normalized.
func Derive(v Variant, c Custom, baseDark bool) (vars Vars, dark bool) {
	dark, custom := customVars(c, baseDark)
	raw := Vars{}
	layers := []block{baseLightBlock}
	if dark {
		layers = append(layers, baseDarkBlock)
	}
	if p, ok := presets[v]; ok {
		layers = append(layers, p[0])
		if dark {
			layers = append(layers, p[1])
		}
	}
	for _, l := range layers {
		for _, d := range l {
			raw[d[0]] = d[1]
		}
	}
	for k, val := range custom {
		raw[k] = val
	}
	vars = Vars{}
	for k := range raw {
		vars[k] = raw.resolve(k)
	}
	return vars, dark
}

// resolve is the value of a property with its var() followed: every reference
// of the stylesheet is the whole value.
func (v Vars) resolve(name string) string {
	val := v[name]
	if ref, ok := strings.CutPrefix(val, "var("); ok {
		return v.resolve(strings.TrimSuffix(ref, ")"))
	}
	return val
}

// Color is the property as a color.
func (v Vars) Color(name string) s.Color { return parseColor(v[name]) }

// parseColor reads a color of the stylesheet: "#rgb", "#rrggbb", "#rrggbbaa",
// or "rgb(r g b / a%)".
func parseColor(val string) s.Color {
	if rest, ok := strings.CutPrefix(val, "rgb("); ok {
		f := strings.Fields(strings.NewReplacer("/", " ", "%)", " ", ")", " ").Replace(rest))
		var c [3]uint8
		for i := range c {
			n, err := strconv.ParseUint(f[i], 10, 8)
			if err != nil {
				panic(err)
			}
			c[i] = uint8(n)
		}
		a, err := strconv.ParseFloat(f[3], 32)
		if err != nil {
			panic(err)
		}
		return s.RGBA(c[0], c[1], c[2], float32(a)/100)
	}
	c, err := s.ParseHex(val)
	if err != nil {
		panic(fmt.Errorf("theme: %q is not a color", val))
	}
	return c
}

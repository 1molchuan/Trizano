package markdown

import (
	"errors"
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall/js"

	"github.com/egoist/mygo/ui"
)

// mathScript is MathJax's build, beside the page (web/build.sh copies it).
const mathScript = "vendor/tex-svg.js"

// mathjax is the page's MathJax: its script, loaded once as the first
// formula asks for it.
var mathjax struct {
	sync.Mutex
	loaded bool
}

// typeset typesets a formula with the page's MathJax, the SVG of its glyphs
// as paths: no fonts to load, and nothing for it to scan the page for.
var typeset = func(tex string, display bool) (string, error) {
	mathjax.Lock()
	defer mathjax.Unlock()
	if !mathjax.loaded {
		js.Global().Set("MathJax", map[string]any{
			"startup": map[string]any{"typeset": false},
			"svg":     map[string]any{"fontCache": "none"},
			// An undefined macro is an error, as KaTeX's: MathJax would show it
			// in red as text, which a mask of glyphs cannot color.
			"tex": map[string]any{"packages": map[string]any{"[-]": []any{"noundefined"}}},
		})
		if err := loadScript(mathScript); err != nil {
			return "", err
		}
		if _, err := await(js.Global().Get("MathJax").Get("startup").Get("promise")); err != nil {
			return "", err
		}
		mathjax.loaded = true
	}
	node, err := await(js.Global().Get("MathJax").Call("tex2svgPromise", tex, map[string]any{"display": display}))
	if err != nil {
		return "", err
	}
	return node.Call("querySelector", "svg").Get("outerHTML").String(), nil
}

// emUnits is the units of MathJax's SVG to the em: its view box is in
// thousandths of the font's size.
const emUnits = 1000

var startMath = func(tex string, display bool) *setting {
	e := &setting{done: make(chan struct{})}
	go func() {
		text, err := typeset(tex, display)
		if err == nil {
			e.f, err = parseFormula(text)
		}
		e.err = err
		close(e.done)
	}()
	return e
}

var (
	viewBox   = regexp.MustCompile(`viewBox="(-?[\d.]+) (-?[\d.]+) (-?[\d.]+) (-?[\d.]+)"`)
	sizeAttrs = regexp.MustCompile(` (?:width|height|style)="[^"]*"`)
	// mathError is what MathJax puts in the SVG of a formula it cannot read.
	mathError = regexp.MustCompile(`data-mjx-error="([^"]*)"`)
)

// parseFormula reads the SVG MathJax typeset: its view box, whose origin is
// the baseline of the formula, gives its box. Its own width and height are
// in ex, which MyGo does not read.
func parseFormula(text string) (*formula, error) {
	if m := mathError.FindStringSubmatch(text); m != nil {
		return nil, errors.New(html.UnescapeString(m[1]))
	}
	m := viewBox.FindStringSubmatch(text)
	var v [4]float32
	for i := range v {
		f, _ := strconv.ParseFloat(m[i+1], 32)
		v[i] = float32(f)
	}
	head, rest, _ := strings.Cut(text, ">")
	svg, err := ui.ParseSVG([]byte(sizeAttrs.ReplaceAllString(head, "") + ">" + rest))
	if err != nil {
		return nil, err
	}
	return &formula{svg: svg, w: v[2] / emUnits, h: -v[1] / emUnits, d: (v[1] + v[3]) / emUnits}, nil
}

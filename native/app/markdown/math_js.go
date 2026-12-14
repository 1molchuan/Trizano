package markdown

import (
	"errors"
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall/js"
	"time"

	s "github.com/egoist/mygo/style"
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

const (
	// emUnits is the units of MathJax's SVG to the em: its view box is in
	// thousandths of the font's size.
	emUnits = 1000
	// settleFor is how long a view waits after a formula it showed as TeX is
	// typeset before it shows them: the formulas of a reply come together.
	settleFor = 120 * time.Millisecond
)

func startMath(tex string, display bool) *setting {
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

// formula returns the formula of tex, ok false while it is being typeset:
// the view is made anew once it is.
func (v *view) formula(tex string, display bool) (*setting, bool) {
	e := lookup(tex, display)
	select {
	case <-e.done:
		return e, true
	default:
	}
	if !v.math.waiting[e] {
		v.math.waiting[e] = true
		go func() {
			<-e.done
			v.c.Post(func() { v.settled(e) })
		}()
	}
	return e, false
}

// settled is a formula the view waited for being typeset: the view shows it
// after the others that come with it.
func (v *view) settled(e *setting) {
	delete(v.math.waiting, e)
	if v.math.gone || v.math.pending {
		return
	}
	v.math.pending = true
	v.math.stop = v.c.After(settleFor, func() {
		v.math.pending = false
		v.math.epoch.Update(func(n int) int { return n + 1 })
	})
}

type formulaText struct{}

func (f *formula) draw(p *ui.Painter, r ui.Rect, color s.Color) {
	p.Icon(f.svg, r, color)
}

func (f *formula) display(k float32, color s.Color) {
	ui.Icon(f.svg).Style(s.Width(f.w*k), s.Height((f.h+f.d)*k), s.NoShrink(true), s.TextColor(color))
}

package markdown

import (
	"errors"
	"html"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/app/theme"
)

// Math. MathJax typesets a formula's TeX into an SVG of its glyphs' paths,
// which MyGo draws as it does an icon, in the color of the text, so that a
// formula is typeset once, whatever the theme, the color or the size it is
// shown in. Browsers use the page's MathJax, loaded as the first formula
// asks for it (math_js.go); desktops the child that renders diagrams, which
// loads it in its web view as well (math_other.go).
//
// A formula shows as its TeX until it is typeset, and again if MathJax says
// it is wrong, as KaTeX shows what it cannot typeset on the web (rehype-katex
// leaves its source in KaTeX's errorColor).

const (
	// mathScale is a formula's size against the text around it: .katex is
	// font-size 1.21em of KaTeX's fonts, which MathJax's glyphs match at 1.3
	// (measured against the web's formulas in the parity bench).
	mathScale = 1.3
	// emUnits is the units of MathJax's SVG to the em: its view box is in
	// thousandths of the font's size.
	emUnits = 1000
	// settleFor is how long a view waits after a formula it showed as TeX is
	// typeset before it shows them: the formulas of a reply come together.
	settleFor = 120 * time.Millisecond
	// kept is how many formulas stay typeset: a reply that streams a formula
	// asks for each of its beginnings.
	kept = 512
)

// errorColor is KaTeX's default errorColor, which the web shows a formula it
// cannot typeset in.
var errorColor = s.RGB(0xcc, 0, 0)

// formula is a formula typeset: its glyphs, and its box in ems of its font,
// above the baseline and below it.
type formula struct {
	svg     *ui.SVG
	w, h, d float32
}

// setting is a formula being typeset, or typeset.
type setting struct {
	done chan struct{}
	f    *formula
	err  error
}

type mathKey struct {
	tex     string
	display bool
}

// formulas are the formulas by their TeX and whether they are display math,
// which a formula shown twice shares, even while it is typeset, and which
// fails once.
var formulas = struct {
	sync.Mutex
	m map[mathKey]*setting
}{m: map[mathKey]*setting{}}

// lookup returns the formula of tex, starting to typeset it if it is new.
func lookup(tex string, display bool) *setting {
	k := mathKey{tex, display}
	formulas.Lock()
	defer formulas.Unlock()
	e, ok := formulas.m[k]
	if !ok {
		// Past what is kept, any of the others goes: a view that shows it
		// holds it, and one that asks again has it typeset again.
		for old := range formulas.m {
			if len(formulas.m) < kept {
				break
			}
			delete(formulas.m, old)
		}
		e = &setting{done: make(chan struct{})}
		formulas.m[k] = e
		go func() {
			text, err := typeset(tex, display)
			if err == nil {
				e.f, err = parseFormula(text)
			}
			e.err = err
			close(e.done)
		}()
	}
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

// mathState is what a view waits for: the formulas it showed as TeX, and
// the turn of its epoch that shows them typeset.
type mathState struct {
	epoch   *ui.Signal[int]
	waiting map[*setting]bool
	pending bool
	gone    bool
	stop    func()
	// failed are the objects of the formulas that failed, by their TeX and
	// the size of the text: a paragraph asks for them as it changes.
	failed map[failedKey]markdown.InlineObject
}

type failedKey struct {
	tex  string
	size float32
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

// inlineMath makes the math within text an object of it, standing on the
// baseline: the formula, or its TeX in the error's color where it failed,
// none while it is typeset (Options.InlineMath).
func (v *view) inlineMath(tex string, size float32) (markdown.InlineObject, bool) {
	e, ok := v.formula(tex, false)
	switch {
	case !ok:
		return markdown.InlineObject{}, false
	case e.err != nil:
		return v.failedMath(tex, size), true
	}
	f, k := e.f, size*mathScale
	return markdown.InlineObject{
		Width: f.w * k, Height: f.h * k, Depth: f.d * k,
		Draw: func(p *ui.Painter, r ui.Rect) { p.Icon(f.svg, r, themeText(v.o)) },
	}, true
}

// failedMath is the TeX of a formula that failed, as text of the error's
// color in the font of the text around it, which is what the web shows.
func (v *view) failedMath(tex string, size float32) markdown.InlineObject {
	k := failedKey{tex, size}
	if o, ok := v.math.failed[k]; ok {
		return o
	}
	l := v.c.ShapeText(tex, s.Of(s.Font(theme.Font), s.FontSize(size)), 0)
	o := markdown.InlineObject{
		Width: l.Width, Height: l.Lines[0].Baseline, Depth: l.Height - l.Lines[0].Baseline,
		Draw: func(p *ui.Painter, r ui.Rect) { p.Text(l, r.X, r.Y, errorColor) },
	}
	v.math.failed[k] = o
	return o
}

// A block of display math: .katex-display is block, centered, scrolling
// sideways where the formula is wider than the text, with a margin of 1em.
var (
	mathBlock  = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(5, 0))
	mathScroll = s.Of(s.Overflow(s.ScrollX), s.MaxWidth(s.Percent(100)))
)

// mathDisplay makes a block of display math (Options.Math): the formula, or
// its TeX until it is typeset, and in the error's color where it failed.
func (v *view) mathDisplay(tex string) {
	e, ok := v.formula(tex, true)
	ui.Column().Style(mathBlock).Children(func() {
		ui.Column().Style(mathScroll).DragAxis(s.Horizontal).Children(func() {
			switch {
			case !ok:
				// As MyGo shows math it does not make.
				ui.Text(tex).Style(s.Font(v.look.codeFont), s.FontSize(float32(v.look.codeSize)), s.TextColor(theme.Subtle), s.NoWrap(true))
			case e.err != nil:
				ui.Text(tex).Style(s.Font(theme.Font), s.FontSize(v.size), s.TextColor(errorColor), s.NoWrap(true))
			default:
				f, k := e.f, v.size*mathScale
				ui.Icon(f.svg).Style(s.Width(f.w*k), s.Height((f.h+f.d)*k), s.NoShrink(true), s.TextColor(themeText(v.o)))
			}
		})
	})
}

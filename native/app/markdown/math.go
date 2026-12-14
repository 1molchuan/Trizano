package markdown

import (
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/app/theme"
)

// Desktop formulas are laid out synchronously in this process. Browsers load
// the page's MathJax on demand and lay formulas out asynchronously. Until a
// formula is ready, Markdown shows its TeX, and shows it in red when it fails.
const (
	// .katex is 1.21em. MathJax glyphs align at 1.3, and measured STIX widths
	// match MathJax at the same scale.
	mathScale = 1.3
	// MathJax's viewBox uses thousandths of an em.
	emUnits   = 1000
	// settleFor groups formulas from one streamed reply into a single redraw.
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
	runs    []mathRun
	w, h, d float32
}

type mathRun struct {
	text        string
	x, y, scale float32
}

// Painting the SVG first releases the font-atlas lock before fallback text is measured.
func (f *formula) draw(p *ui.Painter, r ui.Rect, color s.Color) {
	p.Icon(f.svg, r, color)
	em := r.W / f.w
	for _, run := range f.runs {
		l := p.ShapeText(run.text, s.Of(s.Font(theme.Font), s.FontSize(em*run.scale/mathScale)), 0)
		p.Text(l, r.X+run.x*em, r.Y+(f.h+run.y)*em-l.Lines[0].Baseline, color)
	}
}

func (f *formula) display(k float32, color s.Color) {
	ui.Box().Style(s.Width(f.w*k), s.Height((f.h+f.d)*k), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		f.draw(p, r, color)
	})
}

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
		e = startMath(tex, display)
		formulas.m[k] = e
	}
	return e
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
		Draw: func(p *ui.Painter, r ui.Rect) { f.draw(p, r, themeText(v.o)) },
	}, true
}

// formula returns a typeset formula, waiting for it on the next redraw when
// the browser's asynchronous MathJax has not finished yet.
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
				f.display(k, themeText(v.o))
			}
		})
	})
}

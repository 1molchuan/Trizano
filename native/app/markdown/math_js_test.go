package markdown

// The behaviors of the web's math (remark-math and rehype-katex in
// web/src/components/Markdown.tsx, Markdown.test.tsx), each a test below,
// with a typesetter of the tests' own in MathJax's place:
//
//  1. Math within text shows its TeX until it is typeset, then the formula in
//     its place. (TestInlineMathReplacesSource)
//  2. A block of display math does the same. (TestDisplayMathReplacesSource)
//  3. A formula MathJax cannot read keeps its TeX, in KaTeX's red, inline and
//     as a block. (TestBrokenMathKeepsSource)
//  4. A formula shown twice is typeset once, whether inline or a block; the
//     same TeX as the other kind is another formula. (TestMathTypesetOnce)
//  5. A formula is drawn in the color of the text, which follows the theme
//     and the color the view is given, without being typeset again.
//     (TestMathFollowsTextColor)
//  6. Copying text with math in it gives its TeX, delimiters and all.
//     (TestCopyingMathGivesTeX)

import (
	"image/color"
	"strings"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fakeTypeset typesets formulas as black boxes as wide as their TeX is long,
// in the SVG MathJax makes (a view box in thousandths of an em, the baseline
// at its y origin), and the TeX "\bad" as MathJax does when it cannot read
// it. It returns what it typeset.
func fakeTypeset(t *testing.T) *[]string {
	var (
		mu  sync.Mutex
		got []string
	)
	old := typeset
	typeset = func(tex string, display bool) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		kind := "inline"
		if display {
			kind = "display"
		}
		got = append(got, kind+" "+tex)
		if strings.Contains(tex, `\bad`) {
			return `<svg xmlns="http://www.w3.org/2000/svg" width="8ex" height="2ex" viewBox="0 -800 3000 900"><g data-mml-node="merror" data-mjx-error="Undefined control sequence \bad"></g></svg>`, nil
		}
		w := itoa(400 * len(tex))
		return `<svg xmlns="http://www.w3.org/2000/svg" width="8ex" height="2ex" viewBox="0 -800 ` + w + ` 900" style="vertical-align: -0.1ex;"><g><rect y="-800" width="` + w + `" height="900"/></g></svg>`, nil
	}
	formulas.Lock()
	formulas.m = map[mathKey]*setting{}
	formulas.Unlock()
	t.Cleanup(func() { typeset = old })
	return &got
}

// typeset runs frames until the page shows no TeX of a formula as text.
func (p *page) typeset(t *testing.T, tex string) {
	t.Helper()
	p.waitFor(t, "typeset "+tex, func() bool { return !p.HasText(tex) })
	p.Advance(time.Second)
}

// inkOf is the color the pixel of the window farthest from its background's
// is, where what is drawn is.
func (p *page) inkOf() color.RGBA {
	img := p.Image()
	bg, b := img.RGBAAt(2, 2), img.Bounds()
	var ink color.RGBA
	far := -1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := img.RGBAAt(x, y); apart(c, bg) > far {
				ink, far = c, apart(c, bg)
			}
		}
	}
	return ink
}

// hasRed tells whether r holds pixels of the error's color, as text
// antialiased has some of it.
func (p *page) hasRed(r ui.Rect) bool {
	img := p.Image()
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if c := img.RGBAAt(x, y); c.R > 190 && c.G < 60 && c.B < 60 {
				return true
			}
		}
	}
	return false
}

func apart(a, b color.RGBA) int {
	d := func(x, y uint8) int { return max(int(x), int(y)) - min(int(x), int(y)) }
	return d(a.R, b.R) + d(a.G, b.G) + d(a.B, b.B)
}

func TestInlineMathReplacesSource(t *testing.T) {
	fakeTypeset(t)
	hold, typesetting := make(chan struct{}), typeset
	typeset = func(tex string, display bool) (string, error) { <-hold; return typesetting(tex, display) }
	t.Cleanup(func() { typeset = typesetting })
	p := finished(t, "能量 $E=mc^2$ 守恒")
	if !p.HasText("E=mc^2") {
		t.Fatalf("before: %q", p.Texts())
	}
	close(hold)
	p.typeset(t, "E=mc^2")
	if !p.HasExactText("能量 ￼ 守恒") {
		t.Errorf("after: %q", p.Texts())
	}
}

func TestDisplayMathReplacesSource(t *testing.T) {
	fakeTypeset(t)
	hold, typesetting := make(chan struct{}), typeset
	typeset = func(tex string, display bool) (string, error) { <-hold; return typesetting(tex, display) }
	t.Cleanup(func() { typeset = typesetting })
	p := finished(t, "见下式：\n\n$$\n\\int_0^1 x\\,dx\n$$\n\n完")
	if !p.HasExactText("\\int_0^1 x\\,dx") {
		t.Fatalf("before: %q", p.Texts())
	}
	close(hold)
	p.typeset(t, "\\int_0^1 x\\,dx")
	if !p.HasExactText("见下式：") || !p.HasExactText("完") {
		t.Errorf("after: %q", p.Texts())
	}
}

func TestBrokenMathKeepsSource(t *testing.T) {
	fakeTypeset(t)
	p := finished(t, "行内 $\\bad{x}$ 与块：\n\n$$\n\\bad{y}\n$$")
	p.waitFor(t, "block", func() bool { return p.HasExactText("\\bad{y}") })
	p.Advance(time.Second)
	// The inline source is an object of its paragraph, the block's is text:
	// both in the error's color.
	if p.HasText("\\bad{x}") {
		t.Errorf("texts %q", p.Texts())
	}
	for _, text := range []string{"行内 ￼ 与块：", "\\bad{y}"} {
		if r, ok := p.Find(text); !ok || !p.hasRed(r) {
			t.Errorf("no red in %q (%v), texts %q", text, r, p.Texts())
		}
	}
}

func TestMathTypesetOnce(t *testing.T) {
	typeseted := fakeTypeset(t)
	p := finished(t, "甲 $a+b$ 乙 $a+b$ 丙\n\n$$\na+b\n$$\n\n$$\na+b\n$$")
	p.waitFor(t, "formulas", func() bool { return len(*typeseted) == 2 })
	p.Advance(time.Second)
	if len(*typeseted) != 2 || (*typeseted)[0] == (*typeseted)[1] {
		t.Errorf("typeset %q", *typeseted)
	}
}

func TestMathFollowsTextColor(t *testing.T) {
	typeseted := fakeTypeset(t)
	p := finished(t, "$$\nxxxxxxxx\n$$")
	p.typeset(t, "xxxxxxxx")
	light := p.inkOf()
	p.SetDark(true)
	p.Advance(time.Second)
	dark := p.inkOf()
	if light.R > 100 || dark.R < 150 || len(*typeseted) != 1 {
		t.Errorf("light %v, dark %v, typeset %q", light, dark, *typeseted)
	}
	p.SetDark(false)
	blue := mount(t, 900, &Options{Color: s.RGB(0, 0, 255)}, func(o *Options) { View("$$\nxxxxxxxx\n$$", o) })
	blue.typeset(t, "xxxxxxxx")
	if ink := blue.inkOf(); ink.B < 200 || ink.R > 60 {
		t.Errorf("colored ink %v", ink)
	}
}

func TestCopyingMathGivesTeX(t *testing.T) {
	fakeTypeset(t)
	p := finished(t, "能量 $E=mc^2$ 守恒")
	p.typeset(t, "E=mc^2")
	r, _ := p.Find("能量 ￼ 守恒")
	p.Drag(ui.Point{X: r.X + 2, Y: r.Y + r.H/2}, ui.Point{X: 880, Y: r.Y + r.H/2})
	p.Key(ui.Cmd, ui.KeyC)
	if got := p.Clipboard(); got != "能量 $E=mc^2$ 守恒" {
		t.Errorf("copied %q", got)
	}
}

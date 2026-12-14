//go:build !js

package markdown

import (
	"image/color"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func fakeTypeset(t *testing.T) *[]string {
	var mu sync.Mutex
	var got []string
	old := startMath
	startMath = func(tex string, display bool) *setting {
		mu.Lock()
		kind := "inline"
		if display {
			kind = "display"
		}
		got = append(got, kind+" "+tex)
		mu.Unlock()
		e := &setting{done: make(chan struct{})}
		go func() {
			svg, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1em" height="1em" viewBox="0 0 1000 1000" fill="currentColor"><rect width="1000" height="1000"/></svg>`))
			e.f, e.err = &formula{svg: svg, w: 1, h: 0.8, d: 0.2}, err
			close(e.done)
		}()
		return e
	}
	formulas.Lock()
	formulas.m = map[mathKey]*setting{}
	formulas.Unlock()
	t.Cleanup(func() { startMath = old })
	return &got
}

func (p *page) typeset(t *testing.T, tex string) {
	t.Helper()
	p.waitFor(t, "typeset "+tex, func() bool { return !p.HasText(tex) })
	p.Advance(time.Second)
}

func (p *page) inkOf() color.RGBA {
	img := p.Image()
	bg, bounds := img.RGBAAt(2, 2), img.Bounds()
	var ink color.RGBA
	far := -1
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if distance := apart(c, bg); distance > far {
				ink, far = c, distance
			}
		}
	}
	return ink
}

func apart(a, b color.RGBA) int {
	d := func(x, y uint8) int { return max(int(x), int(y)) - min(int(x), int(y)) }
	return d(a.R, b.R) + d(a.G, b.G) + d(a.B, b.B)
}

func TestInlineMathReplacesSource(t *testing.T) {
	fakeTypeset(t)
	hold, typesetting := make(chan struct{}), startMath
	startMath = func(tex string, display bool) *setting {
		e := &setting{done: make(chan struct{})}
		go func() {
			<-hold
			result := typesetting(tex, display)
			<-result.done
			e.f, e.err = result.f, result.err
			close(e.done)
		}()
		return e
	}
	t.Cleanup(func() { startMath = typesetting })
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
	hold, typesetting := make(chan struct{}), startMath
	startMath = func(tex string, display bool) *setting {
		e := &setting{done: make(chan struct{})}
		go func() {
			<-hold
			result := typesetting(tex, display)
			<-result.done
			e.f, e.err = result.f, result.err
			close(e.done)
		}()
		return e
	}
	t.Cleanup(func() { startMath = typesetting })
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

func TestMathTypesetOnce(t *testing.T) {
	typeset := fakeTypeset(t)
	p := finished(t, "甲 $a+b$ 乙 $a+b$ 丙\n\n$$\na+b\n$$\n\n$$\na+b\n$$")
	p.waitFor(t, "formulas", func() bool { return len(*typeset) == 2 })
	p.Advance(time.Second)
	if len(*typeset) != 2 || (*typeset)[0] == (*typeset)[1] {
		t.Errorf("typeset %q", *typeset)
	}
}

func TestMathFollowsTextColor(t *testing.T) {
	typeset := fakeTypeset(t)
	p := finished(t, "$$\nxxxxxxxx\n$$")
	p.typeset(t, "xxxxxxxx")
	light := p.inkOf()
	p.SetDark(true)
	p.Advance(time.Second)
	dark := p.inkOf()
	if light.R > 100 || dark.R < 150 || len(*typeset) != 1 {
		t.Errorf("light %v, dark %v, typeset %q", light, dark, *typeset)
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

func (p *page) hasRed(r ui.Rect) bool {
	img := p.Image()
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			c := img.RGBAAt(x, y)
			if c.R > 190 && c.G < 60 && c.B < 60 {
				return true
			}
		}
	}
	return false
}

func TestMathSamplesHaveMetrics(t *testing.T) {
	samples := []string{
		`E=mc^2`, `\frac{a}{b}`, `\sqrt{x}`, `x_i^2`, `\sum_{i=1}^n i`, `\int_0^1 x\,dx`,
		`\begin{matrix}a&b\\c&d\end{matrix}`, `\begin{pmatrix}a&b\\c&d\end{pmatrix}`,
		`\begin{bmatrix}a&b\\c&d\end{bmatrix}`, `\begin{Bmatrix}a&b\\c&d\end{Bmatrix}`,
		`\begin{vmatrix}a&b\\c&d\end{vmatrix}`, `\begin{aligned}x&=y\\y&=z\end{aligned}`,
		`\begin{cases}x&x>0\\-x&x<0\end{cases}`, `\mathbb{R}`, `\binom{n}{k}`,
		`\underbrace{a+b}_{c}`, `\color{red}{x}`, `\operatorname{argmax}_x f(x)`,
		`\lim_{x\to0}\frac{\sin x}{x}`, `\prod_{i=1}^n i`, `\alpha+\beta=\gamma`,
		`\left(\frac{a}{b}\right)`, `\overline{AB}`, `\hat{x}`, `\mathbf{x}`,
		`\text{softmax}(x)`, `\begin{array}{cc}a&b\\c&d\end{array}`,
		`\begin{split} a &= b \\ &= c \end{split}`, `\boxed{x}`, `\sqrt[n]{x}`,
		`\overset{def}{=}`, `\xrightarrow{f}`, `\text{for all }x\in\mathbb{R}`,
	}
	for _, tex := range samples {
		img, err := typeset(tex, true)
		if err != nil {
			t.Errorf("%s: %v", tex, err)
			continue
		}
		if img.w <= 0 || img.h <= 0 || img.d < 0 || img.svg == nil {
			t.Errorf("%s: invalid image metrics %+v", tex, img)
		}
	}
	inline := func(tex string) *formula {
		f, err := typeset(tex, false)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	plain, subscript, fraction := inline("x"), inline("x_i"), inline("\\frac{a}{b}")
	if plain.d > 0.05 || subscript.d < 0.15 || fraction.d < 0.3 || fraction.h <= plain.h {
		t.Errorf("inline metrics: x=%+v x_i=%+v fraction=%+v", plain, subscript, fraction)
	}
}

func TestBrokenMathKeepsRedSource(t *testing.T) {
	for _, tex := range []string{"\\undefinedmacro{x}", "\\frac{1}{"} {
		if _, err := typeset(tex, false); err == nil {
			t.Errorf("%s: expected error", tex)
		}
	}
	p := finished(t, "inline $\\undefinedmacro{x}$ and block\n\n$$\n\\frac{1}{\n$$")
	if p.HasText(`\undefinedmacro{x}`) || !p.HasText(`\frac{1}{`) {
		t.Errorf("texts %q", p.Texts())
	}
	for _, source := range []string{"inline ￼ and block", `\frac{1}{`} {
		r, ok := p.Find(source)
		if !ok || !p.hasRed(r) {
			t.Errorf("source %q was not shown in red", source)
		}
	}
}

func TestGatherEnvironment(t *testing.T) {
	img, err := typeset(`\begin{gather}a=b+c\\d=e+f\end{gather}`, true)
	if err != nil || img.w <= 0 || img.h+img.d < 2 {
		t.Fatalf("gather image %+v, %v", img, err)
	}
}

func TestChineseMathText(t *testing.T) {
	f, err := typeset("L = \\text{损失}(y, \\hat{y})", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.runs) != 1 || f.runs[0].text != "损失" || f.w <= 2 || f.h <= 0 || f.d < 0 {
		t.Errorf("Chinese formula metrics: %+v", f)
	}
	nested, err := typeset(`x_{\text{最大}}`, false)
	if err != nil || len(nested.runs) != 1 || nested.runs[0].text != "最大" || nested.runs[0].scale >= 1 {
		t.Errorf("scripted Chinese formula: %+v, %v", nested, err)
	}
}

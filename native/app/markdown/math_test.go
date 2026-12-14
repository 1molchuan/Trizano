//go:build !js

package markdown

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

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
	if len(f.runs) != 1 || f.runs[0].text != "损失" || f.w <= 2 || f.h < 0.88 || f.d < 0.12 {
		t.Errorf("Chinese formula metrics: %+v", f)
	}
}

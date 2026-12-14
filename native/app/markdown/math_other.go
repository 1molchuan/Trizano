//go:build !js

package markdown

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/polestorm/gomathgo/fonts/stixtwo"
	latex "github.com/polestorm/gomathgo/formula"
	"github.com/polestorm/gomathgo/mathsvg"

	"github.com/1molchuan/trizano/native/app/theme"
)

var mathFont = sync.OnceValues(func() (*mathsvg.Font, error) {
	return mathsvg.ParseFont(stixtwo.Data())
})

func (v *view) formula(tex string, display bool) (*setting, bool) {
	return lookup(tex, display), true
}

func startMath(tex string, display bool) *setting {
	f, err := typeset(tex, display)
	return &setting{f: f, err: err}
}

func typeset(tex string, display bool) (*formula, error) {
	font, err := mathFont()
	if err != nil {
		return nil, fmt.Errorf("数学字体解析失败：%w", err)
	}
	// Gathered has the same centered rows as gather without equation numbers.
	if strings.Contains(tex, "\\begin{gather}") && strings.Contains(tex, "\\end{gather}") {
		tex = strings.ReplaceAll(tex, "\\begin{gather}", "\\begin{gathered}")
		tex = strings.ReplaceAll(tex, "\\end{gather}", "\\end{gathered}")
	}
	f := &formula{}
	img, err := f.layoutMath(tex, font, latex.Options{Display: display})
	if err != nil {
		return nil, fmt.Errorf("公式排版失败：%w", err)
	}
	svg, err := ui.ParseSVG(img.SVG)
	if err != nil {
		return nil, fmt.Errorf("公式 SVG 解析失败：%w", err)
	}
	f.svg = svg
	f.w, f.h, f.d = float32(img.Width), float32(img.Height), float32(img.Depth)
	return f, nil
}

// STIX lacks Han glyphs. Reserve one em per full-width character in MathML
// and use the position and script scale of a marker glyph for system text.
// The pinned renderer preserves mathcolor in fill. Its named TeX colors
// never use #01xxxx, so even reordered or hidden runs keep their identity.
var (
	hanRun     = regexp.MustCompile(`[\p{Han}、。，；：！？（）]+`)
	mathText   = regexp.MustCompile(`<mtext>[^<]*</mtext>`)
	markerPath = regexp.MustCompile(`<path transform="translate\(([-\d.]+) ([-\d.]+)\) scale\(([\d.]+) -[\d.]+\)" fill="(#01[0-9a-f]{4})" d="[^"]*"/>`)
)

func (f *formula) layoutMath(tex string, font *mathsvg.Font, opt latex.Options) (*mathsvg.Image, error) {
	if !hanRun.MatchString(tex) {
		return mathsvg.FromLaTeX(tex, font, opt)
	}
	mml, err := latex.MathML(tex, opt)
	if err != nil {
		return nil, err
	}
	runs := map[string]string{}
	mml = mathText.ReplaceAllFunc(mml, func(token []byte) []byte {
		body := hanRun.ReplaceAllStringFunc(string(token), func(run string) string {
			id := fmt.Sprintf("#01%04x", len(runs))
			runs[id] = run
			// The system font's em straddles the alphabetic baseline.
			return fmt.Sprintf(`</mtext><mpadded width="%dem" height="0.88em" depth="0.12em"><mtext mathcolor="%s">M</mtext></mpadded><mtext>`, utf8.RuneCountInString(run), id)
		})
		return []byte("<mrow>" + body + "</mrow>")
	})
	img, err := mathsvg.FromMathML(mml, font)
	if err != nil {
		return nil, err
	}
	img.SVG = markerPath.ReplaceAllFunc(img.SVG, func(path []byte) []byte {
		m := markerPath.FindSubmatch(path)
		// STIX uses 1000 SVG units per em.
		number := func(i int) float32 {
			value, _ := strconv.ParseFloat(string(m[i]), 32)
			return float32(value)
		}
		f.runs = append(f.runs, mathRun{runs[string(m[4])], number(1) / 1000, number(2) / 1000, number(3)})
		return nil
	})
	return img, nil
}

type formulaText struct{ runs []mathRun }

type mathRun struct {
	text        string
	x, y, scale float32
}

// Icon holds the font atlas lock while drawing the SVG. Shape system
// text separately so it never reacquires that lock inside the mask.
func (f *formula) draw(p *ui.Painter, r ui.Rect, color s.Color) {
	p.Icon(f.svg, r, color)
	em := r.W / f.w
	for _, run := range f.runs {
		l := p.ShapeText(run.text, s.Of(s.Font(theme.Font), s.FontSize(em*run.scale)), 0)
		p.Text(l, r.X+run.x*em, r.Y+(f.h+run.y)*em-l.Lines[0].Baseline, color)
	}
}

func (f *formula) display(k float32, color s.Color) {
	box := s.Of(s.Width(f.w*k), s.Height((f.h+f.d)*k), s.NoShrink(true))
	if len(f.runs) == 0 {
		ui.Icon(f.svg).Style(box, s.TextColor(color))
	} else {
		ui.Box().Style(box).Draw(func(p *ui.Painter, r ui.Rect) { f.draw(p, r, color) })
	}
}

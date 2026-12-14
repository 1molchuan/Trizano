//go:build !js

package markdown

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/polestorm/gomathgo/fonts/stixtwo"
	latex "github.com/polestorm/gomathgo/formula"
	"github.com/polestorm/gomathgo/mathsvg"
)

var mathFont = sync.OnceValue(func() *mathsvg.Font {
	f, err := mathsvg.ParseFont(stixtwo.Data())
	if err != nil {
		panic(err)
	}
	return f
})

var startMath = func(tex string, display bool) *setting {
	f, err := typeset(tex, display)
	e := &setting{done: make(chan struct{}), f: f, err: err}
	close(e.done)
	return e
}

var gatherReplacer = strings.NewReplacer(`\begin{gather}`, `\begin{gathered}`, `\end{gather}`, `\end{gathered}`)

func typeset(tex string, display bool) (*formula, error) {
	font := mathFont()
	// Gathered has the same centered rows as gather without equation numbers.
	tex = gatherReplacer.Replace(tex)
	f := &formula{}
	img, err := f.layoutMath(tex, font, latex.Options{Display: display})
	if err != nil {
		return nil, err
	}
	svg, err := ui.ParseSVG(img.SVG)
	if err != nil {
		return nil, err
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
	hanRun     = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}\p{Hangul}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]+`)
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
			scale := float64(utf8.RuneCountInString(run)) / mathScale
			return fmt.Sprintf(`</mtext><mpadded width="%.8gem" height="%.8gem" depth="%.8gem"><mtext mathcolor="%s">M</mtext></mpadded><mtext>`, scale, 0.88/mathScale, 0.12/mathScale, id)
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

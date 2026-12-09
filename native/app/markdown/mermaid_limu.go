//go:build !js

package markdown

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/firede/limu"
	limud "github.com/firede/limu/diagram"
	"github.com/firede/limu/layout"
	"github.com/firede/limu/style"
	"github.com/firede/limu/svg"
	"github.com/firede/limu/text"

	"github.com/1molchuan/trizano/native/app/theme"
)

// On desktops a diagram is laid out by limu, a library in Go, and written as
// an SVG in the colors of the window's theme: no web view, no child process.
// A browser's diagram is mermaid's (mermaid_js.go), which is why limu stays
// out of the browser build (TestBrowserBuildLeavesLimuOut).

const (
	// maxSource and maxLines are the most a diagram's source may be, as the
	// limits of the diagram renderer of huncrow: the largest a reply holds is
	// a few kilobytes.
	maxSource = 32 << 10
	maxLines  = 1000
	// maxEdges is the most edges limu lays out: one a line, since a line
	// that is `A & B --> C & D` multiplies.
	maxEdges = maxLines
	// parallel is how many layouts are made at once: two, as huncrow's, so
	// that a reply of many diagrams leaves the window's cores to the window.
	parallel = 2
	// fontSize is mermaid's own, the size its diagrams are drawn at.
	fontSize = 16
	// shownMax is the most a diagram is wide or high in DIPs, a little less
	// than the zoom's dialog holds (1400 less its padding). MyGo draws an
	// SVG as a picture of the size it is shown at, in device pixels, and
	// none past 4096 of either side, so a larger one (two thousand nodes in
	// a chain) would show nothing; at 3x, the largest scale of a display,
	// this is 4095 pixels, and at 2x a picture of 30 megabytes at most.
	shownMax = 1365
	// shownMin is the least of its size a diagram is shown at: a tenth of
	// one is no longer to be read, and the diagram that would come to less
	// (a chain of nine hundred nodes, a hundred wide and eighty thousand high)
	// is told as too large.
	shownMin = 0.1
)

// layoutFor is how long a layout is waited for: three seconds, as huncrow's,
// where a diagram of the largest source takes some forty milliseconds. A
// variable for the tests.
var layoutFor = 3 * time.Second

// slots are the layouts running; a layout whose time is up gives its slot
// back at once, though limu, which cannot be asked to stop, finishes it in
// the background, its result unread.
var slots = make(chan struct{}, parallel)

// render lays out a diagram with limu and writes it as an SVG in the colors
// of l, no larger than shownMax.
var render = func(code string, l mermaidLook) (string, error) {
	if len(code) > maxSource || strings.Count(code, "\n")+1 > maxLines {
		return "", fmt.Errorf("源码超过 %d KB 或 %d 行，不排版", maxSource>>10, maxLines)
	}
	slots <- struct{}{}
	defer func() { <-slots }()
	type result struct {
		svg string
		err error
	}
	done := make(chan result, 1)
	go func() {
		// The source is an agent's and the layout a library's: a diagram
		// it panics on fails as one it cannot read, not the window with it.
		defer func() {
			if p := recover(); p != nil {
				done <- result{err: fmt.Errorf("排版出错：%v", p)}
			}
		}()
		svg, err := laidOut(code, l)
		done <- result{svg, err}
	}()
	select {
	case r := <-done:
		return r.svg, r.err
	case <-time.After(layoutFor):
		return "", fmt.Errorf("排版超过 %d 秒，图表太复杂", layoutFor/time.Second)
	}
}

// laidOut is the SVG of a diagram: a variable for the tests, which make it
// outlast the wait.
var laidOut = func(code string, l mermaidLook) (string, error) {
	d, err := limu.Parse(code, limud.Options{MaxEdges: maxEdges})
	if err != nil {
		return "", located(err)
	}
	// No links and no images: the diagram is shown as a picture, in which
	// neither a link opens nor MyGo draws an image.
	sc, err := d.Layout(&layout.Options{Measurer: measurer{}, FontSize: fontSize, NoLinks: true, NoImages: true})
	if err != nil {
		return "", located(err)
	}
	doc := svg.Render(sc, &svg.Options{Look: style.Look{Theme: limuTheme(l)}, Literal: true, FontFamily: theme.Font, MonoFamily: theme.Font})
	k := min(1, shownMax/sc.Width, shownMax/sc.Height)
	if k < shownMin {
		return "", fmt.Errorf("图表太大（%.0f × %.0f），无法显示", sc.Width, sc.Height)
	}
	if k < 1 {
		doc = shrunk(doc, sc.Width*k, sc.Height*k)
	}
	return doc, nil
}

// located puts where in the source limu found fault before its message,
// which tells the line and shows the place in the snippet.
func located(err error) error {
	var e *limud.Error
	if errors.As(err, &e) && e.Line > 0 {
		return fmt.Errorf("第 %d 行第 %d 列：%s", e.Line, e.Column, e.Message)
	}
	return err
}

// viewSize is the width and height an SVG of limu says it has beside its view
// box, the first the document has.
var viewSize = regexp.MustCompile(`(viewBox="0 0 [^ "]+ [^ "]+") width="[^"]*" height="[^"]*"`)

// shrunk is doc shown w by h: its view box stays, so that it is drawn
// smaller whole.
func shrunk(doc string, w, h float64) string {
	i := viewSize.FindStringSubmatchIndex(doc)
	return doc[:i[0]] + doc[i[2]:i[3]] + ` width="` + strconv.FormatFloat(w, 'f', 2, 64) + `" height="` + strconv.FormatFloat(h, 'f', 2, 64) + `"` + doc[i[1]:]
}

// limuTheme is limu's theme in the colors of a look.
func limuTheme(l mermaidLook) *style.Theme {
	c := func(c s.Color) style.Color { return style.Color{R: c.R, G: c.G, B: c.B, A: c.A} }
	th := style.Default()
	th.Bg, th.Fg, th.Muted, th.Line = c(l.bg), c(l.fg), c(l.muted), c(l.line)
	th.Surface, th.SurfaceAlt, th.Border = c(l.surface), c(l.surfaceAlt), c(l.border)
	th.Accent, th.Critical = c(l.accent), c(l.critical)
	for i, x := range l.series {
		th.Series[i] = c(x)
	}
	return th
}

// measurer measures diagram text as MyGo draws it, in the font of all
// text: its width in the font's faces, Chinese and monospace as well.
type measurer struct{}

func (measurer) Width(s string, size float64, face text.Face) float64 {
	f := ui.Font{Family: theme.Font, Size: float32(size), Italic: face&text.Italic != 0}
	if face&text.Bold != 0 {
		f.Weight = 700
	}
	var w float32
	for _, g := range ui.Shape(s, f) {
		w += g.Advance
	}
	return float64(w)
}

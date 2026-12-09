// Package icon has the icons of the web client: lucide's (ISC License, see
// LICENSE-lucide), drawn in the color of the text, the two the composer
// draws itself, Trizano's logo, and the agents' marks in their own colors
// (brand/SOURCES).
package icon

import (
	"bytes"
	"embed"
	"hash/fnv"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

//go:embed logo.svg lucide/*.svg web/*.svg brand/*.svg brand/antigravity.png
var files embed.FS

func svg(path string) *ui.SVG {
	data, _ := files.ReadFile(path)
	return ui.MustParseSVG(data)
}

func lucide(name string) *ui.SVG { return svg("lucide/" + name + ".svg") }

// SubagentDone is the triangle a link to a subagent shows once it ended
// (web/src/components/SubagentMarks.tsx).
var SubagentDone = svg("web/subagent-done.svg")

// ZapFill is lucide's zap filled (fill-current), as Fast shows; CheckMark
// the tick of a check box the web draws (PendingPromptPanel's Mark).
var (
	ZapFill   = svg("web/zap-fill.svg")
	CheckMark = svg("web/check-mark.svg")
)

// The send button's arrow and the stop button's square, which
// web/src/components/session/composer/SendButton.tsx draws.
var (
	Send = svg("web/arrow-up.svg")
	Stop = svg("web/stop.svg")
)

// Logo is Trizano's mark, the web client's favicon.svg, in its own colors:
// show it with ui.Image.
var Logo = svg("logo.svg")

// Of shows an icon size DIPs square, in the color of the text.
func Of(icon *ui.SVG, size float32) ui.Element {
	return ui.Icon(icon).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

// spinTime is a turn of a spinner: Tailwind's animate-spin.
const spinTime = time.Second

// Spinning is an icon turning, size DIPs square (animate-spin).
func Spinning(icon *ui.SVG, size float32) ui.Element {
	turn := theme.Loop(nil, 0, func(d time.Duration) (float32, time.Duration) {
		return 360 * float32(d%spinTime) / float32(spinTime), 0
	})
	return Of(icon, size).Style(ui.LivePose(ui.AnimatedPose{Rotate: turn}))
}

// Spinner is the web's: Loader2 turning, size DIPs square, named label for
// assistive technology.
func Spinner(size float32, label string) ui.Element {
	return Spinning(LoaderCircle, size).Label(label)
}

// subagentDots are where the six dots of SubagentSpinner are, in its box of
// 12; each pulses (animate-pulse, 2 s) 200 ms after the one before.
var subagentDots = [6][2]float32{{4, 2.5}, {8, 2.5}, {8, 6}, {8, 9.5}, {4, 9.5}, {4, 6}}

const subagentPulse, subagentStep = 2 * time.Second, 200 * time.Millisecond

// PaintSubagentSpinner draws the six dots of a subagent running into box, as
// SubagentSpinner shows them, where only a painter reaches, as in a line of
// text: while moving, as the window's looping animations do (theme.Looping),
// it repaints at their next tick, and else its dots rest whole.
func PaintSubagentSpinner(p *ui.Painter, box ui.Rect, color s.Color, moving bool) {
	now := p.Now()
	for i, d := range subagentDots {
		a := float32(1)
		if moving {
			phase := float64(now.Add(-time.Duration(i)*subagentStep).UnixNano()%int64(subagentPulse)) / float64(subagentPulse)
			// Opacity 1, 0.5 halfway, 1 again.
			a = float32(1 - 0.5*(1-math.Abs(2*phase-1)))
		}
		const r = 1.05
		p.Fill(ui.Rect{X: box.X + d[0] - r, Y: box.Y + d[1] - r, W: 2 * r, H: 2 * r}, color.Alpha(a), r)
	}
	if moving {
		p.RepaintAfter(theme.NextTick(now).Sub(now))
	}
}

// SubagentSpinner is the six dots of a subagent running
// (web/src/components/SubagentMarks.tsx), size DIPs square, in color.
func SubagentSpinner(size float32, color s.Color) ui.Element {
	return ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Role(ui.RoleStatus).Label("子代理运行中").Children(func() {
		k := size / 12
		for i, d := range subagentDots {
			beat := theme.Loop(nil, 1, theme.Wave(subagentPulse, 0.5, time.Duration(i)*subagentStep))
			ui.Box().Style(s.Position(s.Absolute), s.Left((d[0]-1.05)*k), s.Top((d[1]-1.05)*k), s.Width(2.1*k), s.Height(2.1*k), s.Radius(1.05*k),
				s.Background(color), ui.LiveOpacity(beat))
		}
	})
}

// marks are the agents' marks, by agent id, but Antigravity's, a bitmap.
var marks = func() map[string]*ui.SVG {
	m := map[string]*ui.SVG{}
	for _, a := range []string{"claude", "codex", "opencode", "copilot", "kimi", "grok", "pi", "omp", "hermes", "zcode"} {
		m[a] = svg("brand/" + a + ".svg")
	}
	return m
}()

var antigravity = func() *ui.Bitmap {
	data, _ := files.ReadFile("brand/antigravity.png")
	bm, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return bm
}()

// badges are the faces of the letter that stands for an agent without a
// mark, as AgentIcon.tsx and the Android app pick them.
var badges = []s.Color{
	s.Hex("#2563EB"), s.Hex("#7C3AED"), s.Hex("#0F766E"), s.Hex("#B45309"),
	s.Hex("#DC2626"), s.Hex("#047857"), s.Hex("#DB2777"), s.Hex("#4F46E5"),
}

// clay is the discussion mark's color: --clay.
var clay = s.LightDark(s.Hex("#3b82f6"), s.Hex("#5b8ef4"))

// tinted are the marks that say currentColor, which a painter draws in
// the color given, as the text's is to an element.
var tinted = func() map[string]bool {
	m := map[string]bool{}
	for a := range marks {
		data, _ := files.ReadFile("brand/" + a + ".svg")
		m[a] = bytes.Contains(data, []byte("currentColor"))
	}
	return m
}()

// PaintAgent paints the mark of an agent in r as Agent shows it, in text
// of color current, for what draws itself, as the composer's chips. A mark
// that says currentColor is drawn in that color alone.
func PaintAgent(p *ui.Painter, agent string, r ui.Rect, current s.Color) {
	if mark, ok := marks[agent]; ok && tinted[agent] {
		p.Icon(mark, r, current)
		return
	} else if ok {
		p.Image(mark, r, ui.Contain)
		return
	}
	switch agent {
	case "antigravity":
		p.Image(antigravity, r, ui.Contain)
		return
	case "discussion":
		p.Icon(MessagesSquare, r, clay)
		return
	}
	h := fnv.New32a()
	h.Write([]byte(agent))
	p.Fill(r, badges[h.Sum32()%uint32(len(badges))], r.W/4)
	l := p.ShapeText(string([]rune(strings.ToUpper(agent))[:1]), s.Of(s.FontSize(r.W*13.5/24), s.FontWeight(s.Semibold)), 0)
	p.Text(l, r.X+(r.W-l.Width)/2, r.Y+(r.H-l.Height)/2, theme.White)
}

// Agent shows the mark of an agent, size DIPs square: its own colors, the
// text's where it has none, or a letter on a color for an agent without one.
func Agent(agent string, size float32) ui.Element {
	box := s.Of(s.Width(size), s.Height(size), s.NoShrink(true))
	if mark, ok := marks[agent]; ok {
		return ui.Image(mark).Style(box)
	}
	switch agent {
	case "antigravity":
		return ui.Image(antigravity).Style(box)
	case "discussion":
		return Of(MessagesSquare, size).Style(s.TextColor(clay))
	}
	h := fnv.New32a()
	h.Write([]byte(agent))
	letter := string([]rune(strings.ToUpper(agent))[:1])
	return ui.Box().Style(box, s.Radius(size/4), s.Background(badges[h.Sum32()%uint32(len(badges))]), s.Align(s.Center), s.Justify(s.Center)).
		Children(func() {
			ui.Text(letter).Style(s.FontSize(size*13.5/24), s.FontWeight(s.Semibold), s.TextColor(theme.White), s.FixedLineHeight(size))
		})
}

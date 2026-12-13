package machines

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
)

// The telemetry charts (TelemetryCharts.tsx): a usage bar, and a line or
// an area of the samples, drawn by hand as the web's SVG is.

// toneOf is the fill of a usage: green, amber from 75%, red from 90%.
func toneOf(pct float64) s.Color {
	switch {
	case pct >= 90:
		return s.Palette.Danger
	case pct >= 75:
		return s.Palette.Warning
	}
	return theme.ChartUsage
}

// barMove is the bar's transition-[width] duration-300.
var barMove = ui.Animate(&ui.Transition{Width: true, Animation: ui.Animation{Duration: 300 * time.Millisecond}})

var (
	// A bar: h-1.5 rounded-full on --accent, its fill rounded-full.
	track = s.Of(s.Height(6), s.Radius(999), s.Overflow(s.Clip), s.Background(s.Palette.SurfaceHover), s.Align(s.Start))
	fill  = s.Of(s.Height(s.Fill), s.Radius(999), barMove)
)

// usageBar is a bar of pct percent, 2% at least when there is any, in its
// tone.
func usageBar(pct func() float64) ui.Element {
	return ui.Column().Style(track).Children(func() {
		ui.Box().Style(fill, s.Width(func() s.Length {
			p := min(100, max(0, pct()))
			if p > 0 {
				p = max(2, p)
			}
			return s.Percent(float32(p))
		}), s.Background(func() s.Color { return toneOf(pct()) }))
	})
}

const (
	// sparkPad is the room above and below the line (padY).
	sparkPad = 4
	// sparkLine is the line's width, which does not scale.
	sparkLine = 1.75
)

// sparkChart is a line, or with area its area too, of values against top,
// height high, as wide as its parent: the newest value at the right edge.
func sparkChart(values func() []float64, top func() float64, color s.Color, height float32, area bool, label string) {
	var el ui.Element
	ui.Box().Ref(&el).Label(label).Style(s.Height(height), s.Width(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X, r.Y+r.H-1, r.X+r.W, r.Y+r.H-1, 1, s.Palette.Border)
		vs, t := values(), max(top(), 1e-6)
		if len(vs) == 0 {
			return
		}
		y := func(v float64) float32 { return r.Y + sparkPad + (r.H-2*sparkPad)*float32(1-min(1, max(0, v/t))) }
		var pts [][2]float32
		if len(vs) == 1 {
			pts = [][2]float32{{r.X, y(vs[0])}, {r.X + r.W, y(vs[0])}}
		} else {
			step := r.W / float32(len(vs)-1)
			for i, v := range vs {
				pts = append(pts, [2]float32{r.X + float32(i)*step, y(v)})
			}
		}
		var line, fillPath ui.Path
		fillPath.MoveTo(r.X, r.Y+r.H)
		for i, pt := range pts {
			if i == 0 {
				line.MoveTo(pt[0], pt[1])
			} else {
				line.LineTo(pt[0], pt[1])
			}
			fillPath.LineTo(pt[0], pt[1])
		}
		fillPath.LineTo(r.X+r.W, r.Y+r.H).Close()
		from := float32(0.16)
		if area {
			from = 0.34
		}
		p.FillPathGradient(&fillPath, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: color.Alpha(from), At: 0}, {Color: color.Alpha(0.02), At: 1}}})
		p.StrokePath(&line, sparkLine, color)
	})
	ui.Effect(func() {
		values()
		top()
		el.Repaint()
	})
}

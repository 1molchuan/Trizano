package markdown

import (
	"context"
	"crypto/sha256"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Diagrams. Mermaid turns a block's source into an SVG, which MyGo draws
// (its labels as SVG text: MyGo draws no foreignObject): in browsers the
// page's mermaid, loaded as the first diagram asks for it (mermaid_js.go),
// on desktops limu, laid out and written in the colors of the window's
// theme in this process (mermaid_limu.go), so that no web view is made for
// it.

// mermaidLook is what a diagram is drawn in: the window's theme, its colors
// resolved, so that the diagram of a source is made again when the theme
// changes, in dark or in another palette.
type mermaidLook struct {
	dark bool
	// The colors of limu's theme, as mermaid_limu.go maps them.
	bg, fg, muted, line, surface, surfaceAlt, border, accent, critical s.Color
	series                                                             [8]s.Color
}

// lookOf is the look of a window's theme: the web diagram's box is card/50
// over the background, its shapes the secondary face, its series the
// palette's accent and status colors. limu mixes its colors and lays them
// over each other, so each is made opaque over the box, as the palette's
// translucent ones (borders, the dark theme's faces) show over it.
func lookOf(th *ui.Theme) mermaidLook {
	bg := th.Resolve(theme.Card.Alpha(0.5)).Over(th.Resolve(s.Palette.Background))
	c := func(x s.Color) s.Color { return th.Resolve(x).Over(bg) }
	return mermaidLook{
		dark:       th.Dark,
		bg:         bg,
		fg:         c(s.Palette.Text),
		muted:      c(s.Palette.TextMuted),
		line:       c(s.Palette.TextMuted),
		surface:    c(s.Palette.Surface),
		surfaceAlt: c(s.Palette.SurfaceHover),
		border:     c(s.Palette.BorderStrong),
		accent:     c(s.Palette.Accent),
		critical:   c(s.Palette.Danger),
		series: [8]s.Color{c(s.Palette.Accent), c(s.Palette.Success), c(s.Palette.Warning), c(s.Palette.Danger),
			c(theme.Info), c(theme.ChartNetUp), c(theme.ChartNetDown), c(theme.ClayEmphasized)},
	}
}

// diagram is a diagram rendered, or being rendered.
type diagram struct {
	done chan struct{}
	svg  *ui.SVG
	err  error
}

// drawn is what a diagram is told by: its source's hash, and the look it
// is drawn in.
type drawn struct {
	look mermaidLook
	code [32]byte
}

// keptDiagrams is how many diagrams stay rendered: each look of a source is
// one, so a change of theme renders the diagrams in view again.
const keptDiagrams = 64

// diagrams are the diagrams by their source and look, which a diagram shown
// twice shares, even while it renders.
var diagrams = struct {
	sync.Mutex
	m map[drawn]*diagram
}{m: map[drawn]*diagram{}}

// draw returns the diagram of code in a look, rendering it once for every
// view showing it, and failing it once: a row of a list made again would
// render it again.
func draw(ctx context.Context, code string, l mermaidLook) (*ui.SVG, error) {
	key := drawn{l, sha256.Sum256([]byte(code))}
	diagrams.Lock()
	d, ok := diagrams.m[key]
	if !ok {
		// Past what is kept, any of the others goes: a view that shows it
		// holds it, and one that asks again has it rendered again.
		for old := range diagrams.m {
			if len(diagrams.m) < keptDiagrams {
				break
			}
			delete(diagrams.m, old)
		}
		d = &diagram{done: make(chan struct{})}
		diagrams.m[key] = d
		go func() {
			text, err := render(code, l)
			if err == nil {
				d.svg, err = ui.ParseSVG([]byte(text))
			}
			d.err = err
			close(d.done)
		}()
	}
	diagrams.Unlock()
	select {
	case <-d.done:
		return d.svg, d.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

var (
	// The diagram: centered on card/50, p-4, as wide as the block at most.
	diagramBox = s.Of(s.Align(s.Center), s.Padding(16), s.Background(theme.Card.Alpha(0.5)))
	// The source under its head, as the block's pre: pt-0 px-3.5 pb-3.
	failed = s.Of(s.Padding(0, 14, 12, 14), theme.TextXS, s.TextColor(theme.DestructiveForeground))
	// The zoom: a dialog of p-4 up to min(94vw, 1400px), the diagram in
	// up to 82vh.
	zoomPanel = s.Of(s.Padding(16), s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG)
)

// zoomWide is the most the zoomed diagram's dialog is wide.
const zoomWide = 1400

// key is what a diagram shows: the block's source in a look, while its
// fence is closed.
type key struct {
	code string
	look mermaidLook
	open bool
}

// mermaid makes a block of mermaid as MermaidBlock does: its source until
// the fence closes, then its diagram, the source again on the toggle's
// word or as rendering fails, with what failed.
func (v *view) mermaid(b *markdown.CodeBlockView) {
	c := ui.Current()
	source := ui.NewSignal(false)
	zoomed := ui.NewSignal(false)
	svg := ui.NewSignalFunc[*ui.SVG](nil, nil)
	failure := ui.NewSignal("")
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	ui.Watch(func() key { return key{b.Code(), lookOf(c.Theme()), b.Open()} }, func(k, _ key) {
		cancel()
		if k.open {
			return
		}
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		go func() {
			got, err := draw(ctx, k.code, k.look)
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					failure.Set(err.Error())
					return
				}
				svg.Set(got)
				failure.Set("")
			})
		}()
	})
	showsSource := func() bool { return source.Get() || b.Open() || failure.Get() != "" || svg.Get() == nil }
	ui.Column().Style(codeBox).Role(ui.RoleGroup).Label("代码 mermaid").Children(func() {
		ui.Row().Style(codeHead).Children(func() {
			ui.Text("mermaid").Style(codeLang).Unselectable()
			ui.Row().Style(actions).Children(func() {
				ui.ButtonBase().Style(wordButton).
					Label(func() string {
						if source.Get() {
							return "查看图表"
						}
						return "查看源码"
					}).
					OnClick(func() { source.Set(!source.Peek()) }).
					Children(func() {
						ui.Show(source, func() {
							icon.Of(icon.Eye, headIcon)
							ui.Text("预览").Unselectable()
						}, func() {
							icon.Of(icon.Code, headIcon)
							ui.Text("源码").Unselectable()
						})
					})
				ui.Show(func() bool { return svg.Get() != nil && !source.Get() }, func() {
					button(icon.Maximize2, "").Label("放大查看").OnClick(func() { zoomed.Set(true) })
				})
				copyButton(func() string { return codeText(b) })
			})
		})
		ui.Show(showsSource, func() {
			b.Body()
			ui.Show(func() bool { return failure.Get() != "" && !b.Open() }, func() {
				ui.Text(func() string { return "Mermaid 渲染失败：" + failure.Get() }).Style(failed)
			})
		}, func() {
			ui.Column().Style(diagramBox).Children(func() { diagramImage(svg.Get) })
		})
	})
	ui.Show(func() bool { return zoomed.Get() && svg.Get() != nil }, func() {
		modal(func() { zoomed.Set(false) }, func() {
			ui.Column().Style(zoomPanel, s.MaxWidth(func() float32 { return min(c.Size().Get().Width*0.94, zoomWide) })).Label("Mermaid 图表").OnClick(func() {}).Children(func() {
				ui.Column().Style(s.Overflow(s.ScrollBoth), s.MaxHeight(func() float32 { return c.Size().Get().Height * 0.82 })).Children(func() { diagramImage(svg.Get) })
			})
		})
	})
}

// diagramImage shows a diagram at its size, narrowed to the room it has,
// keeping its shape (k2: max-width 100% with the SVG's aspect ratio).
func diagramImage(svg func() *ui.SVG) {
	ui.Image(func() ui.ImageSource { return svg() }).Fit(ui.Contain).Label("图表图像").Style(s.MaxWidth(s.Percent(100)), s.Height(s.Auto), s.Dynamic(func() s.Attr {
		w, h := svg().Size()
		return s.Of(s.Width(w), s.AspectRatio(w/h))
	}))
}

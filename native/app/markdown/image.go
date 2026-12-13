package markdown

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	pic "github.com/1molchuan/trizano/native/app/picture"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
)

// Preview is what a Lightbox shows (ImageLightboxTarget).
type Preview struct {
	// Src is the image's address: a data: URL, a file of a node's
	// ("/nodes/…", loaded through the hub with the device's ticket) or a
	// page of the web. Image is the image itself where it is at hand
	// already, which is then not loaded.
	Src   string
	Image *pic.Picture
	// Title names it, and Subtitle says more under it: its path, its size.
	Title, Subtitle string
	// Download is the address it downloads from, "" for nowhere.
	Download string
	// OpenInFiles opens it in the files pane, nil for not.
	OpenInFiles func()
}

// Lightbox shows an image large, in a dialog that zooms it (ImageLightbox).
type Lightbox struct {
	c       *ui.Context
	act     state.Actions
	preview *ui.Signal[*Preview]
	side    *settings.Setting[settings.ImageSide]
}

// NewLightbox makes the lightbox of the view being made, closed. The images
// of nodes load through act's hub.
func NewLightbox(act state.Actions) *Lightbox {
	l := &Lightbox{c: ui.Current(), act: act, preview: ui.NewSignal[*Preview](nil), side: settings.Use().IDEPreviewImageSide}
	l.mount()
	return l
}

// Show opens the lightbox on p.
func (l *Lightbox) Show(p *Preview) { l.preview.Set(p) }

// open previews the image at path p, which loads from src.
func (v *view) open(p, src string, files bool, line int) {
	t := &Preview{Src: src, Title: baseName(p), Subtitle: p, Download: v.o.Media(p, true)}
	if files {
		t.OpenInFiles = func() { v.o.OpenFile(p, line) }
	}
	v.box.Show(t)
}

// picture is an image of the text: its address and description.
type picture struct{ dest, alt string }

// block makes a paragraph of images alone, which open in the lightbox as
// they are clicked; MyGo shows the others.
func (v *view) block(d *parser.Document, i int) bool {
	if d.Block(i).Kind != parser.Paragraph {
		return false
	}
	in := d.Inlines(i)
	var pics []picture
	for k := 0; k < len(in); k = in[k].Next {
		switch n := &in[k]; n.Kind {
		case parser.Image:
			if n.Pending {
				return false
			}
			pics = append(pics, picture{n.Dest, parser.PlainText(in[k+1 : n.Next])})
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(n.Text) != "" {
				return false
			}
		default:
			return false
		}
	}
	if len(pics) == 0 {
		return false
	}
	// Side by side, as images in a line of text.
	ui.Row().Style(s.Wrap(true), s.Gap(4), s.Align(s.End)).Children(func() {
		for _, p := range pics {
			v.picture(p)
		}
	})
	return true
}

var (
	// An image of the text: my-2, rounded-lg, a border of border/70 on
	// card/40, at most 380 high; hover:opacity-95.
	pictureBox = s.Of(s.Margin(8, 0), s.MaxWidth(s.Percent(100)), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)),
		s.Background(theme.Card.Alpha(0.4)), s.Overflow(s.Clip), s.Cursor(s.CursorZoomIn), s.Hover(s.Opacity(0.95)))
	fill   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	broken = s.Of(s.Margin(8, 0), s.Padding(4, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.TextXS, s.TextColor(s.Palette.TextMuted))
)

// pictureHigh is the most an image of the text is high: max-h-[380px].
const pictureHigh = 380

// picture makes an image of the text (MarkdownImage): one the text names
// by path loads from where Media says.
func (v *view) picture(p picture) {
	src, dl := p.dest, p.dest
	path, line, local := parseLocal(p.dest)
	if local && v.o.Media != nil {
		if r := v.o.Media(path, false); r != "" {
			src, dl = r, v.o.Media(path, true)
		}
	}
	// A link never loads an SVG of data (markdownUrlTransform).
	if src == "" || strings.HasPrefix(strings.ToLower(src), "data:image/svg") {
		return
	}
	title := p.alt
	if title == "" {
		title = baseName(src)
		if local {
			title = baseName(path)
		}
	}
	t := &Preview{Src: src, Title: title, Download: dl}
	if local {
		t.Subtitle = path
		if v.o.OpenFile != nil && strings.Contains(src, "/raw?") {
			t.OpenInFiles = func() { v.o.OpenFile(path, line) }
		}
	}
	ui.Errored(func(error, func()) {
		// The web's broken image, which still opens the lightbox.
		ui.Text(p.alt).Style(broken).Tooltip("点击放大预览").OnClick(func() { v.box.Show(t) })
	}, func() {
		side := int(v.box.side.Peek())
		img := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (ui.ImageSource, error) {
			p, err := v.box.cached(ctx, src, side)
			if err != nil {
				return nil, err
			}
			return p.Source, nil
		})
		ui.Box().Style(pictureBox, s.Dynamic(func() s.Attr {
			w, h := imageSize(img.Get())
			// As wide as it is, narrowed to the text and to 380 high,
			// keeping its shape.
			return s.Of(s.Width(min(w, pictureHigh*w/h)+2), s.AspectRatio(w/h))
		})).Label(p.alt).Tooltip("点击放大预览").OnClick(func() { v.box.Show(t) }).Children(func() {
			ui.Image(img).Fit(ui.Contain).Style(fill)
		})
	})
}

// imageSize is the size of a picture.
func imageSize(src ui.ImageSource) (w, h float32) {
	if b, ok := src.(*ui.Bitmap); ok {
		iw, ih := b.Size()
		return float32(iw), float32(ih)
	}
	return src.(*ui.SVG).Size()
}

// loaded are the images loaded, and loading, by address and by the limit of
// their sides, which views of them share: a row of a list made again does not
// load them again.
var loaded sync.Map // loadedKey → *loading

type loadedKey struct {
	src  string
	side int
}

type loading struct {
	done chan struct{}
	img  *pic.Picture
	err  error
}

// cached loads the image at src once for the program, unless that failed.
func (l *Lightbox) cached(ctx context.Context, src string, side int) (*pic.Picture, error) {
	key := loadedKey{src, side}
	got, had := loaded.LoadOrStore(key, &loading{done: make(chan struct{})})
	ld := got.(*loading)
	if !had {
		go func() {
			ld.img, ld.err = l.load(context.Background(), src, side)
			if ld.err != nil {
				loaded.Delete(key)
			}
			close(ld.done)
		}()
	}
	select {
	case <-ld.done:
		return ld.img, ld.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// load loads and decodes the image at src, shrunk to side on its longest side
// (0: as it is). Whoever else loads it as it loads shares that (pic.Load).
func (l *Lightbox) load(ctx context.Context, src string, side int) (*pic.Picture, error) {
	return pic.Load(ctx, l.c, src, side, func(ctx context.Context) ([]byte, error) { return fetch(ctx, l.act, src) })
}

// fetch reads what src addresses: a data: URL's bytes, a node's file through
// the hub with the device's ticket, or a page of the web.
func fetch(ctx context.Context, act state.Actions, src string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(src, "data:"); ok {
		_, b64, _ := strings.Cut(rest, ",")
		return base64.StdEncoding.DecodeString(b64)
	}
	doer, u := client.Plain, src
	if strings.HasPrefix(src, "/nodes/") {
		hub := act.Hub()
		doer, u = hub.HTTP, hub.URL+src
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := doer.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s：%s", src, res.Status)
	}
	return io.ReadAll(res.Body)
}

// retryURL is the address a retry loads: a query defeats caches, but for
// data: and blob: URLs, which have none.
func retryURL(src string, attempt int) string {
	lower := strings.ToLower(src)
	if attempt == 0 || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "blob:") {
		return src
	}
	sep := "?"
	if strings.Contains(src, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%s_r=%d", src, sep, attempt)
}

// The zoom of the lightbox: from a quarter to four times the size the image
// fits at, in quarters; 1 is fitted, which a click toggles with 2.
const (
	zoomMin, zoomMax, zoomStep = 0.25, 4.0, 0.25
	// sm is Tailwind's breakpoint, under which the buttons lose their words.
	sm = 640
)

var (
	// The dialog: bg-white/48 (bg-black/28 dark) behind; w-[min(94vw,1200px)]
	// rounded-2xl, the popover's face, overflow-hidden.
	backdrop = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.DialogScrim), s.Align(s.Center), s.Padding(16))
	panel    = s.Of(s.MaxWidth(1200), s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	// The head: border-b of the divider on card/90, px-4 py-2.5, gap-3.
	boxHead  = s.Of(s.Gap(12), s.Padding(10, 16), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(theme.Card.Alpha(0.9)))
	boxTitle = s.Of(theme.TextSM, s.FontWeight(s.Medium), s.SingleLine(true))
	boxSub   = s.Of(s.Gap(8), theme.Text2XS, s.TextColor(s.Palette.TextMuted), s.Align(s.Center), s.MinWidth(0))
	oneLine  = s.Of(s.SingleLine(true), s.MinWidth(0))
	// Its buttons: h-7, rounded-md, muted, the foreground on the accent
	// under the pointer; size-7 of an icon alone; disabled at 40%.
	boxButton = s.Of(s.Height(28), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.4), s.Cursor(s.CursorNotAllowed)))
	boxIcon    = s.Of(boxButton, s.Width(28))
	boxPercent = s.Of(boxButton, s.MinWidth(44), s.Padding(0, 6), theme.Text2XS)
	boxWord    = s.Of(boxButton, s.Padding(0, 8), theme.TextXS)
	// The viewport: max-h-[82vh] min-h-[260px], bg-neutral-950/90, p-4,
	// the image centered until zoomed, which scrolls it.
	viewport = s.Of(s.MinHeight(260), s.Padding(16), s.Background(s.RGBA(10, 10, 10, 0.9)))
	fitView  = s.Of(s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip))
	zoomView = s.Of(s.Align(s.Start), s.Justify(s.Start), s.Overflow(s.ScrollBoth))
	waitText = s.Of(s.Gap(8), s.Align(s.Center), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	failBox  = s.Of(s.MaxWidth(448), s.Gap(12), s.Padding(32, 16), s.Align(s.Center))
	failPath = s.Of(theme.Text2XS, s.TextColor(s.Palette.TextMuted), s.BreakAll(true), s.TextAlign(s.Center))
	retry    = s.Of(s.Height(32), s.Gap(6), s.Padding(0, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card),
		theme.TextXS, s.TextColor(s.Palette.Text), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	shown = s.Of(s.Radius(theme.RadiusMD), s.Shadow(s.BoxShadow{Y: 4, Blur: 6, Spread: -1, Color: s.RGBA(0, 0, 0, 0.1)}, s.BoxShadow{Y: 2, Blur: 4, Spread: -2, Color: s.RGBA(0, 0, 0, 0.1)}))
)

// shot is what the lightbox loaded: the image, or why it did not.
type shot struct {
	img *pic.Picture
	err error
}

// mount makes the dialog, which shows while there is an image to preview.
// Escape, the close button and a click beside it close it.
func (l *Lightbox) mount() {
	c := l.c
	ui.DynamicOn(l.preview.Get, func(t *Preview) {
		if t == nil {
			return
		}
		close := func() { l.preview.Set(nil) }
		size := c.Size()
		attempt := ui.NewSignal(0)
		got := ui.NewSignalFunc[*shot](nil, nil)
		zoom := ui.NewSignal(1.0)
		var fitWidth float32
		var img ui.Element
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		ui.Watch(attempt.Get, func(n, _ int) {
			if t.Image != nil {
				got.Set(&shot{img: t.Image})
				return
			}
			got.Set(nil)
			// What is set when it opens, which an image opened later is shrunk to.
			side := int(l.side.Peek())
			go func() {
				var sh shot
				if n == 0 {
					sh.img, sh.err = l.cached(ctx, t.Src, side)
				} else {
					sh.img, sh.err = l.load(ctx, retryURL(t.Src, n), side)
				}
				c.Post(func() {
					if ctx.Err() == nil && attempt.Peek() == n {
						got.Set(&sh)
					}
				})
			}()
		})
		ok := func() bool { sh := got.Get(); return sh != nil && sh.err == nil }
		fitted := func(z float64) bool { return math.Abs(z-1) < 0.01 }
		zoomTo := func(next func(float64) float64) {
			if fitted(zoom.Peek()) {
				fitWidth = img.Bounds().W
			}
			zoom.Set(next(zoom.Peek()))
		}
		toggle := func(z float64) float64 {
			if math.Abs(z-1) < 0.05 {
				return 2
			}
			return 1
		}
		wide := func() bool { return size.Get().Width >= sm }
		modal(close, func() {
			ui.Column().Style(panel, s.Width(func() float32 { return min(size.Get().Width*0.94, 1200) })).Label("图片预览").OnClick(func() {}).Children(func() {
				ui.Row().Style(boxHead).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						title := t.Title
						if title == "" {
							title = "图片预览"
						}
						ui.Text(title).Style(boxTitle)
						ui.Row().Style(boxSub).Hidden(func() bool { return t.Subtitle == "" && !ok() }).Children(func() {
							ui.Show(ok, func() {
								p := got.Peek().img
								ui.Textf("%d × %d", p.Width, p.Height).Style(s.NoShrink(true), s.FontFeatures(`"tnum"`))
								if p.Shrunk() {
									// What it shows and zooms is the shrunk picture.
									w, h := imageSize(p.Source)
									ui.Text("·")
									ui.Text("已缩小显示").Style(s.NoShrink(true)).Tooltip(fmt.Sprintf("放大到 100%% 时看到的是缩小后的 %d × %d", int(w), int(h)))
								}
								if t.Subtitle != "" {
									ui.Text("·")
								}
							})
							if t.Subtitle != "" {
								ui.Text(t.Subtitle).Style(oneLine)
							}
						})
					})
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
						ui.Show(ok, func() {
							ui.ButtonBase().Style(boxIcon).Label("缩小").Tooltip("缩小").Disabled(func() bool { return zoom.Get() <= zoomMin }).
								OnClick(func() { zoomTo(func(z float64) float64 { return max(zoomMin, math.Round((z-zoomStep)*100)/100) }) }).
								Children(func() { icon.Of(icon.ZoomOut, 14) })
							ui.ButtonBase().Style(boxPercent).Tooltip("重置缩放").OnClick(func() { zoomTo(toggle) }).Children(func() {
								ui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(zoom.Get()*100))) }).Style(s.FontFeatures(`"tnum"`))
							})
							ui.ButtonBase().Style(boxIcon).Label("放大").Tooltip("放大").Disabled(func() bool { return zoom.Get() >= zoomMax }).
								OnClick(func() { zoomTo(func(z float64) float64 { return min(zoomMax, math.Round((z+zoomStep)*100)/100) }) }).
								Children(func() { icon.Of(icon.ZoomIn, 14) })
						})
						if t.OpenInFiles != nil {
							ui.ButtonBase().Style(boxWord).Label("文件面板").Tooltip("在文件面板打开").OnClick(func() {
								close()
								t.OpenInFiles()
							}).Children(func() {
								icon.Of(icon.FolderOpen, 14)
								ui.Text("文件面板").Hidden(func() bool { return !wide() })
							})
						}
						if t.Download != "" {
							ui.ButtonBase().Style(boxWord).Label("下载").Tooltip("下载图片").OnClick(func() { Download(l.c, l.act, t.Title, t.Download) }).Children(func() {
								icon.Of(icon.Download, 14)
								ui.Text("下载").Hidden(func() bool { return !wide() })
							})
						}
						ui.ButtonBase().Style(boxIcon).Label("关闭预览").OnClick(close).Children(func() { icon.Of(icon.X, 16) })
					})
				})
				ui.Column().Style(viewport, s.MaxHeight(func() float32 { return size.Get().Height * 0.82 }), s.Dynamic(func() s.Attr {
					if zoom.Get() > 1.01 {
						return zoomView
					}
					return fitView
				})).Draw(checkers).Children(func() {
					ui.Dynamic(func() {
						sh := got.Get()
						switch {
						case sh == nil:
							ui.Column().Style(waitText).Children(func() {
								icon.Spinner(20, "加载中")
								ui.Text("正在加载图片…")
							})
						case sh.err != nil:
							ui.Column().Style(failBox).Children(func() {
								icon.Of(icon.ImageOff, 32).Style(s.TextColor(s.Palette.TextMuted.Alpha(0.7)))
								ui.Text("无法加载图片").Style(theme.TextSM, s.FontWeight(s.Medium))
								alt := t.Subtitle
								if alt == "" {
									alt = t.Src
								}
								ui.Text(alt).Style(failPath)
								ui.ButtonBase().Style(retry).OnClick(func() { attempt.Set(attempt.Peek() + 1) }).Children(func() {
									icon.Of(icon.RefreshCw, 14)
									ui.Text("重试")
								})
							})
						default:
							w, h := imageSize(sh.img.Source)
							img = ui.Image(func() ui.ImageSource { return sh.img.Source }).Fit(ui.Contain).Label(t.Title).Style(shown, s.Height(s.Auto), s.AspectRatio(w/h), s.Dynamic(func() s.Attr {
								z := zoom.Get()
								if fitted(z) {
									// max-h-[76vh] max-w-full, at most its own size.
									return s.Of(s.Width(min(w, size.Get().Height*0.76*w/h)), s.MaxWidth(s.Percent(100)), s.Cursor(s.CursorZoomIn))
								}
								return s.Of(s.Width(float32(math.Round(float64(fitWidth)*z))), s.NoShrink(true), s.Cursor(s.CursorZoomOut))
							})).OnClick(func() { zoomTo(toggle) })
						}
					})
				})
			})
		})
	})
}

// modal shows a dialog over the window as the web's Dialog does where it
// does not stick to the bottom on phones: on its scrim, a third of the room
// left above it. Escape and a click beside it close it.
func modal(close func(), panel func()) {
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(backdrop).Modal().OverlayShortcut(0, ui.KeyEscape, close).OnClick(close).Children(func() {
			ui.Spacer()
			panel()
			ui.Box().Style(s.Grow(3))
		})
	})
}

// checker is a square of the viewport's checkerboard (rgba(255,255,255,0.04)
// on every other 10 px square), behind images with transparency.
const checker = 10

var checkerFace = s.RGBA(255, 255, 255, 0.04)

func checkers(p *ui.Painter, r ui.Rect) {
	p.Clip(r, 0, func() {
		for y := 0; float32(y)*checker < r.H; y++ {
			for x := y % 2; float32(x)*checker < r.W; x += 2 {
				p.Fill(ui.Rect{X: r.X + float32(x)*checker, Y: r.Y + float32(y)*checker, W: checker, H: checker}, checkerFace, 0)
			}
		}
	})
}

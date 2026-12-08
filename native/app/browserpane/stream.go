package browserpane

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"time"

	"github.com/coder/websocket"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/webannotations"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// viewportWait lets the container's size settle before the page is
	// sized to it, as the web's 120 ms.
	viewportWait = 120 * time.Millisecond
	// pageW and pageH are the size of a page a tab does not tell.
	pageW, pageH = 1280, 800
	// mdMax is Tailwind's md: below it the page is shown as a phone's.
	mdMax = 768
	// scrollSlop is how far, in DIPs, a finger moves before it scrolls the
	// page and does not tap it.
	scrollSlop = 6
	// maxDPR is the most the page's pixel ratio is asked for.
	maxDPR = 2
	// noticeFor is how long a note of the node's shows.
	noticeFor = 3500 * time.Millisecond
)

var (
	// The surface (StreamSurface): the page's box, ring-1 ring-border/70, shadow-sm.
	surfaceBox = s.Of(s.Position(s.Relative), s.Overflow(s.Clip), s.NoShrink(true), s.Background(s.Hex("#ffffff")),
		s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Border.Alpha(0.7)}, s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.05)}))
	// The field the keys and the input method type into: size-px, out of sight.
	imeBox = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(1), s.Height(1), s.MinHeight(0), s.Padding(0), s.BorderWidth(0), s.Opacity(0), s.Background(s.Transparent), s.Shadow([]s.BoxShadow{}))
)

// handle is what the pane asks of the surface it shows.
type handle struct {
	nav    func(kind nodev1.BrowserNavKind, url string)
	preset func(Preset)
}

// stream is a node's tab shown as the node's browser sends it (StreamSurface):
// frames of the page, which pointer, wheel, keys and typed text go back to.
type stream struct {
	m    *state.App
	act  state.Actions
	p    panes.Props
	name string
	// tab is the tab as the node tells it, and live takes what its socket
	// tells of it to the pane.
	tab  func() *nodev1.BrowserTab
	live func(*nodev1.BrowserTab)
	// container is the room the surface has.
	container  ui.Reader[ui.Size]
	annotating *ui.Signal[bool]
	spaceHeld  func() bool
	handle     *handle
}

func (st *stream) page() (w, h float32) {
	t := st.tab()
	w, h = float32(t.GetWidth()), float32(t.GetHeight())
	if w == 0 {
		w = pageW
	}
	if h == 0 {
		h = pageH
	}
	return w, h
}

// box is the surface's size: the page, shrunk to fit the room, and how many
// DIPs a pixel of the page takes there.
func (st *stream) box() (w, h, scale float32) {
	pw, ph := st.page()
	c := st.container.Get()
	if c.Width <= 0 || c.Height <= 0 {
		return pw, ph, 1
	}
	scale = min(c.Width/pw, c.Height/ph)
	return max(1, float32(math.Floor(float64(pw*scale)))), max(1, float32(math.Floor(float64(ph*scale)))), scale
}

// decode is a frame as the pixels a bitmap takes without a copy.
func decode(f *nodev1.BrowserFrame) (*image.RGBA, error) {
	var img image.Image
	var err error
	if f.GetFormat() == nodev1.BrowserFrameFormat_BROWSER_FRAME_FORMAT_PNG {
		img, err = png.Decode(bytes.NewReader(f.GetData()))
	} else {
		img, err = jpeg.Decode(bytes.NewReader(f.GetData()))
	}
	if err != nil {
		return nil, err
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Rect, img, img.Bounds().Min, draw.Src)
	return rgba, nil
}

// buttonOf is a button as the page numbers it: 0 the primary, 1 the
// middle, 2 the secondary; MyGo's are 0, 2 and 1.
func buttonOf(b int) uint32 {
	switch b {
	case 1:
		return 2
	case 2:
		return 1
	}
	return 0
}

func (st *stream) view() {
	c := ui.Current()
	rpc := st.act.Scope()
	hub := st.act.Hub()
	node := st.p.Key.Node
	ps := panes.Use()
	status := ui.NewSignal(Status{Kind: Connecting})
	hover := ui.NewSignal[*hit](nil)
	img := ui.NewSignalFunc[ui.ImageSource](nil, nil)
	typed := ui.NewSignal("")
	var dpr float32 = 1
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	post := func(fn func()) {
		c.Post(func() {
			if ctx.Err() == nil {
				fn()
			}
		})
	}
	h := &client.Hub{BaseURL: hub.URL, HTTP: hub.HTTP}
	frames := make(chan *nodev1.BrowserFrame, 1)
	var sock *Socket
	sock = Attach(func(ctx context.Context) (*websocket.Conn, error) {
		return h.DialWS(ctx, "/nodes/"+node+"/trizano.node.v1.BrowserService/AttachTab")
	}, st.name, Sink{
		Frame: func(f *nodev1.BrowserFrame) {
			// A frame the decoder has not taken gives way to this one, and
			// is acked as taken.
			for {
				select {
				case frames <- f:
					return
				default:
				}
				select {
				case old := <-frames:
					sock.FrameAck(old.GetSeq())
				default:
				}
			}
		},
		State: func(t *nodev1.BrowserTab) { post(func() { st.live(t) }) },
		Hit: func(r *nodev1.BrowserHitResult) {
			post(func() {
				if r.GetTag() != "" && r.GetRect() != nil {
					b := r.GetRect()
					hover.Set(&hit{webannotations.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}, r.GetLabel()})
				} else {
					hover.Set(nil)
				}
			})
		},
		OpenURL: func(name string) {
			post(func() {
				if len(name) > 5 && name[:5] == "tabs/" {
					ps.SetBrowserTab(node, name)
				}
			})
		},
		Notice: func(msg string) {
			post(func() {
				toast.Show(c, toast.Toast{Title: "浏览器提示", Description: msg, Tone: toast.Info, Duration: noticeFor})
			})
		},
		Status: func(stt Status) { post(func() { status.Set(stt) }) },
	})
	ui.OnCleanup(func() {
		sock.Close()
		st.live(nil)
	})
	// Frames are decoded off the main thread, one at a time, and shown in the
	// bitmap the surface draws.
	go func() {
		var bitmap *ui.Bitmap
		for {
			select {
			case f := <-frames:
				rgba, err := decode(f)
				sock.FrameAck(f.GetSeq())
				post(func() {
					switch {
					case err != nil:
						st.m.Report(err)
					case bitmap == nil:
						bitmap = ui.NewBitmap(rgba)
						img.Set(bitmap)
					default:
						bitmap.Update(rgba)
					}
				})
			case <-ctx.Done():
				return
			}
		}
	}()

	// The page is sized to the room while the tab is not locked to a preset,
	// once the room has settled.
	type sizing struct {
		locked, attached bool
		w, h             float32
		mobile           bool
	}
	cancelSize := func() {}
	ui.Watch(func() sizing {
		cs := st.container.Get()
		return sizing{st.tab().GetViewportLocked(), status.Get().Kind == Attached, float32(math.Floor(float64(cs.Width))), float32(math.Floor(float64(cs.Height))), c.Size().Get().Width < mdMax}
	}, func(z, _ sizing) {
		cancelSize()
		if z.locked || !z.attached || z.w <= 0 || z.h <= 0 {
			return
		}
		cancelSize = c.After(viewportWait, func() {
			sock.SetViewport(&nodev1.BrowserViewport{Width: uint32(z.w), Height: uint32(z.h), Dpr: min(dpr, maxDPR), Mobile: z.mobile})
		})
	})
	ui.OnCleanup(func() { cancelSize() })

	st.handle.nav = sock.Nav
	st.handle.preset = func(id Preset) {
		v := viewportOf(id)
		if id == Auto {
			cs := st.container.Peek()
			if cs.Width <= 0 || cs.Height <= 0 {
				return
			}
			sock.SetViewport(&nodev1.BrowserViewport{Width: uint32(cs.Width), Height: uint32(cs.Height), Dpr: min(dpr, maxDPR), Mobile: c.Size().Peek().Width < mdMax})
			return
		}
		sock.SetViewport(&nodev1.BrowserViewport{Width: v.Width, Height: v.Height, Dpr: v.DPR, Locked: true, Mobile: v.Mobile})
	}

	showOverlay := func() bool { return st.annotating.Get() && !st.spaceHeld() }
	toPage := func(x, y float32) (float32, float32) {
		pw, ph := st.page()
		w, hh, _ := st.box()
		return min(max(x/max(1, w)*pw, 0), pw), min(max(y/max(1, hh)*ph, 0), ph)
	}
	var in *ui.TextInputElement
	focus := func() { in.Focus() }
	type finger struct {
		id             uint64
		startX, startY float32
		lastX, lastY   float32
		scrolled       bool
	}
	var touch *finger

	root := ui.Box()
	root.Style(surfaceBox, s.Width(func() s.Length { w, _, _ := st.box(); return s.Px(w) }), s.Height(func() s.Length { _, hh, _ := st.box(); return s.Px(hh) })).
		Label("浏览器画面").
		Draw(func(p *ui.Painter, _ ui.Rect) { dpr = p.Scale() }).
		OnPointerMove(func(x, y float32) {
			if showOverlay() {
				return
			}
			px, py := toPage(x, y)
			sock.Mouse(&nodev1.BrowserMouseInput{Kind: nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_MOVE, X: px, Y: py})
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if showOverlay() {
				return
			}
			px, py := toPage(ev.X, ev.Y)
			mods := cdpModifiers(ev.Mods)
			if ev.Pointer == ui.PointerTouch {
				switch ev.Kind {
				case ui.PointerPress:
					touch = &finger{startX: ev.Window.X, startY: ev.Window.Y, lastX: ev.Window.X, lastY: ev.Window.Y}
				case ui.PointerMove:
					if touch == nil {
						return
					}
					if abs(ev.Window.X-touch.startX) > scrollSlop || abs(ev.Window.Y-touch.startY) > scrollSlop {
						touch.scrolled = true
					}
					if touch.scrolled {
						_, _, sc := st.box()
						sc = max(0.1, sc)
						sock.Mouse(&nodev1.BrowserMouseInput{Kind: nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_WHEEL, X: px, Y: py, Dx: (touch.lastX - ev.Window.X) / sc, Dy: (touch.lastY - ev.Window.Y) / sc})
						touch.lastX, touch.lastY = ev.Window.X, ev.Window.Y
					}
				case ui.PointerRelease:
					t := touch
					touch = nil
					if t != nil && !t.scrolled {
						focus()
						sock.Mouse(&nodev1.BrowserMouseInput{Kind: nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_DOWN, X: px, Y: py, Clicks: 1})
						sock.Mouse(&nodev1.BrowserMouseInput{Kind: nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_UP, X: px, Y: py, Clicks: 1})
					}
				}
				return
			}
			m := &nodev1.BrowserMouseInput{X: px, Y: py, Button: buttonOf(ev.Button), Clicks: uint32(max(ev.Clicks, 1)), Modifiers: mods}
			switch ev.Kind {
			case ui.PointerPress:
				focus()
				m.Kind = nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_DOWN
			case ui.PointerMove:
				m.Kind = nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_MOVE
				m.Button, m.Clicks = 0, 0
			case ui.PointerRelease:
				m.Kind = nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_UP
			default:
				return
			}
			sock.Mouse(m)
		}).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if showOverlay() {
				return false
			}
			px, py := toPage(ev.X, ev.Y)
			sock.Mouse(&nodev1.BrowserMouseInput{Kind: nodev1.BrowserMouseKind_BROWSER_MOUSE_KIND_WHEEL, X: px, Y: py, Dx: ev.DX, Dy: ev.DY, Modifiers: cdpModifiers(ev.Mods)})
			return true
		}).
		Children(func() {
			// The keys and the text the page is sent: the text that is typed
			// goes in as it comes, whole once an input method composed it.
			in = ui.TextInput(typed).OnTextKey(func(ev ui.TextKey) bool {
				k, ok := keyForPage(ev.Key, ev.Mods, true)
				if !ok {
					return false
				}
				sock.Key(&nodev1.BrowserKeyInput{Kind: nodev1.BrowserKeyKind_BROWSER_KEY_KIND_DOWN, Key: k.key, Code: k.code, KeyCode: k.keyCode, Modifiers: cdpModifiers(ev.Mods)})
				return true
			}).OnPaste(func(text string) bool {
				if text != "" {
					sock.InsertText(text)
				}
				return true
			})
			in.Label("网页输入").Style(imeBox).OnKeyUp(func(ev ui.KeyEvent) bool {
				k, ok := keyForPage(ev.Key, ev.Mods, false)
				if !ok {
					return false
				}
				sock.Key(&nodev1.BrowserKeyInput{Kind: nodev1.BrowserKeyKind_BROWSER_KEY_KIND_UP, Key: k.key, Code: k.code, KeyCode: k.keyCode, Modifiers: cdpModifiers(ev.Mods)})
				return true
			})
			ui.Watch(typed.Get, func(text, _ string) {
				if text == "" || in.Composing() {
					return
				}
				sock.InsertText(text)
				typed.Set("")
			})
			ui.Image(img).Fit(ui.FillBox).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")))
			(&noteLayer{
				scope: scopeOf(st.p.Key), tab: st.name, url: func() string { return st.tab().GetUrl() },
				page: st.page, scale: func() float32 { _, _, sc := st.box(); return sc },
				size: root.Size(), annotating: st.annotating, spaceHeld: st.spaceHeld, hover: hover, clear: func() { hover.Set(nil) },
				ask: sock.HitTest,
				point: func(x, y float32, done func(*webannotations.Annotation)) {
					st.capture(rpc, webannotations.Rect{X: x, Y: y}, done)
				},
				area: func(r webannotations.Rect, done func(*webannotations.Annotation)) { st.capture(rpc, r, done) },
			}).view()
			ui.Show(func() bool { return status.Get().Kind != Attached }, func() {
				pill(func() string {
					switch stt := status.Get(); stt.Kind {
					case Connecting:
						return "正在连接浏览器…"
					case Reconnecting:
						return "正在重新连接浏览器…"
					default:
						return stt.Reason
					}
				}, false)
			})
		})
}

// scopeOf is a session's key in the notes, "<node>/sessions/<id>".
func scopeOf(key state.SessionKey) string { return key.Node + "/sessions/" + key.Session }

// capture has the node tell what is at a point or in a region of the page,
// with a screenshot, as a note's start.
func (st *stream) capture(rpc state.Scope, r webannotations.Rect, done func(*webannotations.Annotation)) {
	var res *nodev1.CaptureAnnotationResponse
	rpc.Do(func(ctx context.Context) error {
		var err error
		res, err = st.act.Node(st.p.Key.Node).Browser.CaptureAnnotation(ctx, &nodev1.CaptureAnnotationRequest{
			Tab: st.name, Rect: &nodev1.BrowserRect{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height}, WithScreenshot: true})
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(ui.Current(), toast.Toast{Title: "采集页面批注失败", Description: toast.Message(err), Tone: toast.Error})
			done(nil)
			return
		}
		done(fromCapture(st.name, res))
	})
}

func elementOf(e *nodev1.AnnotatedElement) webannotations.Element {
	return webannotations.Element{Tag: e.GetTag(), Text: e.GetText(), Selector: e.GetSelector(), Component: e.GetComponent(), Source: e.GetSource()}
}

// fromCapture is what the node told of a point or a region, as a note not
// yet written.
func fromCapture(tab string, res *nodev1.CaptureAnnotationResponse) *webannotations.Annotation {
	b := res.GetBounds()
	a := &webannotations.Annotation{
		TabName: tab, URL: res.GetUrl(), ViewportW: int(res.GetViewportWidth()), ViewportH: int(res.GetViewportHeight()), DPR: res.GetDpr(),
		Bounds: webannotations.Rect{X: b.GetX(), Y: b.GetY(), Width: b.GetWidth(), Height: b.GetHeight()}, AncestorSelector: res.GetAncestorSelector(),
	}
	if a.DPR == 0 {
		a.DPR = 1
	}
	if res.GetElement() != nil {
		e := elementOf(res.GetElement())
		a.Element = &e
	}
	for _, it := range res.GetItems() {
		a.Items = append(a.Items, elementOf(it))
	}
	if sh := res.GetScreenshot(); sh != nil {
		a.Attachment = &webannotations.Attachment{ID: sh.GetId(), Name: sh.GetName(), MimeType: sh.GetMimeType(), Size: int64(sh.GetSize())}
	}
	return a
}

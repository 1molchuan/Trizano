//go:build !js

package browserpane

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/embed"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/webannotations"
	"github.com/1molchuan/trizano/native/state"
)

// forwardHandle is what the pane asks of a forwarded page.
type forwardHandle struct{ nav func(op string) }

type forwardProps struct {
	m          *state.App
	act        state.Actions
	p          panes.Props
	tab        *ForwardTab
	container  ui.Reader[ui.Size]
	annotating *ui.Signal[bool]
	spaceHeld  func() bool
	handle     *forwardHandle
}

// hitOf is what the page tells of the element at a point (BridgeHitResult).
type hitOf struct {
	Rect      webannotations.Rect `json:"rect"`
	Tag       string              `json:"tag"`
	Text      string              `json:"text"`
	Selector  string              `json:"selector"`
	Component string              `json:"component"`
	Source    string              `json:"source"`
}

// regionOf is what the page tells of what a region holds (BridgeRegionResult).
type regionOf struct {
	Rect             webannotations.Rect      `json:"rect"`
	AncestorSelector string                   `json:"ancestorSelector"`
	Items            []webannotations.Element `json:"items"`
}

// viewOf is the size the page is given and how much it is shrunk to fit.
type viewOf struct{ w, h, scale float32 }

// forwardSurface shows a forwarded port of the node in a web view of the
// window (ForwardSurface): the page loads the node's server at
// 127.0.0.1:<port>, which this device forwards, in a frame of the program's
// own page (web/embed/forward.html), the one place the bridge script the
// node injects can reach the program: it tells the page's address and
// history, answers what an annotation asks and takes back, forward and
// reload.
func forwardSurface(fp forwardProps) {
	c := ui.Current()
	tab := fp.tab
	v, err := embed.NewWebView()
	if err != nil {
		panes.Empty(icon.Globe, "无法显示转发的页面："+err.Error(), "", nil)
		return
	}
	ui.OnCleanup(v.Destroy)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	post := func(fn func()) {
		c.Post(func() {
			if ctx.Err() == nil {
				fn()
			}
		})
	}
	// What the page is told runs in order, each on a goroutine of its own,
	// as the page's Eval waits for its answer.
	script := make(chan string, 64)
	go func() {
		for {
			select {
			case js := <-script:
				if _, err := v.Page().Eval(js); err != nil {
					post(func() { fp.m.Report(err) })
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	br := newBridge(c, func(js string) { script <- js })
	hover := ui.NewSignal[*hit](nil)
	var dpr float32 = 1
	loaded := false
	var shown viewOf

	pageSize := func() (w, h float32) {
		pre := viewportOf(tab.Info.Get().Preset)
		cs := fp.container.Get()
		w, h = float32(pre.Width), float32(pre.Height)
		if w == 0 {
			w = cmpF(cs.Width, pageW)
		}
		if h == 0 {
			h = cmpF(cs.Height, pageH)
		}
		return w, h
	}
	// box is the surface's size, and scale how much the page is shrunk to fit it.
	box := func() viewOf {
		pw, ph := pageSize()
		cs := fp.container.Get()
		switch {
		case cs.Width <= 0 || cs.Height <= 0:
			return viewOf{pw, ph, 1}
		case tab.Info.Get().Preset == Auto:
			return viewOf{cs.Width, cs.Height, 1}
		}
		scale := min(1, cs.Width/pw, cs.Height/ph)
		return viewOf{max(1, float32(math.Floor(float64(pw*scale)))), max(1, float32(math.Floor(float64(ph*scale)))), scale}
	}
	sendView := func() { br.run(fmt.Sprintf("view(%g,%g,%g)", shown.w, shown.h, shown.scale)) }
	// The page is sized as the preset and the room say, once it is loaded.
	ui.Watch(func() viewOf { pw, ph := pageSize(); return viewOf{pw, ph, box().scale} }, func(vw, _ viewOf) {
		shown = vw
		if loaded {
			sendView()
		}
	})
	// The page loads again as it is told to go to an address, not as its own
	// address changes.
	ui.Watch(func() int { return tab.Info.Get().Nonce }, func(int, int) {
		st := tab.Info.Peek()
		loaded = false
		v.Page().LoadURL(embed.Scheme + "/embed/forward.html?src=" + url.QueryEscape(cmpOr(st.URL, st.Src)) + "&tab=" + url.QueryEscape(tab.ID))
	})
	v.Page().OnDidFinishLoad(func() {
		post(func() {
			loaded = true
			sendView()
		})
	})

	// What the page tells: its address and history, and the answers.
	pages.Store(tab.ID, func(raw string) {
		post(func() {
			if loc := br.take(raw); loc != nil {
				st := tab.Info.Peek()
				st.URL, st.CanGoBack, st.CanGoForward = loc.URL, loc.CanGoBack, loc.CanGoForward
				if loc.Title != "" {
					st.Title = loc.Title
				}
				tab.Info.Set(st)
			}
		})
	})
	ui.OnCleanup(func() { pages.Delete(tab.ID) })
	fp.handle.nav = br.op

	failed := func(err error) {
		toast.Show(c, toast.Toast{Title: "采集页面批注失败", Description: toast.Message(err), Tone: toast.Error})
	}
	// started is a note's start: the page, and what it is of.
	started := func(a webannotations.Annotation) *webannotations.Annotation {
		pw, ph := pageSize()
		a.TabName, a.URL, a.ViewportW, a.ViewportH, a.DPR = tab.ID, tab.Info.Peek().URL, round(pw), round(ph), dpr
		return &a
	}
	asked := 0
	root := ui.Box()
	root.Style(surfaceBox, s.Width(func() s.Length { return s.Px(box().w) }), s.Height(func() s.Length { return s.Px(box().h) })).Label("转发页面画面").
		Draw(func(p *ui.Painter, _ ui.Rect) { dpr = p.Scale() }).Children(func() {
		ui.WebView(v).Style(s.Width(s.Fill), s.Height(s.Fill))
		(&noteLayer{
			scope: scopeOf(fp.p.Key), tab: tab.ID, url: func() string { return tab.Info.Get().URL },
			page: pageSize, scale: func() float32 { return box().scale },
			size: root.Size(), annotating: fp.annotating, spaceHeld: fp.spaceHeld, hover: hover,
			clear: func() { asked++; hover.Set(nil) },
			ask: func(x, y float32) {
				asked++
				latest := asked
				br.call(map[string]any{"op": "hit", "x": x, "y": y}, 0, func(res json.RawMessage, err error) {
					var h hitOf
					if err != nil || latest != asked || !told(res) || json.Unmarshal(res, &h) != nil || h.Tag == "" {
						hover.Set(nil)
						return
					}
					label := "<" + h.Tag + ">"
					if h.Component != "" {
						label += " (" + h.Component + ")"
					}
					hover.Set(&hit{h.Rect, label})
				})
			},
			point: func(x, y float32, done func(*webannotations.Annotation)) {
				br.call(map[string]any{"op": "hit", "x": x, "y": y}, askTimeout, func(res json.RawMessage, err error) {
					var h hitOf
					if err == nil && told(res) {
						err = json.Unmarshal(res, &h)
					}
					if err != nil {
						failed(err)
						done(nil)
						return
					}
					if h.Tag == "" {
						done(nil)
						return
					}
					el := webannotations.Element{Tag: h.Tag, Text: h.Text, Selector: h.Selector, Component: h.Component, Source: h.Source}
					done(started(webannotations.Annotation{Bounds: h.Rect, Element: &el}))
				})
			},
			area: func(r webannotations.Rect, done func(*webannotations.Annotation)) {
				br.call(map[string]any{"op": "region", "rect": r}, askTimeout, func(res json.RawMessage, err error) {
					var g regionOf
					if err == nil && told(res) {
						err = json.Unmarshal(res, &g)
					}
					if err != nil {
						failed(err)
						done(nil)
						return
					}
					if !told(res) {
						done(nil)
						return
					}
					done(started(webannotations.Annotation{Bounds: g.Rect, AncestorSelector: g.AncestorSelector, Items: g.Items}))
				})
			},
		}).view()
	})
}

// told says a call's answer holds something: a page that found nothing says
// null.
func told(res json.RawMessage) bool { return len(res) > 0 && string(res) != "null" }

func cmpF(v, fallback float32) float32 {
	if v == 0 {
		return fallback
	}
	return v
}

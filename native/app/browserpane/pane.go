// Package browserpane is the browser pane (web/src/components/panes/browser):
// the pages of a session's node, as its Chromium streams them (frames
// that pointer, keys and text go back to), and on a desktop the ports of
// the node forwarded to it, shown in a web view; a toolbar over them
// (address, history, size, notes), and the notes taken on a page, whose
// layer is overlay.go's.
package browserpane

import (
	"context"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The stage: the page centered on bg-muted/40, nothing selectable.
	stageBox = s.Of(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), s.Background(theme.Muted.Alpha(0.4)))
	tabsRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Grow(1), s.MinWidth(0))
)

// Browser is the browser panes of a window, which pages are opened in.
type Browser struct {
	m   *state.App
	act state.Actions
	rpc state.Scope
	c   *ui.Context
	ps  *layout.Panes
}

// Host makes the browser pane's view, which the window shows in the panes.
// Call it as the window is made.
func Host(m *state.App, act state.Actions) *Browser {
	b := &Browser{m: m, act: act, rpc: act.Scope(), c: ui.Current(), ps: panes.Use()}
	panes.Register(layout.Browser, b.view)
	return b
}

// fail tells a call's failure, as the web's attempt.
func (b *Browser) fail(title string, err error) {
	toast.Show(b.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
}

// OpenOptions are how Open opens an address.
type OpenOptions struct {
	// Title names a forwarded tab; Navigate takes a tab already open on the
	// port to the address.
	Title    string
	Navigate bool
	// Width and Height size a tab of the node's.
	Width, Height uint32
}

// Open shows an address in the browser pane of a session, whose scope is
// "<node>/sessions/<id>" (openBrowserUrl): on a desktop a loopback address
// is forwarded to the node's port and shown in a tab of this device's; any
// other is a tab of the node's. done tells when the tab is open or failed,
// the failure told.
func (b *Browser) Open(scope, node, workspace, url string, o OpenOptions, done func()) {
	ps := b.ps
	if desktop {
		if port, forwarded, ok := Loopback(url); ok {
			b.rpc.Do(func(context.Context) error { return startForward(b.act, node, port) }, func(err error) {
				defer done()
				if err != nil {
					b.fail("无法启动端口转发", err)
					return
				}
				ps.OpenBrowserTab(scope, node, openForward(node, port, forwarded, o.Title, o.Navigate))
			})
			return
		}
	}
	var res *nodev1.CreateTabResponse
	b.rpc.Do(func(ctx context.Context) error {
		var err error
		res, err = b.act.Node(node).Browser.CreateTab(ctx, &nodev1.CreateTabRequest{Workspace: workspace, Url: url, Width: o.Width, Height: o.Height})
		return err
	}, func(err error) {
		defer done()
		if err != nil {
			b.fail("无法打开浏览器标签", err)
			return
		}
		ps.OpenBrowserTab(scope, node, res.GetTab().GetName())
	})
}

// shownTab is the tab shown: a forwarded one, or one of the node's, neither
// when there are none.
type shownTab struct {
	forward *ForwardTab
	stream  *state.BrowserTab
}

func (b *Browser) view(p panes.Props) {
	c := ui.Current()
	ps := panes.Use()
	node := p.Key.Node
	rpc := p.Act.Scope()
	workspace := p.Workspace.Peek().GetName()
	var n *state.Node
	for _, o := range p.M.Nodes.Peek() {
		if o.ID == node {
			n = o
		}
	}
	streams, forwarded := n.BrowserTabs, Forwards(node)
	chosen := func() string { return ps.BrowserTab(node) }

	// The tab shown: the chosen one, else the last that was opened.
	shown := ui.NewMemo(func() shownTab {
		ch := chosen()
		for _, f := range forwarded.Get() {
			if f.ID == ch {
				return shownTab{forward: f}
			}
		}
		st := streams.Get()
		for _, t := range st {
			if t.Name == ch {
				return shownTab{stream: t}
			}
		}
		if fs := forwarded.Get(); len(fs) > 0 {
			return shownTab{forward: fs[len(fs)-1]}
		}
		if len(st) > 0 {
			return shownTab{stream: st[len(st)-1]}
		}
		return shownTab{}
	})
	// What the shown tab's socket last told of it, which is newer than the
	// node's events.
	liveState := ui.NewSignal[*nodev1.BrowserTab](nil)
	streamTab := func() *nodev1.BrowserTab {
		t := shown.Get().stream
		if t == nil {
			return nil
		}
		if l := liveState.Get(); l != nil && l.GetName() == t.Name {
			return l
		}
		return t.Info.Get()
	}
	hasTab := func() bool { a := shown.Get(); return a.forward != nil || a.stream != nil }
	fwdState := func() ForwardState {
		if f := shown.Get().forward; f != nil {
			return f.Info.Get()
		}
		return ForwardState{}
	}
	activeID := func() string {
		a := shown.Get()
		switch {
		case a.forward != nil:
			return a.forward.ID
		case a.stream != nil:
			return a.stream.Name
		}
		return ""
	}
	presetOf := func() Preset {
		if shown.Get().forward != nil {
			return fwdState().Preset
		}
		t := streamTab()
		if t == nil || !t.GetViewportLocked() {
			return Auto
		}
		for _, v := range Viewports {
			if v.Width == t.GetWidth() && v.Height == t.GetHeight() && v.ID != Auto {
				return v.ID
			}
		}
		return Desktop
	}

	annotating := ui.NewSignal(false)
	held := ui.NewSignal(false)
	// Space held lets the pointer through to the page while annotating, as
	// long as no field takes the keys.
	ui.Watch(func() bool { return annotating.Get() && c.KeyDown(ui.KeySpace) }, func(down, _ bool) {
		held.Set(down && !c.FocusTakesText())
	})
	var sh *handle
	var fh *forwardHandle
	creating := ui.NewSignal(false)
	// The stage's room, whole DIPs, which the tabs are opened at and the
	// pages are sized to: the stage is made with the frame, after the tabs.
	container := ui.NewSignal(ui.Size{})
	measured := func() bool { z := container.Get(); return z.Width > 0 && z.Height > 0 }

	create := func(raw string) {
		if !measured() {
			return
		}
		creating.Set(true)
		z := container.Peek()
		url := "about:blank"
		if raw != "" {
			url = Normalize(raw)
		}
		var res *nodev1.CreateTabResponse
		rpc.Do(func(ctx context.Context) error {
			var err error
			res, err = p.Act.Node(node).Browser.CreateTab(ctx, &nodev1.CreateTabRequest{Workspace: workspace, Url: url, Width: uint32(z.Width), Height: uint32(z.Height)})
			return err
		}, func(err error) {
			creating.Set(false)
			if err != nil {
				b.fail("无法打开浏览器标签", err)
				return
			}
			ps.SetBrowserTab(node, res.GetTab().GetName())
		})
	}
	tabItems := func() []panes.Tab {
		var out []panes.Tab
		for _, f := range forwarded.Get() {
			st := f.Info.Get()
			out = append(out, panes.Tab{ID: f.ID, Label: label(st.Title, st.URL), Title: cmpOr(st.URL, st.Title), Icon: icon.Globe})
		}
		for _, t := range streams.Get() {
			info := t.Info.Get()
			out = append(out, panes.Tab{ID: t.Name, Label: label(info.GetTitle(), info.GetUrl()), Title: cmpOr(info.GetUrl(), info.GetTitle()), Icon: icon.Globe})
		}
		return out
	}
	closeTab := func(id string) {
		finish := func() {
			if activeID() == id {
				rest := slices.DeleteFunc(tabItems(), func(t panes.Tab) bool { return t.ID == id })
				last := ""
				if len(rest) > 0 {
					last = rest[len(rest)-1].ID
				}
				ps.SetBrowserTab(node, last)
			}
		}
		for _, f := range forwarded.Peek() {
			if f.ID == id {
				rpc.Do(func(context.Context) error { stopForward(f.Port); return nil }, func(error) {
					removeForward(node, id)
					finish()
				})
				return
			}
		}
		rpc.Do(func(ctx context.Context) error {
			_, err := p.Act.Node(node).Browser.CloseTab(ctx, &nodev1.CloseTabRequest{Name: id})
			return err
		}, func(err error) {
			if err != nil {
				b.fail("无法关闭浏览器标签", err)
			}
			finish()
		})
	}
	submit := func(raw string) {
		url := Normalize(raw)
		af := shown.Peek().forward
		if desktop {
			if port, forwardedURL, ok := Loopback(url); ok {
				if af != nil && af.Port == port {
					navigateForward(af, forwardedURL)
					return
				}
				b.Open(p.Scope, node, workspace, forwardedURL, OpenOptions{Navigate: true}, func() {})
				return
			}
		}
		if shown.Peek().stream != nil {
			sh.nav(nodev1.BrowserNavKind_BROWSER_NAV_KIND_GOTO, url)
			return
		}
		create(url)
	}
	nav := func(kind nodev1.BrowserNavKind, op string) func() {
		return func() {
			if shown.Peek().forward != nil {
				fh.nav(op)
			} else if sh != nil {
				sh.nav(kind, "")
			}
		}
	}
	bar := &toolbar{
		hasTab: hasTab, tabKey: activeID,
		url: func() string {
			if shown.Get().forward != nil {
				return fwdState().URL
			}
			return streamTab().GetUrl()
		},
		canGoBack: func() bool {
			if shown.Get().forward != nil {
				return fwdState().CanGoBack
			}
			return streamTab().GetCanGoBack()
		},
		canGoForward: func() bool {
			if shown.Get().forward != nil {
				return fwdState().CanGoForward
			}
			return streamTab().GetCanGoForward()
		},
		loading:      func() bool { return streamTab().GetLoading() },
		preset:       presetOf,
		showExternal: func() bool { return shown.Get().forward != nil },
		annotating:   annotating, spaceHeld: held.Get,
		back:    nav(nodev1.BrowserNavKind_BROWSER_NAV_KIND_BACK, "back"),
		forward: nav(nodev1.BrowserNavKind_BROWSER_NAV_KIND_FORWARD, "forward"),
		reload:  nav(nodev1.BrowserNavKind_BROWSER_NAV_KIND_RELOAD, "reload"),
		openExternal: func() {
			if f := shown.Peek().forward; f != nil {
				c.OpenURL(f.Info.Peek().URL)
			}
		},
		submit: submit,
		choose: func(id Preset) {
			if f := shown.Peek().forward; f != nil {
				st := f.Info.Peek()
				st.Preset = id
				f.Info.Set(st)
			} else if sh != nil {
				sh.preset(id)
			}
		},
	}

	// With tabs the frame has a row of them; its first and last tab remake it.
	ui.DynamicOn(func() bool { return len(tabItems()) > 0 }, func(has bool) {
		o := panes.FrameOptions{Toolbar: bar.view}
		if has {
			o.Tabs = func() {
				ui.Row().Style(tabsRow).Children(func() {
					panes.Tabs(tabItems, activeID, "浏览器标签", func(id string) { ps.SetBrowserTab(node, id) }, closeTab)
					panes.Button(icon.Plus, "新建标签页").Disabled(func() bool { return creating.Get() || !measured() }).OnClick(func() { create("") })
				})
			}
		}
		panes.Frame(p, layout.Browser, o, func() {
			stageEl := ui.Box().Style(stageBox).Label("浏览器画面区")
			size := stageEl.Size()
			ui.Watch(size.Get, func(z, _ ui.Size) {
				container.Set(ui.Size{Width: float32(math.Floor(float64(z.Width))), Height: float32(math.Floor(float64(z.Height)))})
			})
			stageEl.Children(func() {
				ui.DynamicOn(shown.Get, func(a shownTab) {
					switch {
					case a.forward != nil:
						fh = &forwardHandle{}
						ui.OnCleanup(func() { fh = nil })
						forwardSurface(forwardProps{m: p.M, act: p.Act, p: p, tab: a.forward, container: container, annotating: annotating, spaceHeld: held.Get, handle: fh})
					case a.stream != nil:
						sh = &handle{}
						ui.OnCleanup(func() { sh = nil })
						(&stream{m: p.M, act: p.Act, p: p, name: a.stream.Name, tab: streamTab, live: liveState.Set, container: container, annotating: annotating, spaceHeld: held.Get, handle: sh}).view()
					default:
						ui.DynamicOn(func() [2]bool { return [2]bool{measured(), creating.Get()} }, func(k [2]bool) {
							action, run := "", func() {}
							if k[0] {
								action, run = "新建标签页", func() { create("") }
								if k[1] {
									action = "正在新建…"
								}
							}
							panes.Empty(icon.Globe, "在上方地址栏输入 URL，或从「服务」窗格打开开发服务器", action, run)
						})
					}
				})
			})
		})
	})
}

func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

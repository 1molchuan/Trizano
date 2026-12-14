//go:build !js

package pdf

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

const (
	// ptToDIP converts PDF points (1/72 in) to CSS/MyGo DIPs (1/96 in) at 100%.
	ptToDIP = 96.0 / 72.0
	// minZoom and maxZoom bound manual and fit-width zoom levels (25% .. 400%).
	minZoom = 0.25
	maxZoom = 4.0
	// zoomDebounce delays high-res re-rendering after zoom changes while old
	// bitmaps stretch as placeholders.
	zoomDebounce = 120 * time.Millisecond
	// pageMarginH is horizontal padding around pages in the scroll canvas.
	pageMarginH = 16
	// pageGap is vertical spacing between consecutive pages.
	pageGap = 12
)

// maxBitmapBytes caps total decoded RGBA bitmaps kept outside the viewport.
// Visible pages are never evicted even when they exceed it on their own.
var maxBitmapBytes int64 = 32 << 20

// onPageRendered is set by tests to count completed page renders.
var onPageRendered func(pageIndex int)

var zoomSteps = []float64{0.25, 0.5, 0.75, 1.0, 1.25, 1.5, 2.0, 2.5, 3.0, 4.0}

const (
	phaseOpening uint8 = iota
	phaseReady
	phaseError
)

var (
	toolbarStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		s.Padding(4, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider),
		s.Background(theme.Sidebar.Alpha(0.5)), theme.TextXS, s.TextColor(s.Palette.TextMuted),
	)
	tnum       = s.FontFeatures("tnum")
	toolButton = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24),
		s.Padding(0, 6), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
	)
	toolButtonActive = s.Of(
		toolButton, s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text),
	)
	pagePill = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(24), s.Padding(0, 8),
		s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background), s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)),
	)
	pageField = s.Of(
		s.Width(48), s.Height(24), s.MinHeight(0), s.Padding(0, 6),
		s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Focus),
		s.Background(s.Palette.Background), theme.TextXS, s.TextAlign(s.End), tnum,
	)
	zoomLabel = s.Of(s.Width(44), s.TextAlign(s.Center), tnum)
	canvasBox = s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(theme.Sidebar))
	pageRow   = s.Of(s.Width(s.Fill), s.Padding(pageGap/2, pageMarginH))
	pageBox   = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.ShadowCard, s.Overflow(s.Clip))
	stateBox  = s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24), theme.TextSM, s.TextColor(s.Palette.TextMuted))
	stateText = s.TextAlign(s.Center)
	paperBg   = s.Hex("#ffffff")
)

type pageItem struct {
	key    uint64
	index  int
	size   *ui.Signal[PageSize]
	bitmap *ui.Signal[*ui.Bitmap]
}

type cachedPage struct {
	bmp   *ui.Bitmap
	bytes int64
	gen   int
}

type viewer struct {
	c    *ui.Context
	act  state.Actions
	rpc  state.Scope
	opts Options

	phase        *ui.Signal[uint8]
	errMsg       *ui.Signal[string]
	errPassword  *ui.Signal[bool]
	errRetryable *ui.Signal[bool]

	pages       *ui.Signal[[]*pageItem]
	curPage     *ui.Signal[int]
	editingPage *ui.Signal[bool]
	pageDraft   *ui.Signal[string]
	pageFocus   *ui.Signal[bool]

	fitWidth      *ui.Signal[bool]
	manualZoom    *ui.Signal[float64]
	viewWidth     *ui.Signal[float32]
	maxPtW        *ui.Signal[float64]
	effectiveZoom *ui.Memo[float64]

	list         *ui.ListElement[*pageItem, uint64]
	displayScale float32

	doc          *Doc
	docGen       int
	nextKey      uint64
	renderGen    int
	visFirst     int
	visLast      int
	cache        map[int]*cachedPage
	cacheBytes   int64
	workerBusy   bool
	closed       bool
	cancelOpen   func()
	cancelRender func()
	stopDebounce func()
}

// View displays a PDF natively on desktop with virtualized pages, on-demand
// HTTP Range reading, and a bounded 32 MiB bitmap cache.
func View(act state.Actions, opts Options) {
	c := ui.Current()
	v := &viewer{
		c:            c,
		act:          act,
		rpc:          act.Scope(),
		opts:         opts,
		phase:        ui.NewSignal(phaseOpening),
		errMsg:       ui.NewSignal(""),
		errPassword:  ui.NewSignal(false),
		errRetryable: ui.NewSignal(false),
		pages:        ui.NewSignalFunc([]*pageItem(nil), nil),
		curPage:      ui.NewSignal(1),
		editingPage:  ui.NewSignal(false),
		pageDraft:    ui.NewSignal(""),
		pageFocus:    ui.NewSignal(false),
		fitWidth:     ui.NewSignal(true),
		manualZoom:   ui.NewSignal(1.0),
		viewWidth:    ui.NewSignal[float32](600),
		maxPtW:       ui.NewSignal[float64](0),
		displayScale: 1,
		visLast:      1,
		cache:        map[int]*cachedPage{},
		cancelOpen:   func() {},
		cancelRender: func() {},
		stopDebounce: func() {},
	}
	v.effectiveZoom = ui.NewMemo(func() float64 {
		if !v.fitWidth.Get() {
			return v.manualZoom.Get()
		}
		mw := v.maxPtW.Get()
		if mw <= 0 {
			return 1.0
		}
		avail := max(120.0, float64(v.viewWidth.Get())-2*pageMarginH)
		return clampZoom(avail / (mw * ptToDIP))
	})

	ui.OnCleanup(v.cleanup)

	// Open initially and reload whenever the file version changes, keeping the
	// current page as closely as possible.
	ui.Watch(opts.Version, func(ver, prev int) {
		keepPage := 0
		if v.phase.Peek() == phaseReady {
			keepPage = max(0, v.curPage.Peek()-1)
		}
		v.open(keepPage)
	})

	// Debounce zoom and width changes so old bitmaps stretch immediately and
	// re-render cleanly 120 ms after zooming stops.
	ui.Watch(v.effectiveZoom.Get, func(z, prev float64) {
		if prev == 0 || v.phase.Peek() != phaseReady {
			return
		}
		v.scheduleRerender()
	})

	ui.Watch(v.pageFocus.Get, func(focused, prev bool) {
		if prev && !focused && v.editingPage.Peek() {
			v.editingPage.Set(false)
			v.pageDraft.Set("")
		}
	})

	v.renderUI()
}

func clampZoom(z float64) float64 {
	return math.Max(minZoom, math.Min(maxZoom, z))
}

func (v *viewer) cleanup() {
	v.closed = true
	v.docGen++
	v.renderGen++
	v.stopDebounce()
	v.cancelOpen()
	v.cancelRender()
	v.clearCache()
	if v.doc != nil {
		d := v.doc
		v.doc = nil
		go d.Close()
	}
}

func (v *viewer) clearCache() {
	for k := range v.cache {
		delete(v.cache, k)
	}
	v.cacheBytes = 0
}

func (v *viewer) open(keepPage int) {
	v.docGen++
	v.renderGen++
	v.stopDebounce()
	v.cancelOpen()
	v.cancelRender()
	v.workerBusy = false
	v.clearCache()
	if v.doc != nil {
		old := v.doc
		v.doc = nil
		go old.Close()
	}

	v.phase.Set(phaseOpening)
	v.errMsg.Set("")
	v.errPassword.Set(false)
	v.errRetryable.Set(false)

	gen := v.docGen
	hub := v.act.Hub()
	fullURL := hub.URL + ui.Untrack(v.opts.Src)
	var opened *Doc

	v.cancelOpen = v.rpc.Do(func(ctx context.Context) error {
		src, err := OpenRangeSource(ctx, hub.HTTP, fullURL)
		if err != nil {
			return err
		}
		doc, err := Open(ctx, src)
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			doc.Close()
			return ctx.Err()
		}
		opened = doc
		return nil
	}, func(err error) {
		if v.closed || gen != v.docGen {
			if opened != nil {
				go opened.Close()
			}
			return
		}
		if err != nil {
			v.showError(err)
			return
		}
		sizes := opened.Pages()
		if len(sizes) == 0 {
			go opened.Close()
			v.showError(errors.New("PDF 没有页面"))
			return
		}
		v.doc = opened
		items := make([]*pageItem, len(sizes))
		maxW := 0.0
		for i, sz := range sizes {
			v.nextKey++
			if sz.Width > maxW {
				maxW = sz.Width
			}
			items[i] = &pageItem{
				key:    v.nextKey,
				index:  i,
				size:   ui.NewSignal(sz),
				bitmap: ui.NewSignalFunc[*ui.Bitmap](nil, nil),
			}
		}
		target := min(max(0, keepPage), len(items)-1)
		v.maxPtW.Set(maxW)
		v.pages.Set(items)
		v.curPage.Set(target + 1)
		v.visFirst = target
		v.visLast = min(len(items), target+1)
		v.phase.Set(phaseReady)
		if target > 0 {
			v.c.Post(func() {
				if v.list != nil && !v.closed && gen == v.docGen {
					v.list.ScrollTo(target, s.Start)
				}
			})
		}
		v.c.Post(v.pumpRender)
	})
}

func (v *viewer) showError(err error) {
	v.errPassword.Set(errors.Is(err, ErrPassword))
	v.errRetryable.Set(errors.Is(err, ErrWorkerExited))
	v.errMsg.Set(err.Error())
	v.phase.Set(phaseError)
}

func (v *viewer) retry() {
	keep := max(0, v.curPage.Peek()-1)
	v.open(keep)
}

func (v *viewer) scheduleRerender() {
	v.renderGen++
	v.stopDebounce()
	gen := v.renderGen
	v.stopDebounce = v.c.After(zoomDebounce, func() {
		if v.closed || gen != v.renderGen {
			return
		}
		v.pumpRender()
	})
}

func (v *viewer) onVisible(first, last int) {
	if v.closed || v.phase.Peek() != phaseReady {
		return
	}
	pages := v.pages.Peek()
	if len(pages) == 0 {
		return
	}
	first = max(0, min(first, len(pages)-1))
	last = max(first+1, min(last, len(pages)))
	v.visFirst, v.visLast = first, last
	v.curPage.Set(first + 1)
	v.pumpRender()
}

func (v *viewer) nextPageToRender() int {
	pages := v.pages.Peek()
	n := len(pages)
	if n == 0 {
		return -1
	}
	lo := max(0, v.visFirst-1)
	hi := min(n-1, v.visLast)
	center := (v.visFirst + v.visLast - 1) / 2
	best := -1
	bestScore := math.MaxInt
	for i := lo; i <= hi; i++ {
		if entry := v.cache[i]; entry != nil && entry.gen == v.renderGen {
			continue
		}
		dist := i - center
		if dist < 0 {
			dist = -dist
		}
		// Prefer visible pages strictly ahead of +/-1 overscan pages.
		score := dist
		if i < v.visFirst || i >= v.visLast {
			score += n + 1
		}
		if score < bestScore {
			bestScore = score
			best = i
		}
	}
	return best
}

func (v *viewer) renderPixels(sz PageSize, zoom, scale float64) (int, int) {
	w := int(math.Round(sz.Width * ptToDIP * zoom * scale))
	h := int(math.Round(sz.Height * ptToDIP * zoom * scale))
	if w > MaxRenderSide || h > MaxRenderSide {
		if w >= h {
			h = max(1, h*MaxRenderSide/w)
			w = MaxRenderSide
		} else {
			w = max(1, w*MaxRenderSide/h)
			h = MaxRenderSide
		}
	}
	return max(1, w), max(1, h)
}

func (v *viewer) pumpRender() {
	if v.closed || v.workerBusy || v.doc == nil || v.phase.Peek() != phaseReady {
		return
	}
	idx := v.nextPageToRender()
	if idx < 0 {
		return
	}
	zoom := v.effectiveZoom.Peek()
	scale := max(1.0, float64(v.displayScale))
	doc := v.doc
	docGen := v.docGen
	rGen := v.renderGen
	v.workerBusy = true

	var (
		img        *image.RGBA
		actualSize PageSize
	)
	v.cancelRender = v.rpc.Do(func(ctx context.Context) error {
		sz, err := doc.PageSize(ctx, idx)
		if err != nil {
			return err
		}
		actualSize = sz
		pxW, pxH := v.renderPixels(sz, zoom, scale)
		img, err = doc.Render(ctx, idx, pxW, pxH)
		return err
	}, func(err error) {
		v.workerBusy = false
		if v.closed || docGen != v.docGen {
			return
		}
		if err != nil {
			if errors.Is(err, ErrWorkerExited) {
				v.showError(err)
			}
			return
		}
		pages := v.pages.Peek()
		if idx < len(pages) && actualSize != pages[idx].size.Peek() {
			pages[idx].size.Set(actualSize)
			if actualSize.Width > v.maxPtW.Peek() {
				v.maxPtW.Set(actualSize.Width)
			}
		}
		// Discard stale results produced before a zoom or scale change.
		if rGen != v.renderGen {
			v.c.Post(v.pumpRender)
			return
		}
		v.storeBitmap(idx, img, rGen)
		if onPageRendered != nil {
			onPageRendered(idx)
		}
		v.c.Post(v.pumpRender)
	})
}

func (v *viewer) storeBitmap(idx int, img *image.RGBA, gen int) {
	pages := v.pages.Peek()
	if idx < 0 || idx >= len(pages) {
		return
	}
	bm := ui.NewBitmap(img)
	size := int64(len(img.Pix))
	if prev, ok := v.cache[idx]; ok {
		v.cacheBytes -= prev.bytes
	}
	v.cache[idx] = &cachedPage{bmp: bm, bytes: size, gen: gen}
	v.cacheBytes += size
	pages[idx].bitmap.Set(bm)

	center := (v.visFirst + v.visLast - 1) / 2
	for v.cacheBytes > maxBitmapBytes {
		farIdx := -1
		farDist := -1
		for k := range v.cache {
			// Visible pages are never evicted; otherwise two large visible
			// pages would evict and re-render each other in a loop.
			if k == idx || (k >= v.visFirst && k < v.visLast) {
				continue
			}
			d := k - center
			if d < 0 {
				d = -d
			}
			if d > farDist {
				farDist = d
				farIdx = k
			}
		}
		if farIdx < 0 {
			break
		}
		v.cacheBytes -= v.cache[farIdx].bytes
		delete(v.cache, farIdx)
		pages[farIdx].bitmap.Set(nil)
	}
}

func (v *viewer) pageDIPWidth(sz PageSize) float32 {
	return float32(math.Round(sz.Width * ptToDIP * v.effectiveZoom.Get()))
}

func (v *viewer) pageDIPHeight(sz PageSize) float32 {
	return float32(math.Round(sz.Height * ptToDIP * v.effectiveZoom.Get()))
}

func (v *viewer) zoomIn() {
	cur := v.effectiveZoom.Peek()
	next := maxZoom
	for _, step := range zoomSteps {
		if step > cur+0.01 {
			next = step
			break
		}
	}
	v.fitWidth.Set(false)
	v.manualZoom.Set(next)
}

func (v *viewer) zoomOut() {
	cur := v.effectiveZoom.Peek()
	next := minZoom
	for i := len(zoomSteps) - 1; i >= 0; i-- {
		if zoomSteps[i] < cur-0.01 {
			next = zoomSteps[i]
			break
		}
	}
	v.fitWidth.Set(false)
	v.manualZoom.Set(next)
}

func (v *viewer) setFitWidth() {
	v.fitWidth.Set(true)
}

func (v *viewer) submitPage() {
	raw := strings.TrimSpace(v.pageDraft.Peek())
	v.editingPage.Set(false)
	v.pageDraft.Set("")
	v.pageFocus.Set(false)
	n, err := strconv.Atoi(raw)
	pages := v.pages.Peek()
	if err != nil || len(pages) == 0 {
		return
	}
	n = max(1, min(n, len(pages)))
	v.curPage.Set(n)
	if v.list != nil {
		v.list.ScrollTo(n-1, s.Start)
	}
	v.onVisible(n-1, min(len(pages), n))
}

func (v *viewer) renderUI() {
	ui.DynamicOn(v.phase.Get, func(p uint8) {
		switch p {
		case phaseOpening:
			ui.Column().Style(stateBox).Children(func() {
				icon.Of(icon.FileText, 24).Style(s.Opacity(0.5))
				ui.Text("正在打开…").Style(stateText)
			})
		case phaseError:
			v.errorView()
		case phaseReady:
			v.readyView()
		}
	})
}

func (v *viewer) errorView() {
	msg := v.errMsg.Peek()
	if v.errPassword.Peek() {
		panes.Empty(icon.Lock, msg, v.opts.FallbackLabel, v.opts.Fallback)
		return
	}
	if v.errRetryable.Peek() {
		ui.Column().Style(stateBox).Children(func() {
			icon.Of(icon.CircleAlert, 24).Style(s.Opacity(0.6))
			ui.Text(msg).Style(stateText)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(v.retry)
				if v.opts.FallbackLabel != "" {
					ui.Button(v.opts.FallbackLabel).Style(theme.Outline, theme.ButtonXS).OnClick(v.opts.Fallback)
				}
			})
		})
		return
	}
	panes.Empty(icon.FileQuestionMark, "无法预览此文件。\n"+msg, v.opts.FallbackLabel, v.opts.Fallback)
}

func (v *viewer) readyView() {
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		v.toolbar()
		v.pageList()
	})
}

func (v *viewer) toolbar() {
	ui.Row().Style(toolbarStyle).Children(func() {
		ui.Show(v.editingPage.Get, func() {
			var input ui.Element
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.TextInput(v.pageDraft).
					Placeholder(func() string { return strconv.Itoa(v.curPage.Get()) }).
					OnSubmit(v.submitPage).
					FocusBind(v.pageFocus, true).
					Label("输入页码").
					Style(pageField).
					Ref(&input)
				ui.Text(func() string { return fmt.Sprintf("/ %d", len(v.pages.Get())) }).Style(tnum)
			})
			v.c.Post(func() { input.Focus() })
		}, func() {
			ui.ButtonBase().Style(pagePill).Label("页码").Tooltip("点击输入页码跳转").OnClick(func() {
				v.pageDraft.Set("")
				v.editingPage.Set(true)
			}).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d / %d", v.curPage.Get(), len(v.pages.Get())) }).Style(tnum)
			})
		})

		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Margin(0, 0, 0, s.AutoMargin)).Children(func() {
			ui.ButtonBase().Style(toolButton).Label("缩小").Tooltip("缩小").
				Disabled(func() bool { return v.effectiveZoom.Get() <= minZoom+0.001 }).
				OnClick(v.zoomOut).
				Children(func() { icon.Of(icon.ZoomOut, 14) })
			ui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(v.effectiveZoom.Get()*100))) }).Style(zoomLabel)
			ui.ButtonBase().Style(toolButton).Label("放大").Tooltip("放大").
				Disabled(func() bool { return v.effectiveZoom.Get() >= maxZoom-0.001 }).
				OnClick(v.zoomIn).
				Children(func() { icon.Of(icon.ZoomIn, 14) })
			ui.ButtonBase().Style(s.Dynamic(func() s.Attr {
				if v.fitWidth.Get() {
					return toolButtonActive
				}
				return toolButton
			})).Label("适合宽度").Tooltip("适合宽度").
				OnClick(v.setFitWidth).
				Children(func() {
					icon.Of(icon.Maximize2, 14)
					ui.Text("适合宽度")
				})
		})
	})
}

func (v *viewer) pageList() {
	ui.Box().Style(canvasBox).Draw(func(p *ui.Painter, _ ui.Rect) {
		if sc := p.Scale(); sc > 0 && math.Abs(float64(sc-v.displayScale)) > 0.05 {
			v.displayScale = sc
			v.c.Post(v.scheduleRerender)
		}
	}).Children(func() {
		rowWidth := func() float64 {
			mw := v.maxPtW.Get() * ptToDIP * v.effectiveZoom.Get()
			return max(float64(v.viewWidth.Get()), mw+2*pageMarginH)
		}
		v.list = ui.List(v.pages, func(p *pageItem) uint64 { return p.key }, func(p *pageItem, _ ui.ListRow) {
			ui.Column().Style(pageRow, s.Align(func() s.Alignment {
				if v.maxPtW.Get()*ptToDIP*v.effectiveZoom.Get()+2*pageMarginH > float64(v.viewWidth.Get())+1 {
					return s.Start
				}
				return s.Center
			})).Children(func() {
				w := func() float32 { return v.pageDIPWidth(p.size.Get()) }
				h := func() float32 { return v.pageDIPHeight(p.size.Get()) }
				ui.Box().Label(fmt.Sprintf("第 %d 页", p.index+1)).Style(
					pageBox,
					s.Width(w),
					s.Height(h),
					s.Background(func() s.Color {
						if p.bitmap.Get() != nil {
							return paperBg
						}
						return theme.Muted
					}),
				).Children(func() {
					ui.Show(func() bool { return p.bitmap.Get() != nil }, func() {
						ui.Image(func() ui.ImageSource {
							if bm := p.bitmap.Get(); bm != nil {
								return bm
							}
							return nil
						}).Fit(ui.FillBox).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				})
			})
		}).Overscan(1).RowWidth(rowWidth).OnWidth(func(w float32) {
			if w > 0 && w != v.viewWidth.Peek() {
				v.c.Post(func() { v.viewWidth.Set(w) })
			}
		}).Label("PDF预览").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))

		v.list.Keep(func() []int {
			first, last := v.list.Visible()
			if first != v.visFirst || last != v.visLast {
				v.c.Post(func() { v.onVisible(first, last) })
			}
			return nil
		})
	})
}

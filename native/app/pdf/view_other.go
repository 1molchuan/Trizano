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
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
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

// maxMetaBytes caps cached per-page text and link metadata outside the viewport.
var maxMetaBytes int64 = 8 << 20

// onPageRendered is set by tests to count completed page renders.
var onPageRendered func(pageIndex int)

var zoomSteps = []float64{0.25, 0.5, 0.75, 1.0, 1.25, 1.5, 2.0, 2.5, 3.0, 4.0}

const (
	phaseOpening uint8 = iota
	phaseReady
	phasePassword
	phaseError
)

var (
	// toolbarStyle and toolButton are mirrored in native/app/docx/view_other.go
	// so PDF and Word previews share the same compact top bar; keep them in sync.
	toolbarStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
		s.Padding(4, 8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider),
		s.Background(theme.Sidebar.Alpha(0.5)), theme.TextXS, s.TextColor(s.Palette.TextMuted),
		s.Overflow(s.Clip),
	)
	tnum       = s.FontFeatures("tnum")
	toolButton = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Height(24),
		s.Padding(0, 5), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer), s.NoShrink(true),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
	)
	toolButtonActive = s.Of(
		toolButton, s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text),
	)
	pagePill = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Height(24), s.Padding(0, 6),
		s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background), s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer), s.NoShrink(true),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)),
	)
	pageField = s.Of(
		s.Width(44), s.Height(24), s.MinHeight(0), s.Padding(0, 5),
		s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Focus),
		s.Background(s.Palette.Background), theme.TextXS, s.TextAlign(s.End), tnum,
	)
	zoomLabel = s.Of(s.Width(36), s.TextAlign(s.Center), s.NoShrink(true), tnum)
	canvasBox = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(s.Fill), s.Background(theme.Sidebar))
	pageRow   = s.Of(s.Width(s.Fill), s.Padding(pageGap/2, pageMarginH))
	pageBox   = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.ShadowCard, s.Overflow(s.Clip))
	stateBox  = s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24), theme.TextSM, s.TextColor(s.Palette.TextMuted))
	stateText = s.TextAlign(s.Center)
	paperBg   = s.Hex("#ffffff")

	passCard = s.Of(
		s.Width(320), s.Padding(20), s.Gap(12), s.Align(s.Center),
		s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Divider),
		s.Background(theme.Card), theme.ShadowPanelSM,
	)
	passInput = s.Of(
		s.Width(s.Fill), s.Height(30), s.MinHeight(0), s.Padding(0, 10),
		s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background), theme.TextSM, s.TextColor(s.Palette.Text),
		s.Focused(s.BorderColor(s.Palette.Focus)),
	)
	passErrText = s.Of(theme.TextXS, s.TextColor(theme.DestructiveForeground))
	urlPill     = s.Of(
		s.Position(s.Absolute), s.Bottom(8), s.Left(8), s.MaxWidth(480),
		s.Padding(3, 8), s.Radius(theme.RadiusSM),
		s.BorderWidth(1), s.BorderColor(theme.Divider),
		s.Background(theme.Popover.Alpha(0.94)), theme.TextXS,
		s.TextColor(s.Palette.TextMuted), s.MaxLines(1), theme.ShadowPanelSM,
	)
)

type pageItem struct {
	key    uint64
	index  int
	size   *ui.Signal[PageSize]
	bitmap *ui.Signal[*ui.Bitmap]
	el     ui.Element
}

type cachedPage struct {
	bmp   *ui.Bitmap
	bytes int64
	gen   int
}

type cachedMeta struct {
	text   *PageText
	links  []PageLink
	bytes  int64
	failed bool
}

// Per-window viewer registry so keys.Handle callbacks (invoked by keys.Dispatch
// or the command palette) always act on the focused PDF viewer when multiple
// PDFs are open side by side.
var (
	pdfViewers    = map[*ui.Context][]*viewer{}
	lastActivePDF = map[*ui.Context]*viewer{}
)

func activePDFViewer(c *ui.Context) *viewer {
	for _, v := range pdfViewers[c] {
		if v.phase.Peek() == phaseReady && v.rootEl.Valid() && v.rootEl.FocusWithin() {
			return v
		}
	}
	if v := lastActivePDF[c]; v != nil && !v.closed && v.phase.Peek() == phaseReady {
		return v
	}
	return nil
}

func (v *viewer) markActive() {
	lastActivePDF[v.c] = v
}

func (v *viewer) unregisterViewer() {
	list := pdfViewers[v.c]
	for i, o := range list {
		if o == v {
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(pdfViewers, v.c)
	} else {
		pdfViewers[v.c] = list
	}
	if lastActivePDF[v.c] == v {
		delete(lastActivePDF, v.c)
	}
}

type textPos struct {
	page int
	char int
}

type docSearchHit struct {
	page  int
	start int
	count int
	rects []NormRect
}

type viewer struct {
	c    *ui.Context
	act  state.Actions
	rpc  state.Scope
	opts Options

	phase     *ui.Signal[uint8]
	errMsg    *ui.Signal[string]
	passDraft *ui.Signal[string]
	passErr   *ui.Signal[string]
	password  string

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

	// Bookmarks / TOC state.
	hasBookmarks *ui.Signal[bool]
	tocOpen      *ui.Signal[bool]
	tocLoading   *ui.Signal[bool]
	tocLoaded    bool
	tocErr       *ui.Signal[string]
	tocRoots     *ui.Signal[[]*tocNode]
	tocExpanded  *ui.Signal[int] // version bump when expand/collapse changes
	tocWidth     *ui.Signal[float32]
	tocBaseW     float32

	// Search state.
	searchOpen    *ui.Signal[bool]
	searchQuery   *ui.Signal[string]
	searchCase    *ui.Signal[bool]
	searchStatus  *ui.Signal[string]
	searchErr     *ui.Signal[string]
	searchCount   *ui.Signal[int]
	searchActive  int
	searchCapped  bool
	searchHits    []docSearchHit
	searchByPage  map[int]hitRange // page -> [start, end) slice into searchHits
	searchPending []int
	searchGen     int
	searchBusy    bool
	cancelSearch  func()
	searchInput   ui.Element

	// Selection & pointer interaction state.
	selAnchor        textPos
	selFocus         textPos
	hasSel           bool
	dragging         bool
	dragMoved        bool
	keepSelOnRelease bool
	dragScrolling    bool
	pressPt          ui.Point
	dragWinPt        ui.Point
	pressLink        *PageLink
	stopDragScroll   func()
	hoverCur         *ui.Signal[s.CursorShape]
	hoverURL         *ui.Signal[string]

	rootEl       ui.Element
	list         *ui.ListElement[*pageItem, uint64]
	displayScale float32

	doc          *Doc
	docGen       int
	nextKey      uint64
	renderGen    int
	visFirst     int
	visLast      int
	pinnedPage   int // >= 0 keeps explicit jump target as curPage while it stays in [visFirst, visLast)
	cache        map[int]*cachedPage
	cacheBytes   int64
	metaCache    map[int]*cachedMeta
	metaLoading  map[int]bool
	metaBytes    int64
	workerBusy   bool
	closed       bool
	cancelOpen   func()
	cancelRender func()
	cancelTOC    func()
	stopDebounce func()
}

// View mounts the native PDF viewer with virtualized pages, text selection,
// search, table of contents, links, password prompt, and keyboard shortcuts.
func View(act state.Actions, opts Options) {
	c := ui.Current()
	v := &viewer{
		c:              c,
		act:            act,
		rpc:            act.Scope(),
		opts:           opts,
		phase:          ui.NewSignal(phaseOpening),
		errMsg:         ui.NewSignal(""),
		passDraft:      ui.NewSignal(""),
		passErr:        ui.NewSignal(""),
		pages:          ui.NewSignalFunc([]*pageItem(nil), nil),
		curPage:        ui.NewSignal(1),
		editingPage:    ui.NewSignal(false),
		pageDraft:      ui.NewSignal(""),
		pageFocus:      ui.NewSignal(false),
		fitWidth:       ui.NewSignal(true),
		manualZoom:     ui.NewSignal(1.0),
		viewWidth:      ui.NewSignal[float32](600),
		maxPtW:         ui.NewSignal[float64](0),
		hasBookmarks:   ui.NewSignal(false),
		tocOpen:        ui.NewSignal(false),
		tocLoading:     ui.NewSignal(false),
		tocErr:         ui.NewSignal(""),
		tocRoots:       ui.NewSignalFunc([]*tocNode(nil), nil),
		tocExpanded:    ui.NewSignal(0),
		tocWidth:       ui.NewSignal(tocDefaultWidth),
		tocBaseW:       tocDefaultWidth,
		searchOpen:     ui.NewSignal(false),
		searchQuery:    ui.NewSignal(""),
		searchCase:     ui.NewSignal(false),
		searchStatus:   ui.NewSignal(""),
		searchErr:      ui.NewSignal(""),
		searchCount:    ui.NewSignal(0),
		searchActive:   -1,
		searchByPage:   map[int]hitRange{},
		stopDragScroll: func() {},
		hoverCur:       ui.NewSignal(s.CursorDefault),
		hoverURL:       ui.NewSignal(""),
		displayScale:   1,
		visLast:        1,
		pinnedPage:     -1,
		cache:          map[int]*cachedPage{},
		metaCache:      map[int]*cachedMeta{},
		metaLoading:    map[int]bool{},
		cancelOpen:     func() {},
		cancelRender:   func() {},
		cancelSearch:   func() {},
		cancelTOC:      func() {},
		stopDebounce:   func() {},
	}
	pdfViewers[c] = append(pdfViewers[c], v)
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

	// Register customizable PDF shortcuts with the window keymap. Each handler
	// routes to activePDFViewer(c) so side-by-side PDFs act on the focused one.
	onActive := func(fn func(*viewer)) func() {
		return func() {
			if target := activePDFViewer(c); target != nil {
				fn(target)
			}
		}
	}
	keys.Handle(keys.PDFFind, onActive((*viewer).openSearch))
	keys.Handle(keys.PDFPageDown, onActive(func(t *viewer) { t.stepPage(1) }))
	keys.Handle(keys.PDFPageUp, onActive(func(t *viewer) { t.stepPage(-1) }))
	keys.Handle(keys.PDFScrollDown, onActive(func(t *viewer) { t.scrollViewport(0.85) }))
	keys.Handle(keys.PDFScrollUp, onActive(func(t *viewer) { t.scrollViewport(-0.85) }))
	keys.Handle(keys.PDFHome, onActive(func(t *viewer) { t.jumpToPage(0) }))
	keys.Handle(keys.PDFEnd, onActive(func(t *viewer) {
		if n := len(t.pages.Peek()); n > 0 {
			t.jumpToPage(n - 1)
		}
	}))
	keys.Handle(keys.PDFZoomIn, onActive((*viewer).zoomIn))
	keys.Handle(keys.PDFZoomOut, onActive((*viewer).zoomOut))
	keys.Handle(keys.PDFZoomFit, onActive((*viewer).setFitWidth))

	// Open initially and reload whenever the file version changes, keeping the
	// current page and any in-memory password already entered for this viewer.
	ui.Watch(opts.Version, func(ver, prev int) {
		keepPage := 0
		if v.phase.Peek() == phaseReady {
			keepPage = max(0, v.curPage.Peek()-1)
		}
		v.passDraft.Set("")
		v.passErr.Set("")
		v.open(keepPage, v.password)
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

	ui.Watch(v.searchQuery.Get, func(q, prev string) {
		if v.searchOpen.Peek() && v.phase.Peek() == phaseReady {
			v.startSearch()
		}
	})

	ui.Watch(v.searchCase.Get, func(cs, prev bool) {
		if v.searchOpen.Peek() && v.phase.Peek() == phaseReady {
			v.startSearch()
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
	v.searchGen++
	v.stopDebounce()
	v.stopDragAutoScroll()
	v.cancelOpen()
	v.cancelRender()
	v.cancelSearch()
	v.cancelTOC()
	v.password = ""
	v.passDraft.Set("")
	v.unregisterViewer()
	v.clearCache()
	v.clearMetaCache()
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

func (v *viewer) clearMetaCache() {
	for k := range v.metaCache {
		delete(v.metaCache, k)
	}
	for k := range v.metaLoading {
		delete(v.metaLoading, k)
	}
	v.metaBytes = 0
}

func (v *viewer) open(keepPage int, password string) {
	v.docGen++
	v.renderGen++
	v.searchGen++
	v.stopDebounce()
	v.stopDragAutoScroll()
	v.cancelOpen()
	v.cancelRender()
	v.cancelSearch()
	v.cancelTOC()
	v.workerBusy = false
	v.searchBusy = false
	v.clearCache()
	v.clearMetaCache()
	v.clearSelection()
	v.resetSearchState()
	v.tocLoaded = false
	v.tocOpen.Set(false)
	v.tocLoading.Set(false)
	v.tocErr.Set("")
	v.tocRoots.Set(nil)
	v.hasBookmarks.Set(false)
	v.hoverURL.Set("")
	v.hoverCur.Set(s.CursorDefault)
	if v.doc != nil {
		old := v.doc
		v.doc = nil
		go old.Close()
	}

	v.phase.Set(phaseOpening)
	v.errMsg.Set("")

	gen := v.docGen
	hub := v.act.Hub()
	fullURL := hub.URL + ui.Untrack(v.opts.Src)
	var opened *Doc

	v.cancelOpen = v.rpc.Do(func(ctx context.Context) error {
		src, err := OpenRangeSource(ctx, hub.HTTP, fullURL)
		if err != nil {
			return err
		}
		doc, err := OpenWithPassword(ctx, src, password)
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
			if errors.Is(err, ErrPassword) {
				v.password = ""
				if password != "" {
					v.passErr.Set("密码不对")
				} else {
					v.passErr.Set("")
				}
				v.phase.Set(phasePassword)
				return
			}
			v.showError(err)
			return
		}
		v.password = password
		v.passDraft.Set("")
		v.passErr.Set("")
		sizes := opened.Pages()
		if len(sizes) == 0 {
			go opened.Close()
			v.showError(errors.New("PDF 没有页面"))
			return
		}
		v.doc = opened
		v.hasBookmarks.Set(opened.HasBookmarks())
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
		v.pinnedPage = -1
		v.phase.Set(phaseReady)
		if target > 0 {
			v.c.Post(func() {
				if !v.closed && gen == v.docGen {
					v.list.ScrollTo(target, s.Start)
				}
			})
		}
		v.c.Post(v.pumpRender)
	})
}

func (v *viewer) submitPassword() {
	pw := v.passDraft.Peek()
	if pw == "" {
		v.passErr.Set("请输入密码")
		return
	}
	v.passErr.Set("")
	v.open(0, pw)
}

func (v *viewer) showError(err error) {
	v.errMsg.Set(err.Error())
	v.phase.Set(phaseError)
}

func (v *viewer) retry() {
	keep := max(0, v.curPage.Peek()-1)
	v.open(keep, v.password)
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
	if v.pinnedPage >= first && v.pinnedPage < last {
		v.curPage.Set(v.pinnedPage + 1)
	} else {
		v.pinnedPage = -1
		v.curPage.Set(first + 1)
	}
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
	if v.closed || v.workerBusy || v.phase.Peek() != phaseReady {
		return
	}
	idx := v.nextPageToRender()
	if idx < 0 {
		// Once visible bitmaps are ready, lazily fetch text & links for visible pages.
		v.ensureVisibleMeta()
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
			if !errors.Is(err, context.Canceled) {
				v.showError(err)
			}
			return
		}
		pages := v.pages.Peek()
		if actualSize != pages[idx].size.Peek() {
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

func (v *viewer) ensureVisibleMeta() {
	for i := v.visFirst; i < v.visLast; i++ {
		v.ensurePageMeta(i)
	}
}

func (v *viewer) ensurePageMeta(idx int) {
	if v.closed {
		return
	}
	if _, ok := v.metaCache[idx]; ok || v.metaLoading[idx] {
		return
	}
	doc := v.doc
	docGen := v.docGen
	v.metaLoading[idx] = true
	var (
		pt    *PageText
		links []PageLink
	)
	v.rpc.Do(func(ctx context.Context) error {
		var err error
		pt, err = doc.PageText(ctx, idx)
		if err != nil {
			return err
		}
		links, err = doc.PageLinks(ctx, idx)
		return err
	}, func(err error) {
		delete(v.metaLoading, idx)
		if v.closed || docGen != v.docGen {
			return
		}
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				// Record failure so hover/pointer events do not re-fetch this page in a loop,
				// and surface a non-blocking toast so the rendered pages stay visible.
				v.metaCache[idx] = &cachedMeta{failed: true}
				toast.Show(v.c, toast.Toast{
					Title:       fmt.Sprintf("第 %d 页的文字无法读取", idx+1),
					Description: toast.Message(err),
					Tone:        toast.Error,
				})
			}
			return
		}
		v.storeMeta(idx, pt, links)
	})
}

func (v *viewer) storeMeta(idx int, pt *PageText, links []PageLink) {
	var sz int64
	if pt != nil {
		sz += int64(len(pt.Chars)) * 24
	}
	for _, lk := range links {
		sz += int64(len(lk.URL)) + int64(len(lk.Rects))*16 + 32
	}
	if prev, ok := v.metaCache[idx]; ok {
		v.metaBytes -= prev.bytes
	}
	v.metaCache[idx] = &cachedMeta{text: pt, links: links, bytes: sz}
	v.metaBytes += sz
	v.evictMeta(idx)
}

func (v *viewer) evictMeta(keepIdx int) {
	center := (v.visFirst + v.visLast - 1) / 2
	for v.metaBytes > maxMetaBytes {
		farIdx := -1
		farDist := -1
		for k := range v.metaCache {
			// Keep visible pages and any page covered by the active text selection
			// so scrolling away before copying never drops selected text.
			if k == keepIdx || (k >= v.visFirst && k < v.visLast) || v.isSelectedPage(k) {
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
		v.metaBytes -= v.metaCache[farIdx].bytes
		delete(v.metaCache, farIdx)
	}
}

func (v *viewer) storeBitmap(idx int, img *image.RGBA, gen int) {
	pages := v.pages.Peek()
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

func (v *viewer) jumpToPage(idx int) {
	pages := v.pages.Peek()
	if len(pages) == 0 {
		return
	}
	idx = max(0, min(idx, len(pages)-1))
	v.pinnedPage = idx
	v.curPage.Set(idx + 1)
	v.list.ScrollTo(idx, s.Start)
	v.onVisible(idx, min(len(pages), idx+1))
}

func (v *viewer) stepPage(delta int) {
	v.jumpToPage(v.curPage.Peek() - 1 + delta)
}

func (v *viewer) scrollViewport(fraction float32) {
	v.pinnedPage = -1
	v.list.ScrollBy(v.list.Bounds().H * fraction)
}

func (v *viewer) submitPage() {
	raw := strings.TrimSpace(v.pageDraft.Peek())
	v.editingPage.Set(false)
	v.pageDraft.Set("")
	v.pageFocus.Set(false)
	if v.rootEl.Valid() {
		v.rootEl.Focus()
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return
	}
	v.jumpToPage(n - 1)
}

// handleKey runs viewer-local keys (Ctrl/Cmd+C copy, Esc close search) and
// hands all other keys to keys.Dispatch (aligned with native/app/editor/mount.go).
// Single-stroke customizable commands (PDFFind, PDFPageDown/Up, PDFScrollDown/Up,
// PDFHome/End, PDFZoomIn/Out/Fit) therefore flow through the single keys.Handle
// table: OnKey consumes the key before keys.Root's window shortcuts so each
// press fires once, and user rebindings or command-palette calls take effect
// through the same handlers.
func (v *viewer) handleKey(ev ui.KeyEvent) bool {
	if v.phase.Peek() != phaseReady {
		return false
	}
	if ev.Mods == ui.Cmd && ev.Key == ui.KeyC && !v.c.FocusTakesText() && v.hasSel {
		v.copySelection()
		return true
	}
	if ev.Key == ui.KeyEscape && v.searchOpen.Peek() {
		v.closeSearch()
		return true
	}
	return keys.Dispatch(ev)
}

func (v *viewer) renderUI() {
	ui.DynamicOn(v.phase.Get, func(p uint8) {
		switch p {
		case phaseOpening:
			ui.Column().Style(stateBox).Children(func() {
				icon.Of(icon.FileText, 24).Style(s.Opacity(0.5))
				ui.Text("正在打开…").Style(stateText)
			})
		case phasePassword:
			v.passwordView()
		case phaseError:
			v.errorView()
		case phaseReady:
			v.readyView()
		}
	})
}

func (v *viewer) passwordView() {
	ui.Column().Style(stateBox).Children(func() {
		ui.Column().Style(passCard).Children(func() {
			icon.Of(icon.Lock, 24).Style(s.Opacity(0.75))
			ui.Text("此 PDF 受密码保护").Style(theme.TextSM, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			ui.TextInput(v.passDraft).
				Password(true).
				Placeholder("请输入密码").
				OnSubmit(v.submitPassword).
				AutoFocus().
				Label("PDF 密码").
				Style(passInput)
			ui.Show(func() bool { return v.passErr.Get() != "" }, func() {
				ui.Text(v.passErr.Get).Style(passErrText)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("打开").Style(theme.Primary, theme.ButtonXS).OnClick(v.submitPassword)
				ui.Button(v.opts.FallbackLabel).Style(theme.Outline, theme.ButtonXS).OnClick(v.opts.Fallback)
			})
		})
	})
}

func (v *viewer) errorView() {
	msg := v.errMsg.Peek()
	ui.Column().Style(stateBox).Children(func() {
		icon.Of(icon.FileQuestionMark, 24).Style(s.Opacity(0.6))
		ui.Text("无法预览此文件。\n" + msg).Style(stateText)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(v.retry)
			ui.Button(v.opts.FallbackLabel).Style(theme.Outline, theme.ButtonXS).OnClick(v.opts.Fallback)
		})
	})
}

func (v *viewer) readyView() {
	root := ui.Column().
		Focusable().
		FocusRing(false).
		OnFocus(func(focused bool) {
			if focused {
				v.markActive()
			}
		}).
		OnKey(v.handleKey).
		Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(s.Palette.Background)).
		Ref(&v.rootEl).
		Children(func() {
			v.toolbar()
			ui.Show(v.searchOpen.Get, func() {
				v.searchBar()
			})
			ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Show(v.tocOpen.Get, func() {
					v.tocPanel()
					panes.Handle(true, "调整目录宽度", func(offset float32) {
						v.tocWidth.Set(clampTOCWidth(v.tocBaseW + offset))
					}, func(offset float32) {
						v.tocBaseW = clampTOCWidth(v.tocBaseW + offset)
						v.tocWidth.Set(v.tocBaseW)
					})
				})
				v.pageList()
			})
		})
	keys.PDF(root)
}

func (v *viewer) toolbar() {
	ui.Row().Style(toolbarStyle).Children(func() {
		ui.Show(v.hasBookmarks.Get, func() {
			ui.ButtonBase().Style(s.Dynamic(func() s.Attr {
				if v.tocOpen.Get() {
					return toolButtonActive
				}
				return toolButton
			})).Label("目录").Tooltip("目录").Checked(v.tocOpen).OnClick(v.toggleTOC).Children(func() {
				icon.Of(icon.ListTree, 14)
				ui.Text("目录")
			})
		})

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
			ui.ButtonBase().Style(s.Dynamic(func() s.Attr {
				if v.searchOpen.Get() {
					return toolButtonActive
				}
				return toolButton
			})).Label("查找").Tooltip(func() string {
				if k := keys.KeysOf(keys.PDFFind); k != "" {
					return "查找 (" + keys.Label(k) + ")"
				}
				return "查找"
			}).OnClick(v.openSearch).Children(func() {
				icon.Of(icon.Search, 14)
			})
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
				ui.Box().Label(fmt.Sprintf("第 %d 页", p.index+1)).
					Ref(&p.el).
					Style(
						pageBox,
						s.Width(w),
						s.Height(h),
						s.Dynamic(func() s.Attr { return s.Cursor(v.hoverCur.Get()) }),
						s.Background(func() s.Color {
							if p.bitmap.Get() != nil {
								return paperBg
							}
							return theme.Muted
						}),
					).
					OnPointer(func(ev ui.PointerEvent) { v.onPagePointer(p, ev) }).
					OnPointerMove(func(x, y float32) { v.onPageHover(p, x, y) }).
					OnHover(func(inside bool) {
						if !inside {
							v.hoverURL.Set("")
							v.hoverCur.Set(s.CursorDefault)
						}
					}).
					ContextMenu(func(m *ui.Menu) {
						m.Item("复制").Shortcut(ui.Cmd, ui.KeyC).Disabled(!v.hasSel).OnClick(v.copySelection)
					}).
					DrawOver(func(pt *ui.Painter, r ui.Rect) { v.drawPageOverlay(p.index, pt, r) }).
					Children(func() {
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

		ui.Show(func() bool { return v.hoverURL.Get() != "" }, func() {
			ui.Text(v.hoverURL.Get).Style(urlPill)
		})
	})
}

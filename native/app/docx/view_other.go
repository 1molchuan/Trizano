//go:build !js

package docx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"path"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/bmp" // register BMP decoder for native/app/picture

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/picture"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

const (
	// docPaddingH mirrors filespane's mdBox horizontal padding (p-4 = 16 DIP).
	docPaddingH float32 = 16
	// bodyFontSize and bodyLineHeight match theme.MarkdownTheme defaults (15 on 21).
	bodyFontSize   float32 = 15
	bodyLineHeight float32 = 21.0 / 15.0
	// listIndentStep matches theme.MarkdownTheme.ListIndent (20 DIP per level).
	listIndentStep float32 = 20
	// maxListIndent caps deep nested list indentation in narrow panes.
	maxListIndent float32 = 140
	// maxFirstIndent caps positive first-line paragraph indents.
	maxFirstIndent float32 = 48
	// minFontSize and maxFontSize bound relative font scaling from OOXML w:sz.
	minFontSize float32 = 10.5
	maxFontSize float32 = 36
	// imageOverscanRows decodes embedded images within +/-2 rows of the viewport.
	imageOverscanRows = 2
)

// maxBitmapBytes caps total decoded image bitmaps kept outside the viewport.
// Visible images are never evicted even when they exceed this budget on their own.
var maxBitmapBytes int64 = 32 << 20

// onRowBuilt is set by tests to count how many virtualized rows are mounted.
var onRowBuilt func(index int)

const (
	phaseLoading uint8 = iota
	phaseReady
	phaseError
)

type rowKind uint8

const (
	rowBlock rowKind = iota
	rowSectionHeading
	rowNote
)

type docRow struct {
	key     uint64
	index   int
	kind    rowKind
	block   *Block
	section string
	note    *Note
}

type themeSnap struct {
	bg   s.Color
	dark bool
}

type cachedMedia struct {
	sig     *ui.Signal[*picture.Picture]
	failed  *ui.Signal[bool]
	pic     *picture.Picture
	bytes   int64
	loading bool
	rows    map[int]bool
}

var (
	// toolbarStyle matches native/app/pdf/view_other.go's compact top bar.
	toolbarStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
		s.Padding(4, 12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider),
		s.Background(theme.Sidebar.Alpha(0.5)), theme.TextXS, s.TextColor(s.Palette.TextMuted),
	)
	toolbarTitle = s.Of(s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.Text))
	toolButton   = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24),
		s.Padding(0, 8), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	stateBox = s.Of(
		s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(12), s.Padding(24), theme.TextSM, s.TextColor(s.Palette.TextMuted),
	)
	stateText    = s.TextAlign(s.Center)
	rowWrapStyle = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, docPaddingH))
	breakRule    = s.Of(s.Width(s.Fill), s.Height(1), s.Background(theme.Divider), s.Margin(12, 0))
	sectionHead  = s.Of(
		s.Width(s.Fill), s.Margin(20, 0, 8, 0), s.Padding(12, 0, 0, 0),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider),
		theme.TextSM, s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted),
	)
	noteRowStyle = s.Of(s.Width(s.Fill), s.Align(s.Start), s.Gap(8), s.Padding(3, 0))
	noteNumStyle = s.Of(s.NoShrink(true), s.MinWidth(24), theme.TextXS, s.TextColor(theme.Subtle), s.Padding(3, 0, 0, 0))
	listRowStyle = s.Of(s.Width(s.Fill), s.Align(s.Start), s.Gap(6))
	listMarker   = s.Of(s.NoShrink(true), s.MinWidth(18), s.TextColor(theme.Subtle), s.FontSize(bodyFontSize), s.LineHeight(bodyLineHeight))
	textBoxCard  = s.Of(
		s.Width(s.Fill), s.Margin(4, 0), s.Padding(8, 12),
		s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Divider),
		s.Background(theme.Card.Alpha(0.4)),
	)
	imgPlaceholder = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Padding(6, 10), s.Margin(4, 2),
		s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card.Alpha(0.5)), theme.TextXS, s.TextColor(s.Palette.TextMuted),
	)
	imgFrame = s.Of(
		s.Margin(4, 2), s.Radius(theme.RadiusMD), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(theme.Card.Alpha(0.3)),
		s.Overflow(s.Clip), s.Cursor(s.CursorZoomIn), s.Hover(s.Opacity(0.95)),
	)
	imgLoadingBox = s.Of(
		s.Margin(4, 2), s.Radius(theme.RadiusMD), s.BorderWidth(1),
		s.BorderColor(theme.Divider), s.Background(theme.Muted),
		s.Align(s.Center), s.Justify(s.Center),
	)
	commentBg    = s.LightDark(s.RGBA(250, 204, 21, 0.28), s.RGBA(202, 138, 4, 0.24))
	commentBadge = s.Of(
		s.Padding(1, 4), s.Radius(theme.RadiusSM), s.Background(commentBg),
		s.TextColor(theme.AmberText), s.Cursor(s.CursorPointer),
	)
)

var headingSpecs = [6]struct {
	size   float32
	weight s.Weight
	top    float32
	bottom float32
}{
	{bodyFontSize * 1.25, s.Semibold, 20, 8},
	{bodyFontSize * 1.125, s.Semibold, 20, 8},
	{bodyFontSize, s.Semibold, 16, 6},
	{bodyFontSize, s.Semibold, 14, 6},
	{bodyFontSize, s.Regular, 12, 6},
	{bodyFontSize, s.Regular, 12, 6},
}

type viewer struct {
	c        *ui.Context
	act      state.Actions
	rpc      state.Scope
	set      *settings.Settings
	opts     Options
	lightbox *markdown.Lightbox

	phase     *ui.Signal[uint8]
	errMsg    *ui.Signal[string]
	errRetry  *ui.Signal[bool]
	rows      *ui.Signal[[]*docRow]
	viewWidth *ui.Signal[float32]

	contentWidth *ui.Memo[float32]
	themeSnap    *ui.Memo[themeSnap]
	codeFont     *ui.Memo[string]

	list           *ui.ListElement[*docRow, uint64]
	doc            *Document
	docGen         int
	nextKey        uint64
	bookmarkRowIdx map[string]int
	footnoteRowIdx map[string]int
	endnoteRowIdx  map[string]int

	visFirst   int
	visLast    int
	rowMedia   map[int][]string
	mediaCache map[string]*cachedMedia
	cacheBytes int64
	cancelLoad func()
	mediaCtx   context.Context
	cancelImg  context.CancelFunc
	closed     bool
}

// View mounts the native Word (.docx) previewer with virtualized top-level blocks
// and on-demand bounded-memory image decoding.
func View(act state.Actions, opts Options) {
	c := ui.Current()
	set := settings.Use()
	mCtx, mCancel := context.WithCancel(context.Background())

	v := &viewer{
		c:              c,
		act:            act,
		rpc:            act.Scope(),
		set:            set,
		opts:           opts,
		phase:          ui.NewSignal(phaseLoading),
		errMsg:         ui.NewSignal(""),
		errRetry:       ui.NewSignal(false),
		rows:           ui.NewSignalFunc([]*docRow(nil), nil),
		viewWidth:      ui.NewSignal[float32](720),
		bookmarkRowIdx: map[string]int{},
		footnoteRowIdx: map[string]int{},
		endnoteRowIdx:  map[string]int{},
		rowMedia:       map[int][]string{},
		mediaCache:     map[string]*cachedMedia{},
		visLast:        1,
		cancelLoad:     func() {},
		mediaCtx:       mCtx,
		cancelImg:      mCancel,
	}

	v.contentWidth = ui.NewMemo(func() float32 {
		avail := max(float32(200), v.viewWidth.Get()-2*docPaddingH)
		if maxW := set.IDEMarkdownWidth.Get(); maxW > 0 {
			return min(avail, max(float32(200), float32(maxW)-2*docPaddingH))
		}
		return avail
	})
	v.themeSnap = ui.NewMemo(func() themeSnap {
		a := theme.Current()
		vs, dark := theme.Derive(a.Variant.Get(), a.Custom.Get(), a.Dark.Get())
		return themeSnap{bg: vs.Color("--background"), dark: dark}
	})
	v.codeFont = ui.NewMemo(func() string {
		return theme.CodeFontStack(set.CodeFontFamily.Get())
	})

	ui.OnCleanup(v.cleanup)

	ui.Watch(opts.Version, func(_, _ int) {
		v.load()
	})

	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		v.lightbox = markdown.NewLightbox(act)
		v.renderUI()
	})
}

func (v *viewer) cleanup() {
	v.closed = true
	v.docGen++
	v.cancelLoad()
	v.cancelImg()
	v.clearMedia()
}

func (v *viewer) clearMedia() {
	for k := range v.mediaCache {
		delete(v.mediaCache, k)
	}
	v.cacheBytes = 0
}

func (v *viewer) load() {
	v.docGen++
	v.cancelLoad()
	v.cancelImg()
	v.mediaCtx, v.cancelImg = context.WithCancel(context.Background())
	v.clearMedia()
	v.doc = nil
	v.phase.Set(phaseLoading)
	v.errMsg.Set("")
	v.errRetry.Set(false)

	gen := v.docGen
	hub := v.act.Hub()
	fullURL := hub.URL + ui.Untrack(v.opts.Src)
	var parsed *Document

	v.cancelLoad = v.rpc.Do(func(ctx context.Context) error {
		data, err := fetchDocx(ctx, hub.HTTP, fullURL)
		if err != nil {
			return err
		}
		doc, err := Parse(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return err
		}
		parsed = doc
		return nil
	}, func(err error) {
		if v.closed || gen != v.docGen {
			return
		}
		if err != nil {
			v.showError(err)
			return
		}
		v.applyDocument(parsed)
	})
}

func fetchDocx(ctx context.Context, httpClient interface {
	Do(*http.Request) (*http.Response, error)
}, fullURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("无法读取文件（%s）", res.Status)
	}
	if res.ContentLength > MaxFileBytes {
		return nil, ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxFileBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

func (v *viewer) showError(err error) {
	v.errMsg.Set(err.Error())
	permanent := errors.Is(err, ErrTooLarge) ||
		errors.Is(err, ErrEncryptedOrLegacy) ||
		errors.Is(err, ErrInvalidDocx) ||
		errors.Is(err, ErrDecompressLimit) ||
		errors.Is(err, ErrXMLTooDeep)
	v.errRetry.Set(!permanent)
	v.phase.Set(phaseError)
}

func (v *viewer) applyDocument(doc *Document) {
	v.doc = doc
	clear(v.bookmarkRowIdx)
	clear(v.footnoteRowIdx)
	clear(v.endnoteRowIdx)
	clear(v.rowMedia)

	rows := make([]*docRow, 0, len(doc.Blocks)+len(doc.Footnotes)+len(doc.Endnotes)+2)
	addRow := func(r *docRow) int {
		v.nextKey++
		r.key = v.nextKey
		r.index = len(rows)
		rows = append(rows, r)
		return r.index
	}

	for i := range doc.Blocks {
		blk := &doc.Blocks[i]
		idx := addRow(&docRow{kind: rowBlock, block: blk})
		for _, bm := range blk.Bookmarks {
			if _, ok := v.bookmarkRowIdx[bm]; !ok {
				v.bookmarkRowIdx[bm] = idx
			}
		}
		v.indexBlockMedia(idx, blk)
	}
	for bm, blkIdx := range doc.Bookmarks {
		if _, ok := v.bookmarkRowIdx[bm]; !ok && blkIdx >= 0 && blkIdx < len(doc.Blocks) {
			v.bookmarkRowIdx[bm] = blkIdx
		}
	}

	if len(doc.Footnotes) > 0 {
		addRow(&docRow{kind: rowSectionHeading, section: "脚注"})
		for i := range doc.Footnotes {
			fn := &doc.Footnotes[i]
			idx := addRow(&docRow{kind: rowNote, note: fn})
			v.footnoteRowIdx[fn.ID] = idx
			for j := range fn.Blocks {
				v.indexBlockMedia(idx, &fn.Blocks[j])
			}
		}
	}
	if len(doc.Endnotes) > 0 {
		addRow(&docRow{kind: rowSectionHeading, section: "尾注"})
		for i := range doc.Endnotes {
			en := &doc.Endnotes[i]
			idx := addRow(&docRow{kind: rowNote, note: en})
			v.endnoteRowIdx[en.ID] = idx
			for j := range en.Blocks {
				v.indexBlockMedia(idx, &en.Blocks[j])
			}
		}
	}

	v.rows.Set(rows)
	v.visFirst = 0
	v.visLast = min(len(rows), 10)
	v.phase.Set(phaseReady)
	v.c.Post(v.pumpVisibleMedia)
}

func (v *viewer) indexBlockMedia(rowIdx int, blk *Block) {
	switch blk.Kind {
	case BlockParagraph:
		for _, in := range blk.Paragraph.Inlines {
			if in.Kind == InlineImage && in.Image != nil && in.Image.Supported && in.Image.MediaPath != "" {
				v.recordRowMedia(rowIdx, in.Image.MediaPath)
			}
		}
	case BlockTable:
		for _, row := range blk.Table.Rows {
			for _, cell := range row.Cells {
				if cell.Covered {
					continue
				}
				for i := range cell.Blocks {
					v.indexBlockMedia(rowIdx, &cell.Blocks[i])
				}
			}
		}
	}
}

func (v *viewer) recordRowMedia(rowIdx int, mediaPath string) {
	v.rowMedia[rowIdx] = append(v.rowMedia[rowIdx], mediaPath)
	cm := v.mediaEntry(mediaPath)
	cm.rows[rowIdx] = true
}

func (v *viewer) mediaEntry(mediaPath string) *cachedMedia {
	cm := v.mediaCache[mediaPath]
	if cm == nil {
		cm = &cachedMedia{
			sig:    ui.NewSignalFunc[*picture.Picture](nil, nil),
			failed: ui.NewSignal(false),
			rows:   map[int]bool{},
		}
		v.mediaCache[mediaPath] = cm
	}
	return cm
}

func (v *viewer) onVisible(first, last int) {
	if v.closed || v.phase.Peek() != phaseReady {
		return
	}
	rows := v.rows.Peek()
	if len(rows) == 0 {
		return
	}
	first = max(0, min(first, len(rows)-1))
	last = max(first+1, min(last, len(rows)))
	v.visFirst, v.visLast = first, last
	v.pumpVisibleMedia()
}

func (v *viewer) pumpVisibleMedia() {
	if v.closed || v.doc == nil || v.phase.Peek() != phaseReady {
		return
	}
	rows := v.rows.Peek()
	if len(rows) == 0 {
		return
	}
	lo := max(0, v.visFirst-imageOverscanRows)
	hi := min(len(rows)-1, v.visLast+imageOverscanRows-1)
	for i := lo; i <= hi; i++ {
		for _, mp := range v.rowMedia[i] {
			v.ensureMediaDecoded(mp)
		}
	}
}

func (v *viewer) ensureMediaDecoded(mediaPath string) {
	cm := v.mediaEntry(mediaPath)
	if cm.pic != nil || cm.loading || cm.failed.Peek() {
		return
	}
	media := v.doc.Media[mediaPath]
	if media == nil || !media.Supported {
		cm.failed.Set(true)
		return
	}
	cm.loading = true
	gen := v.docGen
	ctx := v.mediaCtx
	side := int(v.set.IDEPreviewImageSide.Peek())
	data := media.Data

	go func() {
		pic, err := picture.Open(v.c, data, side)
		v.c.Post(func() {
			if v.closed || gen != v.docGen || ctx.Err() != nil {
				return
			}
			cm.loading = false
			if err != nil {
				cm.failed.Set(true)
				return
			}
			w, h := ui.ImageSize(pic.Source)
			estBytes := int64(max(1, int(w))) * int64(max(1, int(h))) * 4
			cm.pic = pic
			cm.bytes = estBytes
			v.cacheBytes += estBytes
			cm.sig.Set(pic)
			v.evictFarMedia(mediaPath)
		})
	}()
}

func (v *viewer) mediaVisible(cm *cachedMedia) bool {
	for r := range cm.rows {
		if r >= v.visFirst && r < v.visLast {
			return true
		}
	}
	return false
}

func (v *viewer) mediaDistance(cm *cachedMedia, center int) int {
	best := math.MaxInt
	for r := range cm.rows {
		d := r - center
		if d < 0 {
			d = -d
		}
		if d < best {
			best = d
		}
	}
	return best
}

func (v *viewer) evictFarMedia(keepPath string) {
	center := (v.visFirst + v.visLast - 1) / 2
	for v.cacheBytes > maxBitmapBytes {
		farKey := ""
		farDist := -1
		for k, cm := range v.mediaCache {
			if k == keepPath || cm.pic == nil || v.mediaVisible(cm) {
				continue
			}
			if d := v.mediaDistance(cm, center); d > farDist {
				farDist = d
				farKey = k
			}
		}
		if farKey == "" {
			break
		}
		cm := v.mediaCache[farKey]
		v.cacheBytes -= cm.bytes
		cm.bytes = 0
		cm.pic = nil
		cm.sig.Set(nil)
	}
}

func (v *viewer) scrollToRow(idx int) {
	rows := v.rows.Peek()
	if v.list == nil || idx < 0 || idx >= len(rows) {
		return
	}
	v.list.ScrollTo(idx, s.Start)
}

func (v *viewer) renderUI() {
	ui.DynamicOn(v.phase.Get, func(p uint8) {
		switch p {
		case phaseLoading:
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
	if !v.errRetry.Peek() {
		ic := icon.FileQuestionMark
		if msg == ErrEncryptedOrLegacy.Error() {
			ic = icon.Lock
		}
		panes.Empty(ic, msg, v.opts.FallbackLabel, v.opts.Fallback)
		return
	}
	ui.Column().Style(stateBox).Children(func() {
		icon.Of(icon.FileQuestionMark, 24).Style(s.Opacity(0.6))
		ui.Text(msg).Style(stateText)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(v.load)
			if v.opts.Fallback != nil && v.opts.FallbackLabel != "" {
				ui.Button(v.opts.FallbackLabel).Style(theme.Outline, theme.ButtonXS).OnClick(v.opts.Fallback)
			}
		})
	})
}

func (v *viewer) readyView() {
	v.toolbar()
	v.docList()
}

func (v *viewer) toolbar() {
	ui.Row().Style(toolbarStyle).Children(func() {
		icon.Of(icon.FileText, 14).Style(s.NoShrink(true))
		ui.Text(v.opts.Title).Style(toolbarTitle)
		if v.opts.Fallback != nil && v.opts.FallbackLabel != "" {
			ui.ButtonBase().Style(toolButton, s.Margin(0, 0, 0, s.AutoMargin)).
				Label(v.opts.FallbackLabel).
				Tooltip(v.opts.FallbackLabel).
				OnClick(v.opts.Fallback).
				Children(func() {
					icon.Of(icon.ExternalLink, 13)
					ui.Text(v.opts.FallbackLabel)
				})
		}
	})
}

func (v *viewer) docList() {
	v.list = ui.List(v.rows, func(r *docRow) uint64 { return r.key }, func(r *docRow, _ ui.ListRow) {
		if onRowBuilt != nil {
			onRowBuilt(r.index)
		}
		total := len(v.rows.Peek())
		var padTop, padBot float32
		if r.index == 0 {
			padTop = docPaddingH
		}
		if r.index == total-1 {
			padBot = 24
		}
		ui.Column().Style(rowWrapStyle, s.Padding(padTop, docPaddingH, padBot, docPaddingH)).Children(func() {
			ui.Column().Style(s.Width(v.contentWidth.Get)).Selectable().DragAxis(s.Horizontal).Children(func() {
				v.renderRow(r)
			})
		})
	}).EstimatedRowHeight(36).Overscan(4).OnWidth(func(w float32) {
		if w > 0 && w != v.viewWidth.Peek() {
			v.c.Post(func() { v.viewWidth.Set(w) })
		}
	}).Label("Word预览").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))

	v.list.Keep(func() []int {
		first, last := v.list.Visible()
		if first != v.visFirst || last != v.visLast {
			v.c.Post(func() { v.onVisible(first, last) })
		}
		return nil
	})
}

func (v *viewer) renderRow(r *docRow) {
	availW := v.contentWidth.Peek()
	bgFn := func() s.Color { return v.themeSnap.Get().bg }

	switch r.kind {
	case rowSectionHeading:
		ui.Text(r.section).Style(sectionHead)
	case rowNote:
		v.renderNote(r.note, availW, bgFn)
	case rowBlock:
		switch r.block.Kind {
		case BlockBreak:
			ui.Box().Style(breakRule)
		case BlockParagraph:
			v.renderParagraph(r.block.Paragraph, availW, false, bgFn)
		case BlockTable:
			v.renderTable(r.block.Table, 0)
		}
	}
}

func (v *viewer) renderNote(note *Note, availW float32, bgFn func() s.Color) {
	ui.Row().Style(noteRowStyle).Children(func() {
		ui.Text(fmt.Sprintf("[%d]", note.Number)).Style(noteNumStyle)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			for i := range note.Blocks {
				b := &note.Blocks[i]
				switch b.Kind {
				case BlockParagraph:
					para := b.Paragraph
					if i == 0 {
						para = trimLeadingNoteSpace(para)
					}
					v.renderParagraph(para, max(float32(120), availW-32), true, bgFn)
				case BlockTable:
					v.renderTable(b.Table, max(float32(120), availW-32))
				}
			}
		})
	})
}

// trimLeadingNoteSpace removes the single leading space Word inserts after
// <w:footnoteRef/> / <w:endnoteRef/> so our "[1]" prefix doesn't double-space.
func trimLeadingNoteSpace(p *Paragraph) *Paragraph {
	if len(p.Inlines) == 0 || p.Inlines[0].Kind != InlineText {
		return p
	}
	trimmed := strings.TrimLeft(p.Inlines[0].Text, " \t")
	if trimmed == p.Inlines[0].Text {
		return p
	}
	cp := *p
	cp.Inlines = append([]Inline(nil), p.Inlines...)
	cp.Inlines[0].Text = trimmed
	return &cp
}

func (v *viewer) renderParagraph(para *Paragraph, availW float32, compact bool, parentBg func() s.Color) {
	if len(para.Inlines) == 0 && para.ListMarker == "" {
		if compact {
			return
		}
		ui.Box().Style(s.Height(10))
		return
	}

	var topPad, botPad float32 = 3, 6
	if compact {
		topPad, botPad = 1, 2
	}
	if para.Heading >= 1 && para.Heading <= 6 {
		hs := headingSpecs[para.Heading-1]
		topPad, botPad = hs.top, hs.bottom
		if compact {
			topPad, botPad = hs.top/2, hs.bottom/2
		}
	} else {
		if para.SpaceBefore > 0 {
			topPad = min(para.SpaceBefore, 24)
		}
		if para.SpaceAfter > 0 {
			botPad = min(para.SpaceAfter, 24)
		}
	}

	// Cap indentation so narrow windows keep plenty of readable column width.
	var leftPad float32
	if para.ListMarker != "" {
		leftPad = min(float32(para.ListLevel)*listIndentStep, min(maxListIndent, availW*0.35))
	} else if para.IndentLeft > 0 {
		leftPad = min(para.IndentLeft, min(maxListIndent, availW*0.35))
	}

	paraShading := para.Shading
	effectiveBg := parentBg
	if paraShading != "" {
		effectiveBg = func() s.Color {
			snap := v.themeSnap.Get()
			if c, ok := resolveSurfaceColor("", paraShading, snap.dark); ok {
				return c
			}
			return parentBg()
		}
	}

	wrapAttrs := []s.Attr{s.Width(s.Fill), s.Padding(topPad, 0, botPad, leftPad)}
	if paraShading != "" {
		wrapAttrs = append(wrapAttrs, s.Padding(topPad+4, 8, botPad+4, leftPad+8), s.Radius(theme.RadiusSM),
			s.Background(func() s.Color {
				snap := v.themeSnap.Get()
				if c, ok := resolveSurfaceColor("", paraShading, snap.dark); ok {
					return c
				}
				return s.Transparent
			}))
	}

	body := func() {
		innerAvail := max(float32(80), availW-leftPad)
		if para.ListMarker != "" {
			ui.Row().Style(listRowStyle).Children(func() {
				ui.Text(para.ListMarker).Style(listMarker)
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					v.renderRichInlines(para, max(float32(60), innerAvail-24), effectiveBg)
				})
			})
			return
		}
		v.renderRichInlines(para, innerAvail, effectiveBg)
	}

	if para.InTextBox {
		ui.Box().Style(s.Width(s.Fill), s.Padding(topPad, 0, botPad, 0)).Children(func() {
			ui.Column().Style(textBoxCard).Children(body)
		})
		return
	}
	ui.Column().Style(wrapAttrs...).Children(body)
}

func (v *viewer) renderRichInlines(para *Paragraph, availW float32, paraBg func() s.Color) {
	baseSize := bodyFontSize
	baseWeight := s.Regular
	if para.Heading >= 1 && para.Heading <= 6 {
		hs := headingSpecs[para.Heading-1]
		baseSize = hs.size
		baseWeight = hs.weight
	}

	ta := s.Start
	switch para.Align {
	case AlignCenter:
		ta = s.Center
	case AlignRight:
		ta = s.End
	}

	ui.RichText(func() {
		if para.ListMarker == "" && para.IndentFirst > 4 && para.Align == AlignLeft {
			indent := min(para.IndentFirst, min(maxFirstIndent, availW*0.2))
			ui.Box().Style(s.Width(indent), s.Height(1))
		}
		for i := range para.Inlines {
			v.renderInline(&para.Inlines[i], para.Heading, baseSize, availW, paraBg)
		}
	}).Style(
		s.Width(s.Fill),
		s.FontSize(baseSize),
		s.FontWeight(baseWeight),
		s.LineHeight(bodyLineHeight),
		s.TextColor(s.Palette.Text),
		s.TextAlign(ta),
	)
}

func (v *viewer) renderInline(in *Inline, heading int, baseSize, availW float32, paraBg func() s.Color) {
	switch in.Kind {
	case InlineBreak:
		ui.Text("\n")
	case InlineTab:
		ui.Text("    ")
	case InlineImage:
		v.renderImage(in.Image, availW)
	case InlineFootnote:
		id := in.NoteID
		num := in.NoteNum
		ui.Text(fmt.Sprintf("[%d]", num)).Style(
			s.FontSize(max(minFontSize, baseSize*0.72)),
			s.BaselineShift(baseSize*0.35),
			s.TextColor(theme.InfoForeground),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Underline(true)),
		).Tooltip(fmt.Sprintf("跳转到脚注 %d", num)).OnClick(func() {
			if idx, ok := v.footnoteRowIdx[id]; ok {
				v.scrollToRow(idx)
			}
		})
	case InlineEndnote:
		id := in.NoteID
		num := in.NoteNum
		ui.Text(fmt.Sprintf("[%d]", num)).Style(
			s.FontSize(max(minFontSize, baseSize*0.72)),
			s.BaselineShift(baseSize*0.35),
			s.TextColor(theme.InfoForeground),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Underline(true)),
		).Tooltip(fmt.Sprintf("跳转到尾注 %d", num)).OnClick(func() {
			if idx, ok := v.endnoteRowIdx[id]; ok {
				v.scrollToRow(idx)
			}
		})
	case InlineCommentRef:
		tip := v.formatCommentsTip(in.CommentIDs)
		el := ui.Box().Style(commentBadge).Children(func() {
			icon.Of(icon.MessageSquare, 12)
		})
		if tip != "" {
			el.Tooltip(tip)
		}
	case InlineText:
		v.renderTextRun(in, heading, baseSize, paraBg)
	}
}

func (v *viewer) renderTextRun(in *Inline, heading int, baseSize float32, paraBg func() s.Color) {
	rs := in.Style
	size := baseSize
	if heading == 0 && rs.FontSizeHalf > 0 && v.doc != nil && v.doc.BaseSizeHalf > 0 && rs.FontSizeHalf != v.doc.BaseSizeHalf {
		scaled := bodyFontSize * float32(rs.FontSizeHalf) / float32(v.doc.BaseSizeHalf)
		size = min(max(scaled, minFontSize), maxFontSize)
	}

	var attrs []s.Attr
	if size != baseSize {
		attrs = append(attrs, s.FontSize(size))
	}
	if rs.Bold {
		attrs = append(attrs, s.FontWeight(s.Bold))
	}
	if rs.Italic || in.Math {
		attrs = append(attrs, s.Italic(true))
	}
	if rs.Underline {
		attrs = append(attrs, s.Underline(true))
	}
	if rs.Strike {
		attrs = append(attrs, s.Strikethrough(true))
	}
	if rs.Superscript {
		attrs = append(attrs, s.FontSize(max(minFontSize, size*0.72)), s.BaselineShift(size*0.35))
	} else if rs.Subscript {
		attrs = append(attrs, s.FontSize(max(minFontSize, size*0.72)), s.BaselineShift(-size*0.2))
	}
	if rs.Monospace {
		attrs = append(attrs, s.Font(v.codeFont.Get))
	}

	hasHighlight := rs.Highlight != "" || rs.Shading != ""
	hasComments := len(in.CommentIDs) > 0
	if hasHighlight {
		hl, sh := rs.Highlight, rs.Shading
		attrs = append(attrs, s.TextBackground(func() s.Color {
			snap := v.themeSnap.Get()
			if c, ok := resolveSurfaceColor(hl, sh, snap.dark); ok {
				return c
			}
			return s.Transparent
		}))
	} else if hasComments {
		attrs = append(attrs, s.TextBackground(commentBg))
	}

	// Text color priority: tracked changes > link > explicit contrast-checked color > theme body text.
	switch {
	case in.Revision != nil && in.Revision.Kind == RevDelete:
		attrs = append(attrs,
			s.TextColor(theme.DiffDel),
			s.Strikethrough(true),
			s.DecorationColor(theme.DiffDel),
		)
	case in.Revision != nil && in.Revision.Kind == RevInsert:
		attrs = append(attrs,
			s.TextColor(theme.DiffAdd),
			s.Underline(true),
			s.DecorationColor(theme.DiffAdd),
		)
	case in.LinkURL != "" || in.LinkAnchor != "":
		attrs = append(attrs,
			s.TextColor(theme.InfoForeground),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Underline(true)),
		)
	case rs.Color != "":
		hex, hl, sh := rs.Color, rs.Highlight, rs.Shading
		attrs = append(attrs, s.TextColor(func() s.Color {
			snap := v.themeSnap.Get()
			effBg := paraBg()
			if hl != "" || sh != "" {
				if c, ok := resolveSurfaceColor(hl, sh, snap.dark); ok {
					effBg = c
				}
			}
			if c, ok := resolveTextColor(hex, effBg); ok {
				return c
			}
			return s.Palette.Text
		}))
	}

	el := ui.Text(in.Text).Style(attrs...)

	var tips []string
	if in.Revision != nil {
		tips = append(tips, formatRevisionTip(in.Revision))
	}
	if hasComments {
		if ct := v.formatCommentsTip(in.CommentIDs); ct != "" {
			tips = append(tips, ct)
		}
	}
	if in.LinkURL != "" {
		tips = append(tips, in.LinkURL)
	}
	if len(tips) > 0 {
		el.Tooltip(strings.Join(tips, "\n"))
	}

	if in.LinkURL != "" {
		u := in.LinkURL
		el.OnClick(func() {
			if ui.SafeToOpen(u) {
				v.c.OpenURL(u)
			}
		})
	} else if in.LinkAnchor != "" {
		anchor := in.LinkAnchor
		el.OnClick(func() {
			if idx, ok := v.bookmarkRowIdx[anchor]; ok {
				v.scrollToRow(idx)
			}
		})
	}
}

func (v *viewer) renderImage(ref *ImageRef, availW float32) {
	if ref == nil {
		return
	}
	if !ref.Supported || ref.External || ref.MediaPath == "" {
		v.renderImagePlaceholder(ref.Format)
		return
	}
	cm := v.mediaEntry(ref.MediaPath)
	title := ref.Alt
	if title == "" {
		title = path.Base(ref.MediaPath)
	}
	mediaPath := ref.MediaPath

	// Kick off decode off the view-build pass when this row mounts.
	v.c.Post(func() { v.ensureMediaDecoded(mediaPath) })

	ui.Dynamic(func() {
		if cm.failed.Get() {
			v.renderImagePlaceholder(ref.Format)
			return
		}
		pic := cm.sig.Get()
		maxW := availW
		if cw := v.contentWidth.Get(); maxW <= 0 || cw < maxW {
			maxW = cw
		}
		w, h := fitImageDIP(ref.WidthDIP, ref.HeightDIP, pic, maxW)
		if pic == nil {
			ui.Box().Style(imgLoadingBox, s.Width(w), s.Height(h)).Children(func() {
				icon.Of(icon.File, 16).Style(s.Opacity(0.4))
			})
			return
		}
		ui.Box().Style(imgFrame, s.Width(w), s.Height(h)).
			Label(title).
			Tooltip("点击放大预览").
			OnClick(func() {
				v.lightbox.Show(&markdown.Preview{Image: pic, Title: title})
			}).
			Children(func() {
				src := pic.Source
				ui.Image(func() ui.ImageSource { return src }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
	})
}

func (v *viewer) renderImagePlaceholder(format string) {
	label := "无法显示的图片"
	if format != "" {
		label = fmt.Sprintf("无法显示的图片（%s）", format)
	}
	ui.Row().Style(imgPlaceholder).Children(func() {
		icon.Of(icon.ImageOff, 14).Style(s.NoShrink(true))
		ui.Text(label)
	})
}

func fitImageDIP(wantW, wantH float32, pic *picture.Picture, maxW float32) (w, h float32) {
	w, h = wantW, wantH
	if (w <= 0 || h <= 0) && pic != nil && pic.Width > 0 && pic.Height > 0 {
		w, h = float32(pic.Width), float32(pic.Height)
	}
	if w <= 0 || h <= 0 {
		w, h = 160, 100
	}
	if maxW > 0 && w > maxW {
		scale := maxW / w
		w = maxW
		h = max(1, h*scale)
	}
	return float32(math.Round(float64(w))), float32(math.Round(float64(h)))
}

func formatRevisionTip(rev *Revision) string {
	action := "插入"
	if rev.Kind == RevDelete {
		action = "删除"
	}
	date := rev.Date
	if d, _, ok := strings.Cut(date, "T"); ok && len(d) == 10 {
		date = d
	}
	switch {
	case rev.Author != "" && date != "":
		return fmt.Sprintf("%s 于 %s %s", rev.Author, date, action)
	case rev.Author != "":
		return fmt.Sprintf("%s %s", rev.Author, action)
	case date != "":
		return fmt.Sprintf("于 %s %s", date, action)
	default:
		return action
	}
}

func (v *viewer) formatCommentsTip(ids []string) string {
	if v.doc == nil {
		return ""
	}
	var parts []string
	for _, id := range ids {
		cm := v.doc.Comments[id]
		if cm == nil {
			continue
		}
		if cm.Author != "" && cm.Text != "" {
			parts = append(parts, cm.Author+"："+cm.Text)
		} else if cm.Text != "" {
			parts = append(parts, cm.Text)
		} else if cm.Author != "" {
			parts = append(parts, cm.Author)
		}
	}
	return strings.Join(parts, "\n")
}

//go:build !js

package pdf

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func comparePos(a, b textPos) int {
	if a.page != b.page {
		if a.page < b.page {
			return -1
		}
		return 1
	}
	if a.char < b.char {
		return -1
	}
	if a.char > b.char {
		return 1
	}
	return 0
}

func (v *viewer) orderedSelection() (textPos, textPos, bool) {
	if !v.hasSel {
		return textPos{}, textPos{}, false
	}
	if comparePos(v.selAnchor, v.selFocus) <= 0 {
		return v.selAnchor, v.selFocus, true
	}
	return v.selFocus, v.selAnchor, true
}

func (v *viewer) clearSelection() {
	if !v.hasSel {
		return
	}
	v.hasSel = false
	v.repaintVisiblePages()
}

func (v *viewer) repaintVisiblePages() {
	for _, p := range v.pages.Peek() {
		if p.el.Valid() {
			p.el.Repaint()
		}
	}
}

func (v *viewer) selectedText() string {
	start, end, ok := v.orderedSelection()
	if !ok {
		return ""
	}
	var parts []string
	for pg := start.page; pg <= end.page; pg++ {
		meta := v.metaCache[pg]
		if meta == nil || meta.text == nil || len(meta.text.Chars) == 0 {
			continue
		}
		lo := 0
		hi := len(meta.text.Chars) - 1
		if pg == start.page {
			lo = start.char
		}
		if pg == end.page {
			hi = end.char
		}
		if txt := meta.text.SliceText(lo, hi); txt != "" {
			parts = append(parts, txt)
		}
	}
	return strings.Join(parts, "\n")
}

func (v *viewer) copySelection() {
	if txt := v.selectedText(); txt != "" {
		v.c.WriteClipboard(txt)
	}
}

func (v *viewer) activateLink(lk *PageLink) {
	if lk == nil {
		return
	}
	switch lk.Kind {
	case LinkGoTo:
		if lk.PageIndex >= 0 {
			v.jumpToPage(lk.PageIndex)
		}
	case LinkURI:
		if lk.URL != "" && ui.SafeToOpen(lk.URL) {
			if v.opts.OpenURL != nil {
				v.opts.OpenURL(lk.URL)
			} else {
				v.c.OpenURL(lk.URL)
			}
		}
	}
}

func (v *viewer) pageNormCoords(p *pageItem, localX, localY float32) (float32, float32, bool) {
	b := p.el.Bounds()
	if b.W <= 0 || b.H <= 0 {
		return 0, 0, false
	}
	return localX / b.W, localY / b.H, true
}

// pageAtWindow finds the mounted page closest to window point pt (for cross-page dragging).
func (v *viewer) pageAtWindow(pt ui.Point) (*pageItem, float32, float32, bool) {
	var best *pageItem
	var bestDist float32 = math.MaxFloat32
	var bestBounds ui.Rect
	for _, p := range v.pages.Peek() {
		if !p.el.Valid() {
			continue
		}
		b := p.el.Bounds()
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		var dy float32
		if pt.Y < b.Y {
			dy = b.Y - pt.Y
		} else if pt.Y > b.Y+b.H {
			dy = pt.Y - (b.Y + b.H)
		}
		if dy < bestDist {
			bestDist = dy
			best = p
			bestBounds = b
			if dy == 0 {
				break
			}
		}
	}
	if best == nil {
		return nil, 0, 0, false
	}
	nx := (pt.X - bestBounds.X) / bestBounds.W
	ny := (pt.Y - bestBounds.Y) / bestBounds.H
	return best, nx, ny, true
}

func (v *viewer) onPageHover(p *pageItem, x, y float32) {
	if v.dragging {
		return
	}
	meta := v.metaCache[p.index]
	if meta == nil {
		v.ensurePageMeta(p.index)
		return
	}
	nx, ny, ok := v.pageNormCoords(p, x, y)
	if !ok {
		return
	}
	if lk := LinkAt(meta.links, nx, ny); lk != nil {
		v.hoverCur.Set(s.CursorPointer)
		if lk.Kind == LinkURI {
			v.hoverURL.Set(lk.URL)
		} else {
			v.hoverURL.Set("")
		}
		return
	}
	v.hoverURL.Set("")
	if meta.text != nil {
		if _, hit := meta.text.CharAt(nx, ny); hit {
			v.hoverCur.Set(s.CursorText)
			return
		}
	}
	v.hoverCur.Set(s.CursorDefault)
}

func (v *viewer) onPagePointer(p *pageItem, ev ui.PointerEvent) {
	if ev.Button != 0 && ev.Kind != ui.PointerCancel {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if v.rootEl.Valid() {
			v.rootEl.Focus()
		}
		nx, ny, ok := v.pageNormCoords(p, ev.X, ev.Y)
		if !ok {
			return
		}
		meta := v.metaCache[p.index]
		if meta == nil {
			v.ensurePageMeta(p.index)
			return
		}
		if ev.Clicks >= 2 {
			v.dragging = false
			v.pressLink = nil
			v.keepSelOnRelease = true
			if meta.text != nil {
				if ch, hit := meta.text.CharAt(nx, ny); hit {
					a, b := meta.text.WordRange(ch)
					if a >= 0 && b >= 0 {
						v.selAnchor = textPos{page: p.index, char: a}
						v.selFocus = textPos{page: p.index, char: b}
						v.hasSel = true
						v.repaintVisiblePages()
					}
				}
			}
			return
		}
		v.keepSelOnRelease = false
		v.pressPt = ev.Window
		v.dragMoved = false
		v.pressLink = LinkAt(meta.links, nx, ny)
		v.dragging = false
		if meta.text != nil {
			if ch := meta.text.NearestChar(nx, ny); ch >= 0 {
				v.selAnchor = textPos{page: p.index, char: ch}
				v.selFocus = v.selAnchor
				v.dragging = true
			}
		}

	case ui.PointerMove:
		if !v.dragging {
			return
		}
		dx := ev.Window.X - v.pressPt.X
		dy := ev.Window.Y - v.pressPt.Y
		if !v.dragMoved && dx*dx+dy*dy < 9 {
			return
		}
		v.dragMoved = true
		target, nx, ny, ok := v.pageAtWindow(ev.Window)
		if !ok {
			return
		}
		meta := v.metaCache[target.index]
		if meta == nil {
			v.ensurePageMeta(target.index)
			return
		}
		if meta.text == nil {
			return
		}
		if ch := meta.text.NearestChar(nx, ny); ch >= 0 {
			next := textPos{page: target.index, char: ch}
			if !v.hasSel || next != v.selFocus {
				v.selFocus = next
				v.hasSel = true
				v.repaintVisiblePages()
			}
		}

	case ui.PointerRelease:
		wasMoved := v.dragMoved
		keepSel := v.keepSelOnRelease
		lk := v.pressLink
		v.dragging = false
		v.dragMoved = false
		v.keepSelOnRelease = false
		v.pressLink = nil
		if !wasMoved && !keepSel {
			v.clearSelection()
			if lk != nil {
				v.activateLink(lk)
			}
		}

	case ui.PointerCancel:
		v.dragging = false
		v.dragMoved = false
		v.keepSelOnRelease = false
		v.pressLink = nil
	}
}

func (v *viewer) drawPageOverlay(pageIdx int, pt *ui.Painter, r ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	// 1. Search highlights (active match drawn stronger).
	if indices := v.searchByPage[pageIdx]; len(indices) > 0 {
		hitBg := s.Palette.Warning.Alpha(0.32)
		activeBg := s.Palette.Warning.Alpha(0.62)
		activeBorder := s.Palette.Warning
		for _, idx := range indices {
			hit := v.searchHits[idx]
			isActive := idx == v.searchActive
			col := hitBg
			if isActive {
				col = activeBg
			}
			for _, nr := range hit.rects {
				box := ui.Rect{
					X: r.X + nr.Left*r.W,
					Y: r.Y + nr.Top*r.H,
					W: (nr.Right - nr.Left) * r.W,
					H: (nr.Bottom - nr.Top) * r.H,
				}
				pt.Fill(box, col, 2)
				if isActive {
					pt.Border(box, activeBorder, 1, 2)
				}
			}
		}
	}

	// 2. Text selection overlay in translucent theme accent color.
	if start, end, ok := v.orderedSelection(); ok && pageIdx >= start.page && pageIdx <= end.page {
		meta := v.metaCache[pageIdx]
		if meta == nil || meta.text == nil || len(meta.text.Chars) == 0 {
			return
		}
		lo := 0
		hi := len(meta.text.Chars) - 1
		if pageIdx == start.page {
			lo = start.char
		}
		if pageIdx == end.page {
			hi = end.char
		}
		// Use the theme's focus/selection accent so highlights stay vivid on white PDF pages in both light and dark modes.
		selBg := s.Palette.Focus.Alpha(0.32)
		for _, nr := range meta.text.Rects(lo, hi) {
			box := ui.Rect{
				X: r.X + nr.Left*r.W,
				Y: r.Y + nr.Top*r.H,
				W: (nr.Right - nr.Left) * r.W,
				H: (nr.Bottom - nr.Top) * r.H,
			}
			pt.Fill(box, selBg, 2)
		}
	}
}

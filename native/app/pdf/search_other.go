//go:build !js

package pdf

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

// maxTotalSearchHits caps total matches accumulated across a document so a
// 1-character query on a 1000-page PDF cannot allocate millions of rects.
var maxTotalSearchHits = 5000

// hitRange is a half-open [start, end) slice into viewer.searchHits for one page.
type hitRange struct {
	start, end int
}

// Keep these find bar styles visually in sync with native/app/editor/parts.go
// (findPanel/findField/findOption/findCount/findButton); change both together.
var (
	findBarWrap = s.Of(
		s.Width(s.Fill), s.NoShrink(true),
		s.Background(theme.Popover), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider),
		s.TextColor(s.Palette.Text), s.Padding(4, 8), s.Gap(4),
	)
	findRow       = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End), s.Gap(2), s.Height(25))
	findInputWrap = s.Of(s.Grow(1), s.MinWidth(96), s.MaxWidth(220))
	findField     = s.Of(
		s.Width(s.Fill), s.Height(25), s.MinHeight(0), s.Padding(0, 26, 0, 6),
		s.FontSize(13), s.BorderWidth(1), s.BorderColor(theme.Divider), s.Radius(2),
		s.Background(s.Palette.Background), s.Focused(s.BorderColor(s.Palette.Focus)),
	)
	findOpts = s.Of(s.Position(s.Absolute), s.Right(3), s.Top(2), s.Direction(s.Horizontal), s.Gap(1))
	findOpt  = s.Of(
		s.Width(20), s.Height(20), s.Radius(3), s.Align(s.Center), s.Justify(s.Center),
		s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0)), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Checked(s.Background(theme.DiffAddBg), s.BorderColor(s.Palette.Focus)),
	)
	findCount = s.Of(
		s.Padding(0, 4, 0, 6), s.FontSize(12), s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted), s.SingleLine(true), tnum,
	)
	findBtn = s.Of(
		s.Width(22), s.Height(22), s.Radius(5), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
	)
	findErrText = s.Of(theme.TextXS, s.TextColor(theme.DestructiveForeground))
)

func (v *viewer) openSearch() {
	if v.phase.Peek() != phaseReady {
		return
	}
	wasOpen := v.searchOpen.Peek()
	v.searchOpen.Set(true)
	if wasOpen && v.searchInput.Valid() {
		v.searchInput.Focus()
	}
	if v.searchQuery.Peek() != "" && len(v.searchHits) == 0 && len(v.searchPending) == 0 {
		v.startSearch()
	}
}

func (v *viewer) closeSearch() {
	if !v.searchOpen.Peek() {
		return
	}
	v.searchOpen.Set(false)
	v.searchGen++
	v.cancelSearch()
	v.searchBusy = false
	v.resetSearchState()
	v.repaintVisiblePages()
	if v.rootEl.Valid() {
		v.rootEl.Focus()
	}
}

func (v *viewer) resetSearchState() {
	v.searchHits = nil
	v.searchByPage = map[int]hitRange{}
	v.searchPending = nil
	v.searchActive = -1
	v.searchCapped = false
	v.searchCount.Set(0)
	v.searchStatus.Set("")
	v.searchErr.Set("")
}

// outwardPageOrder returns 0..n-1 ordered starting at start and expanding outward.
func outwardPageOrder(n, start int) []int {
	order := make([]int, 0, n)
	order = append(order, start)
	for d := 1; len(order) < n; d++ {
		if start+d < n {
			order = append(order, start+d)
		}
		if start-d >= 0 {
			order = append(order, start-d)
		}
	}
	return order
}

func (v *viewer) startSearch() {
	v.searchGen++
	v.cancelSearch()
	v.searchBusy = false
	v.resetSearchState()
	v.repaintVisiblePages()

	q := v.searchQuery.Peek()
	pages := v.pages.Peek()
	if q == "" || len(pages) == 0 {
		return
	}
	start := v.curPage.Peek() - 1
	v.searchPending = outwardPageOrder(len(pages), start)
	v.searchStatus.Set("搜索中…")
	v.c.Post(v.pumpSearch)
}

func (v *viewer) pumpSearch() {
	if v.closed || v.searchBusy || len(v.searchPending) == 0 {
		return
	}
	pg := v.searchPending[0]
	v.searchPending = v.searchPending[1:]
	query := v.searchQuery.Peek()
	matchCase := v.searchCase.Peek()
	doc := v.doc
	docGen := v.docGen
	sGen := v.searchGen
	v.searchBusy = true

	var hits []SearchHit
	v.cancelSearch = v.rpc.Do(func(ctx context.Context) error {
		var err error
		hits, err = doc.SearchPage(ctx, pg, query, matchCase)
		return err
	}, func(err error) {
		v.searchBusy = false
		if v.closed || docGen != v.docGen || sGen != v.searchGen {
			return
		}
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				v.searchErr.Set(err.Error())
				v.searchPending = nil
			}
			return
		}
		if len(hits) > 0 {
			v.mergeSearchHits(pg, hits)
		}
		v.updateSearchStatus()
		if len(v.searchPending) > 0 {
			v.c.Post(v.pumpSearch)
		}
	})
}

func (v *viewer) mergeSearchHits(pg int, pageHits []SearchHit) {
	rem := maxTotalSearchHits - len(v.searchHits)
	if len(pageHits) > rem {
		pageHits = pageHits[:rem]
		v.searchCapped = true
		v.searchPending = nil
	} else if len(pageHits) == rem && len(v.searchPending) > 0 {
		v.searchCapped = true
		v.searchPending = nil
	}
	if len(pageHits) == 0 {
		return
	}

	block := make([]docSearchHit, len(pageHits))
	for i, h := range pageHits {
		block[i] = docSearchHit{
			page:  pg,
			start: h.Start,
			count: h.Count,
			rects: h.Rects,
		}
	}

	// Binary search for page insertion point; pages arrive as sorted blocks.
	pos := sort.Search(len(v.searchHits), func(i int) bool {
		return v.searchHits[i].page > pg
	})
	v.searchHits = slices.Insert(v.searchHits, pos, block...)

	delta := len(block)
	for p, r := range v.searchByPage {
		if r.start >= pos {
			v.searchByPage[p] = hitRange{start: r.start + delta, end: r.end + delta}
		}
	}
	v.searchByPage[pg] = hitRange{start: pos, end: pos + delta}

	if v.searchActive >= 0 {
		if v.searchActive >= pos {
			v.searchActive += delta
		}
	} else {
		// Jump to the first hit on this newly matched page (nearest current page).
		v.searchActive = pos
		v.scrollToHit(v.searchHits[v.searchActive])
	}
	v.searchCount.Set(len(v.searchHits))
	v.repaintVisiblePages()
}

func (v *viewer) updateSearchStatus() {
	n := len(v.searchHits)
	if n > 0 {
		if v.searchCapped {
			v.searchStatus.Set(fmt.Sprintf("第 %d 个，共 %d+ 个", v.searchActive+1, n))
		} else {
			v.searchStatus.Set(fmt.Sprintf("第 %d 个，共 %d 个", v.searchActive+1, n))
		}
		return
	}
	if len(v.searchPending) > 0 {
		v.searchStatus.Set("搜索中…")
		return
	}
	v.searchStatus.Set("无结果")
}

func (v *viewer) stepSearch(delta int) {
	n := len(v.searchHits)
	if n == 0 {
		return
	}
	if v.searchActive < 0 {
		v.searchActive = 0
	} else {
		v.searchActive = (v.searchActive + delta + n) % n
	}
	v.updateSearchStatus()
	v.scrollToHit(v.searchHits[v.searchActive])
	v.repaintVisiblePages()
}

func (v *viewer) scrollToHit(h docSearchHit) {
	pages := v.pages.Peek()
	v.pinnedPage = h.page
	v.curPage.Set(h.page + 1)
	viewH := v.list.Bounds().H
	if len(h.rects) > 0 && viewH > 0 {
		sz := pages[h.page].size.Peek()
		pageH := float32(sz.Height * ptToDIP * v.effectiveZoom.Peek())
		nr := h.rects[0]
		y := pageGap/2 + nr.Top*pageH
		bandH := max(24, (nr.Bottom-nr.Top)*pageH+24)
		if y+bandH <= viewH-24 {
			// Match is near the top of the page: align the page at viewport top
			// so the target page becomes the active current page cleanly.
			v.list.ScrollTo(h.page, s.Start)
		} else {
			v.list.Reveal(h.page, max(0, y-80), bandH+160)
		}
	} else {
		v.list.ScrollTo(h.page, s.Start)
	}
	v.onVisible(h.page, min(len(pages), h.page+1))
}

func (v *viewer) searchBar() {
	ui.Column().Style(findBarWrap).Role(ui.RoleGroup).Label("PDF 查找").Children(func() {
		ui.Row().Style(findRow).Children(func() {
			ui.Box().Style(findInputWrap).Children(func() {
				in := ui.TextInput(v.searchQuery).
					Placeholder("查找").
					OnTextKey(func(ev ui.TextKey) bool {
						switch ev.Key {
						case ui.KeyEnter:
							if ev.Mods&ui.Shift != 0 {
								v.stepSearch(-1)
							} else {
								v.stepSearch(1)
							}
							return true
						case ui.KeyEscape:
							v.closeSearch()
							return true
						}
						return false
					})
				in.SetTextSelection(0, len([]rune(v.searchQuery.Peek())))
				in.AutoFocus().Label("查找").Style(findField).Ref(&v.searchInput)
				ui.Row().Style(findOpts).Children(func() {
					ui.ButtonBase().Style(findOpt).Label("区分大小写").Tooltip("区分大小写").
						Checked(v.searchCase).
						OnClick(func() { v.searchCase.Set(!v.searchCase.Peek()) }).
						Children(func() { icon.Of(icon.CaseSensitive, 15) })
				})
			})
			ui.Text(v.searchStatus.Get).Style(findCount)
			noHits := func() bool { return v.searchCount.Get() == 0 }
			ui.ButtonBase().Style(findBtn).Label("上一个匹配项").Tooltip("上一个匹配项").
				Disabled(noHits).OnClick(func() { v.stepSearch(-1) }).
				Children(func() { icon.Of(icon.ArrowUp, 15) })
			ui.ButtonBase().Style(findBtn).Label("下一个匹配项").Tooltip("下一个匹配项").
				Disabled(noHits).OnClick(func() { v.stepSearch(1) }).
				Children(func() { icon.Of(icon.ArrowDown, 15) })
			ui.ButtonBase().Style(findBtn).Label("关闭").Tooltip("关闭").
				OnClick(v.closeSearch).
				Children(func() { icon.Of(icon.X, 15) })
		})
		ui.Show(func() bool { return v.searchErr.Get() != "" }, func() {
			ui.Text(v.searchErr.Get).Style(findErrText)
		})
	})
}

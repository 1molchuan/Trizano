//go:build !js

package pdf

import (
	"context"
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
)

type tocNode struct {
	title     string
	pageIndex int
	depth     int
	expanded  bool
	children  []*tocNode
}

const (
	// tocDefaultWidth is wide enough for typical paper section titles while
	// leaving room for the page canvas; users can drag the right handle within
	// [tocMinWidth, tocMaxWidth].
	tocDefaultWidth float32 = 260
	tocMinWidth     float32 = 180
	tocMaxWidth     float32 = 480
)

func clampTOCWidth(w float32) float32 {
	return max(tocMinWidth, min(tocMaxWidth, w))
}

var (
	tocSidebar = s.Of(
		s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0),
		s.Background(theme.Sidebar.Alpha(0.65)), s.Overflow(s.Scroll),
		s.Padding(6, 4), s.Gap(2),
	)
	tocRow = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Width(s.Fill), s.MinHeight(26), s.Padding(3, 6),
		s.Radius(theme.RadiusSM), theme.TextXS, s.TextColor(s.Palette.Text),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	tocRowActive = s.Of(
		tocRow, s.Background(s.Palette.SurfaceHover), s.FontWeight(s.Medium),
	)
	tocChev = s.Of(
		s.Width(16), s.Height(16), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(theme.RadiusSM), s.TextColor(s.Palette.TextMuted),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	tocLeafSpacer = s.Of(s.Width(16), s.Height(16), s.NoShrink(true))
	tocTitle      = s.Of(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
	tocHint       = s.Of(s.Padding(12), theme.TextXS, s.TextColor(s.Palette.TextMuted))
)

// buildTOCTree converts pre-order flattened bookmarks into a nested tree.
func buildTOCTree(items []Bookmark) []*tocNode {
	var roots []*tocNode
	var stack []*tocNode
	for _, bm := range items {
		node := &tocNode{
			title:     bm.Title,
			pageIndex: bm.PageIndex,
			depth:     bm.Depth,
			// Expand top-level entries by default so 2nd-level sections are immediately reachable.
			expanded: bm.Depth == 0,
		}
		for len(stack) > 0 && stack[len(stack)-1].depth >= bm.Depth {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, node)
		} else {
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, node)
		}
		stack = append(stack, node)
	}
	return roots
}

// activeTOCNode returns the single visible outline item representing curPageIdx:
// the last entry in document order whose target page <= curPageIdx, mapped up
// to its outermost collapsed ancestor when that entry is hidden inside a
// collapsed subtree.
func activeTOCNode(roots []*tocNode, curPageIdx int) *tocNode {
	var best *tocNode
	var walk func(nodes []*tocNode, collapsedAncestor *tocNode)
	walk = func(nodes []*tocNode, collapsedAncestor *tocNode) {
		for _, n := range nodes {
			visible := n
			if collapsedAncestor != nil {
				visible = collapsedAncestor
			}
			if n.pageIndex >= 0 && n.pageIndex <= curPageIdx {
				best = visible
			}
			if len(n.children) > 0 {
				nextCollapsed := collapsedAncestor
				if nextCollapsed == nil && !n.expanded {
					nextCollapsed = n
				}
				walk(n.children, nextCollapsed)
			}
		}
	}
	walk(roots, nil)
	return best
}

func (v *viewer) toggleTOC() {
	next := !v.tocOpen.Peek()
	v.tocOpen.Set(next)
	if next && !v.tocLoaded && !v.tocLoading.Peek() {
		v.loadBookmarks()
	}
}

func (v *viewer) loadBookmarks() {
	if v.closed {
		return
	}
	doc := v.doc
	docGen := v.docGen
	v.tocLoading.Set(true)
	v.tocErr.Set("")
	var items []Bookmark
	v.cancelTOC = v.rpc.Do(func(ctx context.Context) error {
		var err error
		items, err = doc.Bookmarks(ctx)
		return err
	}, func(err error) {
		v.tocLoading.Set(false)
		if v.closed || docGen != v.docGen {
			return
		}
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				v.tocErr.Set(err.Error())
			}
			return
		}
		v.tocLoaded = true
		v.tocRoots.Set(buildTOCTree(items))
	})
}

func (v *viewer) tocPanel() {
	active := ui.NewMemo(func() *tocNode {
		_ = v.tocExpanded.Get()
		return activeTOCNode(v.tocRoots.Get(), v.curPage.Get()-1)
	})
	ui.Column().Style(tocSidebar, s.Width(v.tocWidth.Get)).Role(ui.RoleTree).Label("PDF 目录").Children(func() {
		ui.Show(v.tocLoading.Get, func() {
			ui.Text("正在加载目录…").Style(tocHint)
		}, func() {
			ui.Show(func() bool { return v.tocErr.Get() != "" }, func() {
				ui.Text(v.tocErr.Get).Style(tocHint, s.TextColor(theme.DestructiveForeground))
			}, func() {
				ui.DynamicOn(func() int {
					_ = v.tocRoots.Get()
					return v.tocExpanded.Get()
				}, func(_ int) {
					v.renderTOCNodes(v.tocRoots.Peek(), active.Get)
				})
			})
		})
	})
}

func (v *viewer) renderTOCNodes(nodes []*tocNode, activeNode func() *tocNode) {
	for _, node := range nodes {
		n := node
		indent := s.Padding(3, 6, 3, float32(6+n.depth*14))
		isActive := func() bool { return activeNode() == n }
		ui.Row().Style(s.Dynamic(func() s.Attr {
			if isActive() {
				return s.Of(tocRowActive, indent)
			}
			return s.Of(tocRow, indent)
		})).Role(ui.RoleTreeItem).Checked(isActive).Label(n.title).Children(func() {
			if len(n.children) > 0 {
				ui.ButtonBase().Style(tocChev).Label("展开或折叠 " + n.title).OnClick(func() {
					n.expanded = !n.expanded
					v.tocExpanded.Set(v.tocExpanded.Peek() + 1)
				}).Children(func() {
					ic := icon.Of(icon.ChevronRight, 13)
					if n.expanded {
						ic.Style(s.Rotate(90))
					}
				})
			} else {
				ui.Box().Style(tocLeafSpacer)
			}
			ui.Text(n.title).Style(tocTitle, s.Cursor(s.CursorPointer)).
				Tooltip(n.title).
				OnClick(func() {
					if n.pageIndex >= 0 {
						v.jumpToPage(n.pageIndex)
					}
				})
		})
		if n.expanded && len(n.children) > 0 {
			v.renderTOCNodes(n.children, activeNode)
		}
	}
}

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

var (
	tocSidebar = s.Of(
		s.Width(200), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.Divider),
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

func (v *viewer) toggleTOC() {
	next := !v.tocOpen.Peek()
	v.tocOpen.Set(next)
	if next && !v.tocLoaded && !v.tocLoading.Peek() {
		v.loadBookmarks()
	}
}

func (v *viewer) loadBookmarks() {
	if v.closed || v.doc == nil {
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
	ui.Column().Style(tocSidebar).Role(ui.RoleTree).Label("PDF 目录").Children(func() {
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
					v.renderTOCNodes(v.tocRoots.Peek())
				})
			})
		})
	})
}

func (v *viewer) renderTOCNodes(nodes []*tocNode) {
	for _, node := range nodes {
		n := node
		indent := s.Padding(3, 6, 3, float32(6+n.depth*14))
		ui.Row().Style(s.Dynamic(func() s.Attr {
			if n.pageIndex >= 0 && v.curPage.Get() == n.pageIndex+1 {
				return s.Of(tocRowActive, indent)
			}
			return s.Of(tocRow, indent)
		})).Role(ui.RoleTreeItem).Label(n.title).Children(func() {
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
			ui.ButtonBase().Style(tocTitle, s.Direction(s.Horizontal), s.Align(s.Center), s.Cursor(s.CursorPointer)).
				Label(n.title).
				Tooltip(n.title).
				OnClick(func() {
					if n.pageIndex >= 0 {
						v.jumpToPage(n.pageIndex)
					}
				}).
				Children(func() {
					ui.Text(n.title).Style(tocTitle)
				})
		})
		if n.expanded && len(n.children) > 0 {
			v.renderTOCNodes(n.children)
		}
	}
}

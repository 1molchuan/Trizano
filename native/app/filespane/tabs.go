package filespane

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The file tabs (FileTabs): compact Cursor-style tabs, each with a dot of
// unsaved edits in the close slot that turns into a close button on hover,
// the preview tab in italics until pinned, "+N −M" when awaiting review, and
// a menu on the secondary button.

var (
	// The strip: me-1, gap-0.5, scrolling sideways.
	strip = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Grow(1), s.MinWidth(0), s.Margin(0, 4, 0, 0), s.Overflow(s.ScrollX))
	// A tab: h-7 rounded-md ps-2 pe-0.5 gap-1 text-[13px]; the one shown
	// bg-selected in the foreground, the others subtle, bg-accent hovered.
	tab = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.NoShrink(true), s.Gap(4), s.Radius(theme.RadiusMD), s.Padding(0, 2, 0, 8), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(theme.Subtle),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	tabOn     = s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfacePressed)))
	tabButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.Padding(0, 2, 0, 0), s.Cursor(s.CursorPointer))
	tabName   = s.Of(s.MaxWidth(176), s.SingleLine(true))
	// The agent changing the file: size-1.5 rounded-full bg-clay, pulsing.
	editingDot = s.Of(theme.Dot, s.Background(theme.Clay))
	// "+N −M": font-mono text-[11px] tabular-nums, gap-1.
	tabStat = s.Of(s.Direction(s.Horizontal), s.Gap(4), s.NoShrink(true), theme.Mono, s.FontSize(11), s.FontFeatures("tnum"))
	// The close slot: size-5 rounded, bg-accent hovered.
	closeSlot = s.Of(theme.Ghost, s.Padding(0), s.BorderWidth(0), s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	dirtyDot = s.Of(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.Text.Alpha(0.75)), s.Position(s.Absolute))
	// Without unsaved edits: 60% on the tab shown, and 0 on the others until
	// the tab is hovered.
	closeShown  = s.Of(s.Opacity(0.6), s.Hover(s.Opacity(1)))
	closeHidden = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(0.6)), s.Hover(s.Opacity(1)))
	// With them, the dot shows until the tab is hovered.
	closeDirty = s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)))
	dotDirty   = s.GroupHover(s.Opacity(0))
)

// tabStrip is the pane's own tabs, and what goes with them: the Markdown
// file's switch, the editor's button, and the run button.
func (pn *pane) tabStrip() {
	ui.Row().Style(tabsRow).Children(func() {
		pn.fileTabs()
		ui.Show(func() bool { return pn.active.Get() != "" }, func() {
			pn.markdownButton()
			pn.editButton()
		})
		pn.runButton()
	})
}

// fade is how wide the strip fades out at an end with more tabs past it.
const fade = 24

// fadeOf is the mask of the strip, which fades out at each end that has more
// tabs past it (FileTabs' mask-image).
func fadeOf(start, end bool, width float32) ui.Mask {
	black, edge := s.RGB(0, 0, 0), float32(fade)/width
	from, to := black, black
	if start {
		from = s.Transparent
	}
	if end {
		to = s.Transparent
	}
	return ui.Mask{Image: ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: from, At: 0}, {Color: black, At: edge}, {Color: black, At: 1 - edge}, {Color: to, At: 1}}}}
}

func (pn *pane) fileTabs() {
	els := map[string]ui.Element{}
	place := ui.NewScrollState()
	list := ui.Row().Style(strip).Role(ui.RoleTabList).Label("打开的文件").TrackScroll(place)
	width := list.Size()
	list.Children(func() {
		ui.For(pn.tabs.Get, func(path string) string { return path }, func(path string) {
			el := pn.tab(path)
			els[path] = el
			ui.OnCleanup(func() { delete(els, path) })
		})
	})
	type more struct {
		start, end bool
		width      float32
	}
	ui.Watch(func() more {
		return more{place.X() > 0, place.X() < place.MaxX()-1, width.Get().Width}
	}, func(m, _ more) {
		if m.width == 0 || !m.start && !m.end {
			list.Mask()
			return
		}
		list.Mask(fadeOf(m.start, m.end, m.width))
	})
	// The tab shown scrolls into sight.
	ui.Watch(pn.active.Get, func(path, _ string) {
		if el, ok := els[path]; ok {
			el.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
}

// tab makes one file's tab.
func (pn *pane) tab(path string) ui.Element {
	name := baseName(path)
	selected := func() bool { return pn.active.Get() == path }
	preview := func() bool { return pn.preview.Get() == path }
	dirty := ui.NewMemo(func() bool { return !IsExternal(path) && pn.ed.Dirty(pn.wsKey, path) })
	file := ui.NewMemo(func() *nodev1.ReviewFile { return pn.reviewFiles.Get()[path] })
	editing := func() bool { return pn.editing.Get() == path }
	row := ui.Row().Group().Style(tab, s.When(selected, tabOn))
	row.Children(func() {
		ui.Row().Style(tabButton).Role(ui.RoleTab).Checked(selected).Label(name).Tooltip(path).OnClick(func() { pn.ps.SelectFile(pn.wsKey, path) }).
			OnPointer(func(ev ui.PointerEvent) {
				switch {
				case ev.Kind != ui.PointerPress:
				case ev.Button == 2:
					pn.closeTabs([]string{path})
				case ev.Button == 0 && ev.Clicks == 2:
					pn.ps.PinFile(pn.wsKey, path)
				}
			}).Children(func() {
			icon.Seti(path, 14, 13)
			ui.Text(name).Style(tabName, s.Italic(preview))
			ui.Show(editing, func() {
				ui.Box().Style(editingDot).Role(ui.RoleStatus).Label("智能体正在修改").Tooltip("智能体正在修改")
			})
			ui.Show(func() bool { f := file.Get(); return f.GetAdded() > 0 || f.GetRemoved() > 0 }, func() {
				ui.Row().Style(tabStat).Children(func() {
					ui.Text(func() string { return "+" + itoa(int(file.Get().GetAdded())) }).Style(s.TextColor(theme.DiffAdd)).Hidden(func() bool { return file.Get().GetAdded() == 0 })
					ui.Text(func() string { return "−" + itoa(int(file.Get().GetRemoved())) }).Style(s.TextColor(theme.DiffDel)).Hidden(func() bool { return file.Get().GetRemoved() == 0 })
				})
			})
		})
		ui.Button("").Label("关闭 " + name).Style(closeSlot).OnClick(func() { pn.closeTabs([]string{path}) }).Children(func() {
			ui.Box().Style(dirtyDot, dotDirty).Role(ui.RoleStatus).Label("未保存").Hidden(func() bool { return !dirty.Get() })
			icon.Of(icon.X, 12).Style(s.Dynamic(func() s.Attr {
				switch {
				case dirty.Get():
					return closeDirty
				case selected():
					return closeShown
				}
				return closeHidden
			}))
		})
	})
	contextMenu(row, 0, func(m *ui.MenuParts) {
		tabs := pn.tabs.Peek()
		others := slices.DeleteFunc(slices.Clone(tabs), func(t string) bool { return t == path })
		right := tabs[slices.Index(tabs, path)+1:]
		menuItem(m, nil, "关闭").OnClick(func() { pn.closeTabs([]string{path}) })
		menuItem(m, nil, "关闭其他").Disabled(len(others) == 0).OnClick(func() { pn.closeTabs(others) })
		menuItem(m, nil, "关闭右侧").Disabled(len(right) == 0).OnClick(func() { pn.closeTabs(slices.Clone(right)) })
		if path != settings.IDEJSONPath {
			separator(m)
			menuItem(m, nil, "复制相对路径").OnClick(func() { pn.f.copyPath(path, "已复制相对路径") })
		}
	})
	return row
}

// closeTabs closes the tabs of paths one after the other, asking first
// about each with unsaved edits; one not discarded stops the rest.
func (pn *pane) closeTabs(paths []string) { CloseTabs(pn.c, pn.ed, pn.ps, pn.wsKey, paths) }

// CloseTabs closes the tabs of a workspace's files one after the other,
// asking first about each with unsaved edits (closeFileTab); one not
// discarded stops the rest.
func CloseTabs(c *ui.Context, ed *editor.Models, ps *layout.Panes, wsKey string, paths []string) {
	if len(paths) == 0 {
		return
	}
	path, rest := paths[0], paths[1:]
	close := func() {
		if !IsExternal(path) {
			ed.Close(wsKey, path)
		}
		ps.CloseFile(wsKey, path)
		CloseTabs(c, ed, ps, wsKey, rest)
	}
	if IsExternal(path) || !slices.Contains(ed.DirtyPaths(wsKey), path) {
		close()
		return
	}
	toast.Confirm(c, toast.Request{Title: "放弃对「" + baseName(path) + "」的未保存修改？", Description: "关闭标签页后，未保存的编辑内容将会丢失。",
		Action: "放弃并关闭", Destructive: true}, func(yes bool) {
		if yes {
			close()
		}
	})
}

// CloseAllTabs closes every tab of a workspace's files, asking once for all
// the unsaved edits they hold, not about each (closeAllFileTabs).
func CloseAllTabs(c *ui.Context, ed *editor.Models, ps *layout.Panes, wsKey string) {
	tabs := slices.Clone(ps.Files(wsKey).Tabs)
	dirty := 0
	for _, path := range tabs {
		if !IsExternal(path) && slices.Contains(ed.DirtyPaths(wsKey), path) {
			dirty++
		}
	}
	closeAll := func() {
		for _, path := range tabs {
			if !IsExternal(path) {
				ed.Close(wsKey, path)
			}
			ps.CloseFile(wsKey, path)
		}
	}
	if dirty == 0 {
		closeAll()
		return
	}
	toast.Confirm(c, toast.Request{Title: "放弃 " + itoa(dirty) + " 个文件的未保存修改并关闭全部标签？", Description: "关闭后，未保存的编辑内容将会丢失。",
		Action: "全部放弃并关闭", Destructive: true}, func(yes bool) {
		if yes {
			closeAll()
		}
	})
}

// save saves the file; a conflict with the disk the editor shows itself.
func (pn *pane) save(path string) {
	pn.ed.Save(pn.wsKey, path, func(err error) {
		if err != nil {
			toast.Show(pn.c, toast.Toast{Title: "保存失败", Description: toast.Message(err), Tone: toast.Error})
		}
	})
}

// latestChange is the workspace file the newest tool call of the turn under
// way changes, "" for none (latestFileChange with turnOnly).
func latestChange(items []*state.Item, ws *nodev1.Workspace, worktree string) string {
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i].Value.Get()
		if it.GetTurnEnd() != nil {
			return ""
		}
		changes := worklog.ChangesOf(it.GetTool())
		for j := len(changes) - 1; j >= 0; j-- {
			if target := TargetOf(ws, worktree, changes[j].GetPath()); !target.External && target.Path != "" {
				return target.Path
			}
		}
	}
	return ""
}

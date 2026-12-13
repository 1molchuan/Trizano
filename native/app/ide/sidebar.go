package ide

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

// activityViews are the activity bar's buttons, with the command whose keys
// their tooltips name.
var activityViews = []struct {
	view  layout.IDEView
	title string
	icon  *ui.SVG
	cmd   keys.Command
}{
	{layout.IDEFiles, "资源管理器", icon.Files, keys.PaneFiles},
	{layout.IDESearch, "搜索", icon.Search, ""},
	{layout.IDEReview, "待审阅", icon.CircleDot, ""},
	{layout.IDEGit, "源代码管理", icon.GitBranch, keys.PaneDiff},
	{layout.IDEExtensions, "扩展", icon.Blocks, ""},
}

var (
	// The activity bar at the side: w-11 flex-col gap-0.5 py-1.5, a line at
	// its inner edge; at the top of the sidebar: h-9 px-1.5, a line below.
	activitySide = s.Of(s.Width(activityWidth), s.NoShrink(true), s.Align(s.Center), s.Gap(2), s.Padding(6, 0), s.Background(theme.Sidebar), s.BorderColor(theme.Divider))
	activityTop  = s.Of(row, s.Height(36), s.NoShrink(true), s.Gap(2), s.Padding(0, 6), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	// A button of it: h-10 w-11 at the side, h-9 w-8 at the top, muted till
	// on or hovered.
	activityBtn = s.Of(bare, s.Justify(s.Center), s.NoShrink(true), s.Position(s.Relative), muted, s.Hover(s.TextColor(s.Palette.Text)))
	// The mark of the view shown: a 2 DIP bar of the text color.
	activityMark = s.Of(s.Position(s.Absolute), s.Radius(1), s.Background(s.Palette.Text))
	// The count on a button: h-3.5 min-w-3.5 rounded-full bg-info px-1
	// text-[9px] font-semibold text-white.
	activityBadge = s.Of(s.Position(s.Absolute), s.Height(14), s.MinWidth(14), s.Padding(0, 4), s.Radius(7), s.Background(theme.Info), s.TextColor(theme.White),
		s.FontSize(9), s.FixedLineHeight(12), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.Align(s.Center), s.Justify(s.Center))
)

// activityBar is the row or column of the views' buttons.
func (b *bench) activityBar(top bool) {
	swapped := func() bool { return b.set.IDESideBarLocation.Get() == settings.SideRight }
	badge := func(v layout.IDEView) int {
		switch v {
		case layout.IDEReview:
			return b.reviewFiles()
		case layout.IDEGit:
			return len(b.tree.Status.Get().GetFiles())
		}
		return 0
	}
	box := ui.Column().Role(ui.RoleNavigation).Label("活动栏")
	if top {
		box.Style(activityTop)
	} else {
		box.Style(activitySide, s.Dynamic(func() s.Attr {
			if swapped() {
				return s.BorderWidth(0, 0, 0, 1)
			}
			return s.BorderWidth(0, 1, 0, 0)
		}))
	}
	if top {
		box.Style(s.Direction(s.Horizontal))
	}
	box.Children(func() {
		for _, v := range activityViews {
			on := func() bool { return b.lay.Sidebar.Get() && b.lay.View.Get() == v.view }
			tip := func() string { return v.title }
			if v.cmd != "" {
				tip = panes.Hint(v.title, v.cmd)
			}
			btn := ui.ButtonBase().Label(v.title).Tooltip(tip).Checked(on).Style(activityBtn, s.When(on, s.TextColor(s.Palette.Text)))
			if top {
				btn.Style(s.Width(32), s.Height(36))
			} else {
				btn.Style(s.Width(activityWidth), s.Height(40))
			}
			btn.OnClick(func() { b.lay.Show(v.view) }).Children(func() {
				icon.Of(v.icon, 16)
				ui.Show(on, func() {
					switch {
					case top:
						ui.Box().Style(activityMark, s.Left(6), s.Right(6), s.Bottom(0), s.Height(2))
					default:
						ui.Box().Style(activityMark, s.Top(8), s.Bottom(8), s.Width(2), s.Dynamic(func() s.Attr {
							if swapped() {
								return s.Right(0)
							}
							return s.Left(0)
						}))
					}
				})
				ui.Show(func() bool { return badge(v.view) > 0 }, func() {
					at := s.Of(s.Right(6), s.Top(6))
					if top {
						at = s.Of(s.Right(2), s.Top(4))
					}
					ui.Text(func() string {
						if n := badge(v.view); n > 99 {
							return "99+"
						} else {
							return strconv.Itoa(n)
						}
					}).Style(activityBadge, at)
				})
			})
		}
	})
}

// primarySidebar is the activity bar when it is at the top, the view shown,
// and the handle that drags its width.
func (b *bench) primarySidebar() {
	l := b.lay
	swapped := func() bool { return b.set.IDESideBarLocation.Get() == settings.SideRight }
	at := func(offset float32) float64 {
		avail := float64(b.row.Size().Peek().Width) - 2
		if b.set.IDEActivityBarLocation.Peek() == settings.BarDefault {
			avail -= activityWidth
		}
		room := min(sidebarMax, max(sidebarMin, avail-editorMin-b.auxWidth()))
		d := float64(offset)
		if swapped() {
			d = -d
		}
		return clamp(b.fitted.Peek().sidebar+d, sidebarMin, room)
	}
	ui.Show(l.Sidebar.Get, func() {
		ui.Column().Style(sideBox, s.Width(func() s.Length {
			if live := b.sidebarLive.Get(); live > 0 {
				return s.Px(float32(live))
			}
			return s.Px(float32(b.fitted.Get().sidebar))
		})).Children(func() {
			ui.Show(func() bool { return b.set.IDEActivityBarLocation.Get() == settings.BarTop }, func() { b.activityBar(true) })
			ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.DynamicOn(l.View.Get, func(v layout.IDEView) {
					switch v {
					case layout.IDEFiles:
						b.explorer()
					case layout.IDESearch:
						b.search()
					case layout.IDEReview:
						b.reviewView()
					case layout.IDEGit:
						b.scm()
					case layout.IDEExtensions:
						b.extensions()
					}
				})
			})
		})
		panes.Handle(true, "调整主侧栏宽度", func(offset float32) { b.sidebarLive.Set(at(offset)) }, func(offset float32) {
			v := at(offset)
			b.sidebarLive.Set(0)
			layout.Set(l, l.SidebarWidth, v)
		})
	})
}

// auxWidth is the chat's width while it is open, as it is drawn.
func (b *bench) auxWidth() float64 {
	if b.lay.Aux.Peek() {
		return b.fitted.Peek().aux
	}
	return 0
}

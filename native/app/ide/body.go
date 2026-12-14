package ide

import (
	"path"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// The editor group: bg-background, flex-1.
	editorBox = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background))
	// Its tabs' row: h-9 gap-1 border-b bg-sidebar ps-1 pe-1.5.
	tabsBox = s.Of(row, s.Height(36), s.NoShrink(true), s.Gap(4), s.Padding(0, 6, 0, 4), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(theme.Sidebar))
	// The path's row: h-6 gap-1 ps-2.5 pe-1.
	pathBox = s.Of(row, s.Height(24), s.NoShrink(true), s.Gap(4), s.Padding(0, 4, 0, 10))
	// The tag of the settings file: rounded-md border bg-accent/60 px-1.5
	// py-0.5 text-[11px], muted.
	tagBox = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(0.6)), s.FontSize(11), s.FixedLineHeight(16), muted)
	// "跟随": h-6 rounded-md px-1.5 text-xs.
	followButton = s.Of(bare, s.Height(24), s.NoShrink(true), s.Gap(4), s.Padding(0, 6), s.Radius(theme.RadiusMD), theme.TextXS, muted,
		s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.7)), s.TextColor(s.Palette.Text)))
	followOn = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))
	// The empty editor: the mark faint, the shortcuts in a grid of two
	// columns, gap-x-6 gap-y-2.5.
	emptyBox   = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(24), s.FontSize(13), s.FixedLineHeight(20), muted)
	hintRow    = s.Of(row, s.Gap(24))
	hintTitle  = s.Of(s.Width(112), s.TextAlign(s.End))
	keyCap     = s.Of(s.Padding(2, 4), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), theme.Mono, s.FontSize(10), s.FixedLineHeight(16))
	panelTitle = s.Of(row, s.Height(32), s.NoShrink(true), s.Gap(8), s.Padding(0, 6, 0, 12))
	// "终端" in the panel's title: border-b border-foreground py-1 text-[11px]
	// font-medium uppercase tracking-wider.
	panelTab = s.Of(s.Padding(4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Text), s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Medium))
)

// hints are the shortcuts the empty editor lists (HINTS).
var hints = []struct {
	title string
	cmd   keys.Command
}{
	{"跳转到文件", keys.FilePicker},
	{"命令面板", keys.PaletteToggle},
	{"切换终端", keys.PaneTerminal},
	{"显示/隐藏侧栏", keys.SidebarToggle},
	{"选区加入对话", keys.EditorQuote},
	{"保存文件", keys.FileSave},
}

// bodyColumn is the editor group over the bottom panel.
func (b *bench) bodyColumn(place *panes.Placement, props panes.Props) {
	l := b.lay
	col := ui.Column().Style(bodyBox)
	// Once shown, the terminals stay made for as long as a retained pane
	// does after it is folded away, then go.
	unmount := func() {}
	ui.Watch(l.Panel.Get, func(on, _ bool) {
		unmount()
		unmount = func() {}
		switch {
		case on:
			b.panelMounted.Set(true)
		case b.panelMounted.Peek():
			unmount = b.c.After(panes.RetainFor, func() { b.panelMounted.Set(false) })
		}
	})
	ui.OnCleanup(func() { unmount() })
	height := func(offset float32) float64 {
		return clamp(l.PanelHeight.Peek()-float64(offset), panelMin, float64(col.Size().Peek().Height)*panelShare)
	}
	col.Children(func() {
		area := b.editorArea()
		// The terminals stay made while the panel is folded, for a while.
		ui.Show(b.panelMounted.Get, func() {
			ui.Column().Style(s.NoShrink(true)).Hidden(func() bool { return !l.Panel.Get() }).Children(func() {
				panes.Handle(false, "调整终端面板高度", func(offset float32) { b.panelLive.Set(height(offset)) }, func(offset float32) {
					v := height(offset)
					b.panelLive.Set(0)
					layout.Set(l, l.PanelHeight, v)
				})
				ui.Column().Role(ui.RoleRegion).Label("终端面板").Style(s.MinHeight(0), s.Background(s.Palette.Background), s.Height(func() s.Length {
					if live := b.panelLive.Get(); live > 0 {
						return s.Px(float32(live))
					}
					return s.Px(float32(l.PanelHeight.Get()))
				})).OnFocusLeave(func() { b.backToEditor(area) }).Children(func() {
					terminals := func() bool { return b.panelTab.Get() == tabTerminal }
					ui.Row().Style(panelTitle, s.Gap(16)).Children(func() {
						b.panelTabs()
						ui.Box().Style(s.Grow(1))
						ui.Row().Style(row).Hidden(func() bool { return !terminals() }).Children(place.Actions)
						iconButton(icon.X, "收起面板", 28, 16).Style(s.Radius(theme.RadiusLG), s.TextColor(theme.Subtle)).OnClick(func() { l.Panel.Set(false) })
					})
					ui.Column().Style(s.Grow(1), s.MinHeight(0)).Hidden(func() bool { return !terminals() }).Children(func() { b.hooks.Terminal(props) })
					ui.Show(func() bool { return !terminals() }, b.problemsView)
				})
			})
		})
	})
}

// backToEditor checks the files shown against the disk as the keyboard
// went from the panel to the editor group: what was run in a terminal may
// have changed them.
func (b *bench) backToEditor(area ui.Element) {
	b.c.Post(func() {
		if area.FocusWithin() {
			editor.For(b.m).Check(b.wsKey)
		}
	})
}

// editorArea is the editor group: the open files as tabs, the open file's
// path, and the file in the editor; with none open, the shortcuts to start
// from (EditorArea). It returns the group.
func (b *bench) editorArea() ui.Element {
	key := b.wsKey
	active := func() string { return b.ps.Files(key).Active }
	reviewing := func() bool { return b.ps.Files(key).Reviewing }
	settingsFile := func() bool { return settings.IsDocument(active()) }
	external := func() bool { return filespane.IsExternal(active()) }
	return ui.Column().Role(ui.RoleRegion).Label("编辑器").Style(editorBox).Children(func() {
		ui.Show(func() bool { return len(b.ps.Files(key).Tabs) > 0 }, func() {
			ui.Row().Style(tabsBox).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					b.part.Tabs()
					ui.Show(func() bool { return active() != "" && !reviewing() }, b.part.MarkdownButton)
					ui.Show(func() bool { return active() != "" && !reviewing() && !external() && !settingsFile() }, b.part.RunButton)
				})
				ui.Show(func() bool { return b.place.Get().Session != "" }, b.followToggle)
			})
		})
		ui.Show(func() bool { return active() != "" }, func() {
			ui.Row().Style(pathBox).Children(func() {
				ui.Show(settingsFile, func() {
					ui.Row().Style(row, s.Gap(8), s.MinWidth(0)).Tooltip(active).Children(func() {
						ui.Text(func() string {
							if active() == settings.SnippetsPath {
								return "用户片段"
							}
							return "本机设置"
						}).Style(tagBox)
						ui.Text(func() string { return path.Base(active()) }).Style(oneLine, s.FontSize(13), s.TextColor(theme.Subtle))
					})
				}, func() { ui.Show(external, b.part.External, b.part.Crumb) })
				ui.Show(func() bool { return !reviewing() }, func() {
					ui.Show(func() bool { return b.queue.pending(active()) != nil }, func() {
						ui.Button("审阅此文件").Style(followButton).OnClick(func() { b.ps.ShowReviewFile(key, active()) })
					})
					b.part.Menu()
				})
			})
			ui.Show(reviewing, b.queue.view, func() {
				b.modeBar()
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Position(s.Relative)).Children(b.part.File)
			})
		}, func() {
			ui.Column().Style(emptyBox).Children(func() {
				ui.Image(icon.Logo).Style(s.Width(80), s.Height(80), s.Opacity(0.15))
				ui.Show(func() bool { return b.place.Get().Session != "" }, b.followToggle)
				ui.Column().Style(s.Gap(10)).Children(func() {
					for _, h := range hints {
						ui.DynamicOn(func() string { return keys.KeysOf(h.cmd) }, func(on string) {
							if on == "" {
								return
							}
							ui.Row().Style(hintRow).Children(func() {
								ui.Text(h.title).Style(hintTitle)
								ui.Row().Style(s.Gap(4), s.Width(112)).Children(func() {
									for _, k := range keys.Caps(on) {
										ui.Text(k).Style(keyCap)
									}
								})
							})
						})
					}
				})
			})
		})
	})
}

// followToggle is "跟随": whether the editor goes to each file the agent
// changes; picking a file by hand pauses it.
func (b *bench) followToggle() {
	on := func() bool { return b.ps.FollowAgent(b.at.Get()) }
	label := func() string {
		if on() {
			return "正在跟随智能体修改的文件（点击暂停）"
		}
		return "已暂停跟随智能体（点击开启）"
	}
	ui.ButtonBase().Label("跟随").Tooltip(label).Checked(on).Style(followButton, s.When(on, followOn)).OnClick(func() {
		b.ps.SetFollowAgent(b.at.Peek(), !on())
	}).Children(func() {
		icon.Of(icon.LocateFixed, 14).Style(s.Dynamic(func() s.Attr {
			if on() {
				return s.TextColor(s.Palette.Accent)
			}
			return s.Of()
		}))
		ui.Text("跟随")
	})
}

package editor

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	host     = s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Background(s.Palette.Background))
	area     = s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
	fill     = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	skeleton = s.Of(s.Gap(10), s.Padding(16))
	bone     = s.Of(s.Height(16), s.Radius(theme.RadiusSM), s.Background(theme.Muted))
	empty    = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24), theme.TextSM, s.TextColor(s.Palette.TextMuted))

	// A control floating over the editor: bg-popover/92 in a border-line ring.
	floating = s.Of(s.BorderWidth(1), s.BorderColor(theme.Divider), s.Background(theme.Popover.Alpha(0.92)))
	pointer  = s.Cursor(s.CursorPointer)
	dimmed   = s.Disabled(s.Opacity(0.5))
	medium   = s.FontWeight(s.Medium)
	kbd      = s.Of(s.FontSize(10), s.TextColor(s.Palette.TextMuted))

	// Selection actions in the upper right of the editor.
	quoteBox = s.Of(floating, s.Position(s.Absolute), s.Top(8), s.Right(20), s.Align(s.Center), s.Gap(4),
		s.Padding(2), s.Radius(theme.RadiusMD), theme.TextXS, medium, s.TextColor(s.Palette.Text), theme.ShadowPanelSM)
	quoteAction = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24), s.Padding(0, 6),
		s.Radius(theme.RadiusSM), pointer, s.Hover(s.Background(s.Palette.SurfaceHover)))

	// The review's bar, centered at bottom-3.
	barRow = s.Of(s.Position(s.Absolute), s.Bottom(12), s.Left(0), s.Right(0), s.Direction(s.Horizontal), s.Justify(s.Center))
	barBox = s.Of(floating, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Radius(theme.RadiusXL), s.Padding(4, 6),
		theme.TextXS, theme.ShadowPanel)
	stepButton = s.Of(s.Width(24), s.Height(24), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.TextColor(theme.Subtle),
		pointer, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), dimmed)
	count   = s.Of(s.Padding(0, 6), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
	divider = s.Of(s.Width(1), s.Height(14), s.Margin(0, 4), s.Background(theme.Divider))
	barText = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24), s.Padding(0, 8), s.Radius(theme.RadiusMD), medium,
		pointer, dimmed)
	rejectAllButton = s.Of(barText, s.TextColor(theme.DiffDel), s.Hover(s.Background(theme.DiffDelBg)))
	acceptAllButton = s.Of(barText, s.Background(theme.DiffAddBg), s.TextColor(theme.DiffAdd))
	nextFileButton  = s.Of(barText, s.Gap(2), s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Palette.SurfaceHover)))

	// A change's actions (.ide-hunk-actions), in the room under its lines.
	hunkRow = s.Of(s.Direction(s.Horizontal), s.Padding(1, 0, 0, 12))
	hunkBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Padding(1, 2), s.Radius(theme.RadiusMD), s.BorderWidth(1),
		s.BorderColor(theme.Divider), s.Background(theme.Popover.Alpha(0.82)), s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: theme.ShadowColor}),
		s.Opacity(0.72), s.Hover(s.Opacity(1)), s.Font(theme.Font), s.FontSize(11), s.FixedLineHeight(18))
	hunkButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Height(20), s.Padding(0, 6), s.Radius(theme.RadiusSM), medium, pointer)
	hunkReject = s.Of(hunkButton, s.TextColor(theme.DiffDel), s.Hover(s.Background(theme.DiffDelBg)))
	hunkMore   = s.Of(hunkReject, s.Padding(0, 3), s.Margin(0, 0, 0, -2))
	hunkAccept = s.Of(hunkButton, s.TextColor(theme.DiffAdd), s.Hover(s.Background(theme.DiffAddBg)))
	hunkKbd    = s.Of(s.Opacity(0.72), s.FontSize(10), s.FontWeight(s.Regular))
	menu       = s.Of(s.MinWidth(144), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Divider), s.Background(theme.Popover),
		s.Padding(4), theme.TextXS, theme.ShadowPanel)
	menuItem = s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Radius(theme.RadiusMD), s.Padding(6, 8),
		medium, s.TextColor(s.Palette.Text), pointer, s.Hover(s.Background(s.Palette.SurfaceHover)), dimmed)

	// The conflict's banner.
	bannerBox = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8), s.Padding(6, 12), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.Divider), theme.TextXS, s.NoShrink(true))
	saveConflict = s.Of(s.Background(theme.ErrorSurface), s.TextColor(theme.DestructiveForeground))
	diskChanged  = s.Of(s.Background(theme.WarningSurface), s.TextColor(theme.WarningForeground))
	bannerButton = s.Of(s.Height(24), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Divider),
		s.Background(theme.Popover.Alpha(0.9)), theme.TextXS, medium, s.TextColor(s.Palette.Text), pointer,
		s.Hover(s.Background(s.Palette.SurfaceHover)), dimmed)

	// The find and go to line bars, as Monaco's widgets (findWidget.css): the
	// popover's face in a border-line ring. Keep visually in sync with the PDF
	// viewer's find bar styles in native/app/pdf/search_other.go.
	widget    = s.Of(s.Background(theme.Popover), s.BorderColor(theme.Divider), s.TextColor(s.Palette.Text), theme.ShadowPanel)
	findPanel = s.Of(widget, s.Direction(s.Horizontal), s.Align(s.Stretch), s.Gap(0), s.Padding(0, 4, 0, 0), s.MinHeight(findHeight),
		s.BorderWidth(1), s.Radius(theme.RadiusMD))
	findToggle = s.Of(s.Width(18), s.Margin(0, 0, 0, 3), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.Text), pointer,
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	findParts = s.Of(s.Gap(3), s.Padding(3, 0, 3, 0))
	findPart  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(25))
	findField = s.Of(s.Width(221), s.Height(25), s.MinHeight(0), s.Padding(0, 66, 0, 4), s.FontSize(13), s.BorderWidth(1),
		s.BorderColor(theme.Divider), s.Radius(2), s.Background(s.Palette.Background), s.Focused(s.BorderColor(s.Palette.Focus)))
	findOptions = s.Of(s.Position(s.Absolute), s.Right(3), s.Top(2), s.Direction(s.Horizontal), s.Gap(1))
	findOption  = s.Of(s.Width(20), s.Height(20), s.Radius(3), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1),
		s.BorderColor(s.RGBA(0, 0, 0, 0)), pointer, s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Checked(s.Background(theme.DiffAddBg), s.BorderColor(s.Palette.Focus)))
	sepBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(0, 16, 0, 48), s.Background(theme.Code),
		s.TextColor(s.Palette.TextMuted), theme.TextXS, pointer)
	findCount  = s.Of(s.MinWidth(69), s.Padding(0, 0, 0, 5), s.FontSize(12))
	findButton = s.Of(s.Width(22), s.Height(22), s.Margin(0, 0, 0, 3), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), pointer,
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Checked(s.Background(s.Palette.SurfacePressed)), s.Disabled(s.Opacity(0.5)))
)

// separator is a run of unchanged lines a review folds, as Monaco's hidden
// region: a band of the code's background telling how many lines it hides,
// which a click shows. Its colors are the palette's tokens, which follow
// light and dark as they paint: MyGo's own mixes the theme's colors once, as
// it is made.
func separator(sep ui.Element, info *editor.DiffSeparator) {
	sep.Style(sepBox).Label(fmt.Sprintf("%d 个隐藏的行", info.Lines)).OnClick(info.ExpandAll).Children(func() {
		icon.Of(icon.ChevronsUpDown, 14)
		ui.Text(fmt.Sprintf("%d 个隐藏的行", info.Lines))
	})
}

// findHeight is the height of Monaco's find widget, which it scrolls the
// text down by while it shows at the top.
const findHeight = 33

// mac says the keys are a Mac's, where mod is ⌘.
func mac() bool { return strings.HasPrefix(keys.Label("mod+a"), "⌘") }

// modEnter is mod+Enter as the web writes it: ⌘⏎ or Ctrl+⏎.
func modEnter() string { return strings.TrimSuffix(keys.Label("mod+a"), "A") + "⏎" }

// findBar is the editor's find bar as Monaco's: the button that shows the
// replacement, the query with its options inside, the count of matches, the
// steps through them, finding in the selection and closing; the replacement
// below. The view knows that it shows (finding).
func (v *view) findBar(bar ui.Element, f *editor.FindBar) {
	v.scope.Post(func() { v.finding.Set(true) })
	ui.OnCleanup(func() { v.finding.Set(false) })
	bar.Style(findPanel)
	replacing := f.Replacing()
	option := func(on *ui.Signal[bool], ic *ui.SVG, label string) {
		ui.ButtonBase().Style(findOption).Label(label).Tooltip(label).Checked(on).OnClick(func() { on.Set(!on.Peek()) }).
			Children(func() { icon.Of(ic, 16) })
	}
	button := func(ic *ui.SVG, label string, fn func()) ui.Element {
		return ui.ButtonBase().Style(findButton).Label(label).Tooltip(label).OnClick(fn).Children(func() { icon.Of(ic, 16) })
	}
	ui.ButtonBase().Style(findToggle).Label("切换替换").Tooltip("切换替换").OnClick(func() { replacing.Set(!replacing.Peek()) }).
		Children(func() {
			ui.Show(replacing, func() { icon.Of(icon.ChevronDown, 16) }, func() { icon.Of(icon.ChevronRight, 16) })
		})
	ui.Column().Style(findParts).Children(func() {
		ui.Row().Style(findPart).Children(func() {
			ui.Box().Children(func() {
				f.QueryInput(ui.TextInput(f.Query()).Placeholder("查找")).Label("查找").Style(findField)
				ui.Row().Style(findOptions).Children(func() {
					option(f.CaseSensitive(), icon.CaseSensitive, "区分大小写")
					option(f.WholeWord(), icon.WholeWord, "全字匹配")
					option(f.Regexp(), icon.Regex, "使用正则表达式")
				})
			})
			ui.Text(f.Status()).Style(findCount)
			button(icon.ArrowUp, "上一个匹配项", f.Previous)
			button(icon.ArrowDown, "下一个匹配项", f.Next)
			option(f.InSelection(), icon.ListFilter, "在选定内容中查找")
			button(icon.X, "关闭", f.Close)
		})
		ui.Show(replacing, func() {
			ui.Row().Style(findPart).Children(func() {
				f.ReplacementInput(ui.TextInput(f.Replacement()).Placeholder("替换")).Label("替换").Style(findField, s.Padding(0, 4))
				button(icon.Replace, "替换", f.Replace).Disabled(!f.CanReplace())
				button(icon.ReplaceAll, "全部替换", f.ReplaceAll).Disabled(!f.CanReplace())
			})
		})
	})
}

func goToBar(bar ui.Element, g *editor.GoToLineBar) {
	editor.DefaultGoToLine(bar, g)
	bar.Style(widget)
}

// toastError tells an error under a title, as the web's toast with the
// call's raw message.
func toastError(c *ui.Context, title string, err error) {
	toast.Show(c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
}

// Capture the selection when the note opens, before the input takes focus.
func (v *view) quoteBar(capture func() Quote) {
	draft := ui.NewSignal[*Quote](nil)
	ui.Row().Style(quoteBox).Children(func() {
		ui.DynamicOn(draft.Get, func(q *Quote) {
			if q == nil {
				ui.ButtonBase().Style(quoteAction).Label("添加到对话").OnClick(func() { v.tab.OnQuote(capture()) }).Children(func() {
					icon.Of(icon.MessageSquareQuote, 14).Style(s.TextColor(theme.Subtle))
					ui.Text("添加到对话")
					ui.Text(func() string { return keys.Label(keys.KeysOf(keys.EditorQuote)) }).Style(kbd).Hidden(func() bool { return keys.KeysOf(keys.EditorQuote) == "" })
				})
				ui.Button("批注并加入对话").Style(bannerButton).OnClick(func() {
					quote := capture()
					draft.Set(&quote)
				})
				return
			}
			note := ui.NewSignal("")
			cancel := func() { draft.Set(nil) }
			submit := func() {
				q.Note = strings.TrimSpace(note.Peek())
				v.tab.OnQuote(*q)
				cancel()
			}
			ui.TextInput(note).Placeholder("输入批注说明").OnTextKey(func(k ui.TextKey) bool {
				switch k.Key {
				case ui.KeyEnter:
					submit()
				case ui.KeyEscape:
					cancel()
				default:
					return false
				}
				return true
			}).Label("批注说明").AutoFocus().Style(findField, s.Padding(0, 4), s.Width(180))
			ui.Button("加入对话").Style(bannerButton).OnClick(submit)
			ui.Button("取消").Style(bannerButton).OnClick(cancel)
		})
	})
}

// bar is the review's bar at the foot: the steps through the changes, how
// far they went, rejecting and accepting them all, and the next file.
func (r *review) bar() {
	v := r.v
	busy := v.busy.Get
	ui.Row().Style(barRow).PassThrough(true).Children(func() {
		ui.Row().Style(barBox).Role(ui.RoleToolbar).Label("审阅操作").Children(func() {
			ui.ButtonBase().Style(stepButton).Label("上一处").Tooltip("上一处").Disabled(busy).
				OnClick(func() { r.jump(r.active.Peek() - 1) }).Children(func() { icon.Of(icon.ChevronUp, 14) })
			ui.Text(func() string {
				n := len(r.hunks.Get())
				return fmt.Sprintf("第 %d / %d 处", min(r.active.Get()+1, n), n)
			}).Style(count).Unselectable()
			ui.ButtonBase().Style(stepButton).Label("下一处").Tooltip("下一处").Disabled(busy).
				OnClick(func() { r.jump(r.active.Peek() + 1) }).Children(func() { icon.Of(icon.ChevronDown, 14) })
			ui.Box().Style(divider)
			ui.ButtonBase().Style(rejectAllButton).Label("全部拒绝").Disabled(busy).OnClick(r.rejectAll).Children(func() {
				icon.Of(icon.X, 14)
				ui.Text("全部拒绝")
			})
			ui.ButtonBase().Style(acceptAllButton).Label("全部接受").Disabled(busy).OnClick(r.acceptAll).Children(func() {
				icon.Of(icon.Check, 14)
				ui.Text("全部接受")
				ui.Text(modEnter()).Style(s.FontSize(10), s.Opacity(0.75))
			})
			ui.Show(func() bool { return v.tab.HasNextReviewFile() && v.tab.OnNextReviewFile != nil }, func() {
				ui.Box().Style(divider)
				ui.ButtonBase().Style(nextFileButton).Label("下一个文件").Disabled(busy).OnClick(v.tab.OnNextReviewFile).Children(func() {
					ui.Text("下一个文件")
					icon.Of(icon.ChevronRight, 14).Style(s.TextColor(theme.Subtle))
				})
			})
		})
	})
}

// hunkBar is a change's actions: reject it, with a reason from the menu
// beside, or accept it. A file the review adds has one change, all of it,
// whose actions are the file's.
func (r *review) hunkBar(h editor.DiffHunk) {
	reject, accept := func() { r.reject(h, false) }, func() { r.accept(h) }
	if r.mode == ReviewNew {
		reject, accept = r.rejectAll, r.acceptAll
	}
	ui.Row().Style(hunkRow).Children(func() {
		ui.Row().Style(hunkBox).Label("改动操作").Children(func() {
			ui.ButtonBase().Style(hunkReject).Label("拒绝").OnClick(reject).Children(func() {
				ui.Text("拒绝")
				ui.Text(keys.Label("mod+n")).Style(hunkKbd)
			})
			if r.v.tab.OnRejectWithReason != nil {
				open := ui.NewSignal(false)
				more := ui.ButtonBase().Style(hunkMore).Label("更多拒绝操作").Tooltip("更多拒绝操作").
					OnClick(func() { open.Set(!open.Peek()) }).Children(func() { icon.Of(icon.ChevronDown, 10) })
				ui.PopoverBase(more, open, func(panel ui.Element) {
					panel.Style(menu).Role(ui.RoleMenu).Label("拒绝选项")
					ui.ButtonBase().Style(menuItem).Role(ui.RoleMenuItem).Label("拒绝并说明原因").Disabled(r.v.busy.Get).OnClick(func() {
						open.Set(false)
						r.reject(h, true)
					}).Children(func() {
						icon.Of(icon.MessageSquareQuote, 14).Style(s.TextColor(theme.DiffDel))
						ui.Text("拒绝并说明原因")
					})
				}, ui.Placement{Side: ui.SideBottom, Align: s.Start})
			}
			ui.ButtonBase().Style(hunkAccept).Label("接受").OnClick(accept).Children(func() {
				ui.Text("接受")
				ui.Text(keys.Label("mod+y")).Style(hunkKbd)
			})
		})
	})
}

// banner tells of a conflict with the disk, and offers to see the diff,
// reload the file, or write over the disk's.
func (v *view) banner(e *Entry) {
	conflict := func() Conflict { v.p.rev.Get(); return e.Conflict }
	busy := v.busy.Get
	ui.Row().Style(bannerBox, s.Dynamic(func() s.Attr {
		if conflict() == SaveConflict {
			return saveConflict
		}
		return diskChanged
	})).Role(ui.RoleAlert).Children(func() {
		icon.Of(icon.TriangleAlert, 14).Style(s.NoShrink(true))
		ui.Text(func() string {
			if conflict() == SaveConflict {
				return "保存冲突：磁盘上的文件已被修改"
			}
			return "磁盘上的文件已变化"
		}).Style(medium)
		ui.Spacer()
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Button(func() string {
				switch {
				case v.disk.Get():
					return "返回编辑"
				case conflict() == SaveConflict:
					return "查看与磁盘的差异"
				}
				return "查看差异"
			}).Style(bannerButton).Disabled(busy).OnClick(func() { v.toggleDisk(e) })
			ui.Show(func() bool { return conflict() == SaveConflict }, func() {
				ui.Button("覆盖").Style(bannerButton).Disabled(busy).OnClick(func() {
					v.busy.Set(true)
					v.save(true, func() {
						v.disk.Set(false)
						v.busy.Set(false)
					})
				})
				ui.Button("放弃我的修改").Style(bannerButton).Disabled(busy).OnClick(func() { v.reload(e) })
			}, func() {
				ui.Button("重新加载").Style(bannerButton).Disabled(busy).OnClick(func() { v.reload(e) })
			})
		})
	})
}

// deletedBanner tells that the file is gone from disk, and offers to make it
// again with the buffer's text, or to close it.
func (v *view) deletedBanner() {
	ui.Row().Style(bannerBox, diskChanged).Role(ui.RoleAlert).Children(func() {
		icon.Of(icon.TriangleAlert, 14).Style(s.NoShrink(true))
		ui.Text("磁盘上的文件已被删除").Style(medium)
		ui.Spacer()
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Button("重新创建").Style(bannerButton).Disabled(v.busy.Get).OnClick(func() {
				v.busy.Set(true)
				v.save(false, func() { v.busy.Set(false) })
			})
			ui.Button("关闭").Style(bannerButton).OnClick(v.tab.OnClose)
		})
	})
}

// lossyBanner warns that bytes of the file were not valid in the encoding it
// was read in, and offers the menu of encodings, as far as a status bar has it.
func (v *view) lossyBanner(e *Entry) {
	h := Active()
	ui.Row().Style(bannerBox, diskChanged).Role(ui.RoleAlert).Children(func() {
		icon.Of(icon.TriangleAlert, 14).Style(s.NoShrink(true))
		ui.Text(func() string {
			v.p.rev.Get()
			return "此文件按 " + EncodingLabel(e.Encoding) + " 解码时有无法识别的字节，保存可能丢失内容。"
		}).Style(medium)
		ui.Spacer()
		ui.Show(h.HasEncodingMenu, func() {
			ui.Button("用其他编码重新打开").Style(bannerButton).OnClick(h.OpenEncodingMenu)
		})
	})
}

// readDisk reads the file on disk, telling what failed under title.
func (v *view) readDisk(e *Entry, title string, then func(*nodev1.ReadFileResponse)) {
	v.busy.Set(true)
	var res *nodev1.ReadFileResponse
	v.scope.Do(func(ctx context.Context) (err error) {
		res, err = v.act.Node(e.Node).Files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: e.Workspace, Path: e.Path, Encoding: e.sentEncoding()})
		return err
	}, func(err error) {
		v.busy.Set(false)
		if err != nil {
			toastError(v.c, title, err)
			return
		}
		then(res)
	})
}

// toggleDisk shows the buffer against the disk, reading the disk's text the
// first time, or goes back to editing.
func (v *view) toggleDisk(e *Entry) {
	switch {
	case v.disk.Peek():
		v.disk.Set(false)
	case e.DiskText != nil:
		v.disk.Set(true)
	default:
		v.readDisk(e, "读取磁盘文件失败", func(res *nodev1.ReadFileResponse) {
			text := res.GetText()
			e.DiskEncoding, e.DiskLossy = res.GetEncoding(), res.GetLossy()
			v.p.conflict(e, e.Conflict, &text, res.GetSha256())
			v.disk.Set(true)
		})
	}
}

// reload takes the disk's text, as read for the conflict or read now.
func (v *view) reload(e *Entry) {
	if e.DiskText != nil {
		v.p.sync(e, *e.DiskText, e.DiskSha)
		e.Encoding, e.Lossy = e.DiskEncoding, e.DiskLossy
		v.disk.Set(false)
		return
	}
	v.readDisk(e, "重新加载失败", func(res *nodev1.ReadFileResponse) {
		v.p.sync(e, res.GetText(), res.GetSha256())
		e.Encoding, e.Lossy = res.GetEncoding(), res.GetLossy()
		v.disk.Set(false)
	})
}

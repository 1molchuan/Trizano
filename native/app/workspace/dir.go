package workspace

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// dirRequest is an open directory dialog: the node to browse, and what to do
// with the workspace made or found.
type dirRequest struct {
	node string
	done func(workspace string)
}

// Directory opens the dialog that picks a directory of a node, or makes
// one, and adds it as a workspace: done is called with the workspace's
// resource name, once the dialog is closed. The web's WorkspaceDialog.
func Directory(c *ui.Context, node string, done func(workspace string)) {
	hosts[c].dir.Set(&dirRequest{node, done})
}

var (
	// The browser's rows: the path bar and its buttons, the filter, the
	// list (h-64, rounded-lg border p-1).
	pathBar = s.Of(theme.Field, s.Padding(0, 0, 0, 4), s.Grow(1), s.MinWidth(0), s.Margin(0, 0, 0, 4), s.Gap(0))
	crumb   = s.Of(theme.Ghost, s.Height(24), s.Padding(0, 6), s.Radius(theme.RadiusMD), s.NoShrink(true))
	here    = s.FontWeight(s.Medium)
	chevron = s.Of(s.TextColor(s.Palette.TextMuted.Alpha(0.6)), s.NoShrink(true))
	// The path is typed in code size; the new folder's name, in the body's.
	pathBox   = s.Of(theme.Field, s.Height(28), s.Padding(0, 9), theme.TextXS, s.Grow(1), s.MinWidth(0))
	folderBox = s.Of(theme.Field, s.Height(28), s.Padding(0, 9), s.Grow(1), s.MinWidth(0))
	filter    = s.Of(theme.Field, s.Height(28), s.Padding(0, 0, 0, 11), s.Grow(1), s.MinWidth(0), s.Gap(0), s.Focused(),
		s.FocusWithin(s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Focus.Alpha(0.24)})))
	bare   = s.Of(s.Grow(1), s.MinWidth(0), s.Height(26), s.Padding(0, 9, 0, 6), theme.TextSM, s.PlaceholderColor(s.Palette.TextMuted.Alpha(0.72)))
	dimmed = s.TextColor(s.Palette.Text.Alpha(0.8))
	// The listbox: its border turns to the ring while it has the focus.
	listBox = s.Of(s.Height(256), s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.FocusVisible(s.BorderColor(s.Palette.Focus)))
	// A directory: gap-2 rounded-md px-2 py-1.5 text-sm, lit by the pointer
	// at 60%, and fully while it is highlighted and the focus is in the browser.
	dirRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(32), s.Padding(0, 8), s.Radius(theme.RadiusMD), theme.TextSM, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6))))
	lit        = s.Background(s.Palette.SurfaceHover)
	repo       = s.TextColor(s.Palette.Accent)
	folderTone = s.TextColor(s.Palette.TextMuted)
	oneLine    = s.Of(s.SingleLine(true), s.MinWidth(0))
	matched    = s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
	nothing    = s.Of(s.Padding(24, 8), s.TextAlign(s.Center), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	titleName  = s.Of(theme.TextSM, s.FontWeight(s.Medium))
	titleBox   = s.Of(theme.Field, s.Padding(0, 11))
	note       = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// A key cap: h-5 min-w-5 rounded-md border bg-muted px-1.5 text-xs.
	cap = s.Of(s.Height(20), s.MinWidth(20), s.Padding(0, 6), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Muted), theme.TextXS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text.Alpha(0.75)))
)

// kbd is a key cap.
func kbd(text string) { ui.Box().Style(cap).Children(func() { ui.Text(text) }) }

// fail tells a toast why an action did not work, as the web's attempt does.
func fail(c *ui.Context, title string, err error) {
	toast.Show(c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
}

// nodeOf is the node of an id.
func nodeOf(m *state.App, id string) *state.Node {
	return m.Nodes.Peek()[slices.IndexFunc(m.Nodes.Peek(), func(n *state.Node) bool { return n.ID == id })]
}

// spans are text with the runes at positions in a look of their own.
func spans(text string, positions []int, look s.Attr) []ui.Span {
	var out []ui.Span
	var was bool
	for i, r := range []rune(text) {
		is := slices.Contains(positions, i)
		if len(out) > 0 && is == was {
			out[len(out)-1].Text += string(r)
			continue
		}
		span := ui.Span{Text: string(r)}
		if is {
			span.Style = look
		}
		out, was = append(out, span), is
	}
	return out
}

// keyName is a key as the web's KeyboardEvent.key tells it, for the keys the
// browser does something with: the logical key MyGo reports, not the
// character typed (an input method's characters never come here).
func keyName(k ui.KeyEvent) string {
	shift := k.Mods&ui.Shift != 0
	switch {
	case k.Key == ui.KeyEnter:
		return "Enter"
	case k.Key == ui.KeyEscape:
		return "Escape"
	case k.Key == ui.KeyBackspace:
		return "Backspace"
	case k.Key == ui.KeyLeft:
		return "ArrowLeft"
	case k.Key == ui.KeyRight:
		return "ArrowRight"
	case k.Key == ui.KeyUp:
		return "ArrowUp"
	case k.Key == ui.KeyDown:
		return "ArrowDown"
	case k.Key == ui.KeyHome:
		return "Home"
	case k.Key == ui.KeyEnd:
		return "End"
	case k.Key == ui.KeySpace:
		return " "
	case k.Key == ui.KeyBackslash && shift:
		return "|"
	case k.Key == ui.KeyBackslash:
		return `\`
	case k.Key == ui.KeySlash && shift:
		return "?"
	case k.Key == ui.KeySlash:
		return "/"
	case k.Key >= ui.KeyA && k.Key <= ui.KeyZ:
		return string(rune('a' + k.Key - ui.KeyA))
	case k.Key >= ui.Key0 && k.Key <= ui.Key9 && !shift:
		return string(rune('0' + k.Key - ui.Key0))
	case k.Key == ui.KeyPeriod && !shift:
		return "."
	case k.Key == ui.KeyMinus && !shift:
		return "-"
	}
	return ""
}

// pressOf is a key event as browserKey reads it.
func pressOf(k ui.KeyEvent, mods ui.Modifiers) keyPress {
	return keyPress{key: keyName(k), mod: mods&ui.Cmd != 0, ctrl: mods&ui.Ctrl != 0, meta: mods&ui.Super != 0, alt: mods&ui.Alt != 0}
}

// directoryDialog is the dialog of a directory request.
func directoryDialog(c *ui.Context, h *host, r *dirRequest) {
	close := func() { h.dir.Set(nil) }
	title := nodeOf(h.m, r.node).Info.Peek().GetTitle()
	dialog.Frame(c, dialog.Options{Label: "添加工作区", MaxWidth: 512, Close: close, SheetShare: 1}, func(wide func() bool) {
		dialog.Header(wide, nil, "添加工作区", func() string { return "选择 " + title + " 上的一个目录，智能体会在这里工作。" })
		browser(c, h, r, wide, close)
	})
}

// browser is the panel and footer of the directory dialog.
func browser(c *ui.Context, h *host, r *dirRequest, wide func() bool, close func()) {
	n := nodeOf(h.m, r.node)
	api := h.act.Node(r.node)
	scope := h.act.Scope()

	listing := ui.NewSignalFunc[*nodev1.BrowseDirectoryResponse](nil, nil)
	hist := ui.NewSignalFunc(noHistory, nil)
	// active is the highlighted directory's path; the first row is highlighted when it is not listed.
	active := ui.NewSignal("")
	query := ui.NewSignal("")
	// typing is the path typed into the path bar while it is a text box, and folder the name of the folder to make while its form is open.
	editing, typing := ui.NewSignal(false), ui.NewSignal("")
	making, folder := ui.NewSignal(false), ui.NewSignal("")
	title := ui.NewSignal("")
	var typed *typedNames
	var cancel func()
	var listEl, bar ui.Element
	var rows *ui.ListElement[*ranked, string]

	windows := func() bool { return n.Info.Get().GetInfo().GetOs() == "windows" }
	// On Windows, "/" lists the drives, which is no directory to add or make one in.
	atDrives := func() bool { return windows() && listing.Get().GetPath() == "/" }
	shown := ui.NewMemoFunc(func() []*ranked {
		rs := rankDirectories(listing.Get().GetEntries(), query.Get())
		out := make([]*ranked, len(rs))
		for i := range rs {
			out[i] = &rs[i]
		}
		return out
	}, slices.Equal[[]*ranked])
	cur := ui.NewMemo(func() int {
		rs, a := shown.Get(), active.Get()
		if i := slices.IndexFunc(rs, func(x *ranked) bool { return x.entry.GetPath() == a }); i >= 0 {
			return i
		}
		if len(rs) > 0 {
			return 0
		}
		return -1
	})
	existing := ui.NewMemo(func() *nodev1.Workspace {
		l := listing.Get()
		if l == nil {
			return nil
		}
		for _, w := range n.Workspaces.Get() {
			if w.GetPath() == l.GetPath() {
				return w
			}
		}
		return nil
	})
	highlighted := func() *ranked {
		if i := cur.Peek(); i >= 0 {
			return shown.Peek()[i]
		}
		return nil
	}

	// goTo lists target and, once it is listed, moves there in history: to
	// index at, or as a new visit when at is negative. Only the last request
	// counts: over ssh, answers can come back in another order.
	goTo := func(target string, at int, then func()) {
		if cancel != nil {
			cancel()
		}
		var res *nodev1.BrowseDirectoryResponse
		cancel = scope.Do(func(ctx context.Context) (err error) {
			res, err = api.Workspaces.BrowseDirectory(ctx, &nodev1.BrowseDirectoryRequest{Path: target})
			return err
		}, func(err error) {
			if err != nil {
				fail(c, "无法打开目录", err)
				return
			}
			prev := listing.Peek()
			if at < 0 {
				hist.Set(visit(hist.Peek(), res.GetPath()))
			} else {
				hist.Set(history{hist.Peek().paths, at})
			}
			// Going up highlights the way back down.
			if prev.GetPath() != res.GetPath() {
				active.Set("")
				if prev != nil {
					if e := entryToward(res.GetEntries(), prev.GetPath()); e != nil {
						active.Set(e.GetPath())
					}
				}
			}
			listing.Set(res)
			query.Set("")
			editing.Set(false)
			making.Set(false)
			typed = nil
			if then != nil {
				then()
			}
		})
	}
	visitPath := func(path string) { goTo(path, -1, nil) }
	focusList := func() { listEl.Focus() }

	use := func() {
		l := listing.Peek()
		if l == nil || atDrives() {
			return
		}
		if w := existing.Peek(); w != nil {
			close()
			r.done(w.GetName())
			return
		}
		var res *nodev1.CreateWorkspaceResponse
		scope.Do(func(ctx context.Context) (err error) {
			res, err = api.Workspaces.CreateWorkspace(ctx, &nodev1.CreateWorkspaceRequest{Path: l.GetPath(), Title: strings.TrimSpace(title.Peek())})
			return err
		}, func(err error) {
			if err != nil {
				fail(c, "无法添加工作区", err)
				return
			}
			close()
			r.done(res.GetWorkspace().GetName())
		})
	}
	makeFolder := func(name string) {
		l := listing.Peek()
		var res *nodev1.CreateDirectoryResponse
		scope.Do(func(ctx context.Context) (err error) {
			res, err = api.Workspaces.CreateDirectory(ctx, &nodev1.CreateDirectoryRequest{Parent: l.GetPath(), Name: name})
			return err
		}, func(err error) {
			if err != nil {
				fail(c, "无法新建文件夹", err)
				return
			}
			goTo(res.GetEntry().GetPath(), -1, focusList)
		})
	}
	beginEdit := func() {
		if !editing.Peek() {
			typing.Set(listing.Peek().GetPath())
			editing.Set(true)
		}
	}
	moveTo := func(i int) {
		if rs := shown.Peek(); len(rs) > 0 {
			active.Set(rs[max(0, min(len(rs)-1, i))].entry.GetPath())
		}
	}
	// run does what a key does in the browser, and reports whether it did something.
	run := func(a action, key string) bool {
		switch a {
		case noAction:
			return false
		case goUp:
			if p := listing.Peek().GetParent(); p != "" {
				visitPath(p)
			}
		case goIn:
			if hl := highlighted(); hl != nil {
				visitPath(hl.entry.GetPath())
			}
		case moveUp:
			moveTo(cur.Peek() - 1)
		case moveDown:
			moveTo(cur.Peek() + 1)
		case moveFirst:
			moveTo(0)
		case moveLast:
			moveTo(len(shown.Peek()) - 1)
		case typeName:
			rs := shown.Peek()
			names := make([]string, len(rs))
			for i, x := range rs {
				names[i] = x.entry.GetName()
			}
			i, st := typeAhead(names, cur.Peek(), typed, key, c.Now().Sub(time.Time{}))
			typed = &st
			if i >= 0 && i < len(rs) {
				active.Set(rs[i].entry.GetPath())
			}
		case clearFilter:
			query.Set("")
			active.Set("")
		case editPath:
			beginEdit()
		case useDir:
			use()
		}
		return true
	}
	// textKey is what a text box does with the keys that type no text: the
	// browser's, then its own.
	textKey := func(place keyPlace, own func(k ui.TextKey) bool) func(k ui.TextKey) bool {
		return func(k ui.TextKey) bool {
			if run(browserKey(pressOf(ui.KeyEvent{Key: k.Key, Mods: k.Mods}, k.Mods), place, query.Peek()), keyName(ui.KeyEvent{Key: k.Key, Mods: k.Mods})) {
				return true
			}
			return own != nil && own(k)
		}
	}
	// leave is Escape in a text box that closes only itself.
	leave := func(open *ui.Signal[bool]) func(k ui.TextKey) bool {
		return func(k ui.TextKey) bool {
			if k.Key != ui.KeyEscape {
				return false
			}
			open.Set(false)
			focusList()
			return true
		}
	}

	// "\" and "/", which no directory name has, go up and down from the
	// filter box: it never keeps them.
	ui.Watch(query.Get, func(now, was string) {
		if len(now) != len(was)+1 || !strings.HasPrefix(now, was) {
			return
		}
		switch now[len(was):] {
		case `\`:
			query.Set(was)
			run(goUp, "")
		case "/":
			query.Set(was)
			run(goIn, "")
		}
	})
	c.Post(func() { visitPath("") })
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})

	ui.Column().Style(s.MinHeight(0)).OnKey(func(k ui.KeyEvent) bool {
		if c.FocusTakesText() {
			return false
		}
		place := onButton
		if listEl.Focused() {
			place = inList
		}
		return run(browserKey(pressOf(k, k.Mods), place, query.Peek()), keyName(k))
	}).Children(func() {
		ui.ScrollView().Style(panelBox).Children(func() {
			var group ui.Element
			ui.Column().Style(s.Gap(8)).Ref(&group).Children(func() {
				ui.Row().Style(s.Gap(4)).Children(func() {
					back := func(label string, ic *ui.SVG, off func() bool, click func()) {
						ui.Button("").Label(label).Tooltip(label).Style(theme.Ghost, s.Padding(0), s.Dynamic(pick(wide, s.Of(s.Width(28), s.Height(28)), s.Of(s.Width(32), s.Height(32))))).
							Disabled(off).OnClick(click).Children(func() { icon.Of(ic, 16) })
					}
					back("后退", icon.ArrowLeft, func() bool { return hist.Get().at <= 0 }, func() {
						hs := hist.Peek()
						goTo(hs.paths[hs.at-1], hs.at-1, nil)
					})
					back("前进", icon.ArrowRight, func() bool { return hist.Get().at >= len(hist.Get().paths)-1 }, func() {
						hs := hist.Peek()
						goTo(hs.paths[hs.at+1], hs.at+1, nil)
					})
					back("上一级", icon.ArrowUp, func() bool { return listing.Get().GetParent() == "" }, func() { run(goUp, "") })
					ui.Show(editing.Get, func() {
						pathForm(c, typing, editing, focusList, visitPath, goTo, textKey(inText, leave(editing)))
					}, func() {
						ui.Row().Style(pathBar, s.Dynamic(pick(wide, s.Height(28), s.Height(32)))).Children(func() {
							bar = ui.Row().Style(s.Align(s.Center), s.MinWidth(0), s.Overflow(s.ScrollX)).Scrollbars(false)
							bar.Children(func() {
								ui.DynamicOn(listing.Get, func(l *nodev1.BrowseDirectoryResponse) {
									if l == nil {
										return
									}
									cs := pathCrumbs(l.GetPath(), n.Info.Peek().GetInfo().GetOs() == "windows")
									for i, cr := range cs {
										if i > 0 {
											icon.Of(icon.ChevronRight, 14).Style(chevron)
										}
										ui.Button(cr.Label).Style(crumb, s.Dynamic(func() s.Attr {
											if i == len(cs)-1 {
												return here
											}
											return plain
										})).OnClick(func() { visitPath(cr.Path) })
									}
									// The path bar shows the end of a long path.
									// Once a frame laid them out.
									c.After(time.Millisecond, func() { c.After(time.Millisecond, func() { bar.ScrollTo(1e6, 0) }) })
								})
							})
							// Clicking past the folders edits the path, as in Explorer.
							ui.Box().Style(s.Grow(1), s.MinWidth(16), s.Height(s.Fill), s.Cursor(s.CursorText)).OnClick(beginEdit)
							ui.Button("").Label("编辑路径").Tooltip("编辑路径（"+keys.Label("mod+l")+"）").Style(theme.Ghost, theme.ButtonIconXS).
								OnClick(beginEdit).Children(func() { icon.Of(icon.Pencil, 14) })
						})
					})
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(filter, s.Dynamic(pick(wide, s.Height(28), s.Height(32)))).Children(func() {
						icon.Of(icon.Search, 16).Style(dimmed)
						ui.TextInputBase(query).Placeholder("筛选子目录").OnTextKey(textKey(inFilter, nil)).Label("筛选子目录").Style(bare)
					})
					ui.Button("").Label("新建文件夹").Style(theme.Outline, theme.ButtonSM).Disabled(func() bool { return listing.Get() == nil || atDrives() || making.Get() }).
						OnClick(func() { folder.Set(""); making.Set(true) }).Children(func() {
						icon.Of(icon.FolderPlus, 16)
						ui.Text("新建文件夹")
					})
				})
				ui.Show(making.Get, func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.TextInput(folder).Placeholder("新文件夹名称").OnSubmit(func() { makeFolder(strings.TrimSpace(folder.Peek())) }).
							OnTextKey(textKey(inText, leave(making))).AutoFocus().Label("新文件夹名称").Style(folderBox, s.Dynamic(pick(wide, s.Height(28), s.Height(32))))
						ui.Button("创建").Style(theme.Primary, theme.ButtonSM).Disabled(func() bool { return strings.TrimSpace(folder.Get()) == "" }).
							OnClick(func() { makeFolder(strings.TrimSpace(folder.Peek())) })
						ui.Button("取消").Style(theme.Ghost, theme.ButtonSM).OnClick(func() { making.Set(false) })
					})
				})
				ui.Column().Style(listBox).Focusable().FocusRing(false).Ref(&listEl).Role(ui.RoleListBox).Label("子目录").AutoFocus().Children(func() {
					rows = ui.List(shown, func(x *ranked) string { return x.entry.GetPath() }, func(x *ranked, row ui.ListRow) {
						ui.Row().Style(dirRow, s.Dynamic(func() s.Attr {
							if row.Index() == cur.Get() && group.FocusWithin() {
								return lit
							}
							return plain
						})).Label(x.entry.GetName()).Role(ui.RoleOption).AccessSelected(func() bool { return row.Index() == cur.Get() }).
							OnClick(func() { visitPath(x.entry.GetPath()) }).Children(func() {
							if x.entry.GetGitRepository() {
								icon.Of(icon.FolderGit2, 16).Style(repo)
							} else {
								icon.Of(icon.Folder, 16).Style(folderTone)
							}
							ui.Spans(spans(x.entry.GetName(), x.positions, matched)).Style(oneLine)
						})
					}).RowHeight(32).Style(s.Grow(1), s.MinHeight(0))
					rows.Children(func() {
						ui.Text(func() string {
							if listing.Get() == nil {
								return ""
							}
							if query.Get() == "" {
								return "没有子目录"
							}
							return "没有匹配的子目录"
						}).Style(nothing)
					})
				})
			})
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("工作区名称").Style(titleName)
				ui.DynamicOn(existing.Get, func(w *nodev1.Workspace) {
					if w != nil {
						ui.TextInput(ui.NewSignal(w.GetTitle())).Disabled(true).Label("工作区名称").Style(titleBox)
						return
					}
					ui.TextInput(title).Placeholder(func() string {
						l := listing.Get()
						if l == nil {
							return ""
						}
						cs := pathCrumbs(l.GetPath(), windows())
						return cs[len(cs)-1].Label
					}).OnSubmit(use).OnTextKey(textKey(inText, nil)).Disabled(func() bool { return listing.Get() == nil || atDrives() }).Label("工作区名称").Style(titleBox)
				})
				ui.Show(func() bool { return existing.Get() != nil }, func() {
					ui.Text(func() string { return "这个目录已是工作区「" + existing.Get().GetTitle() + "」" }).Style(note)
				})
			})
		})
		dialog.Footer(wide, dialog.Tall, func() {
			kbd(`\`)
			ui.Text("上一级 ")
			kbd("/")
			ui.Text("进入 · 在列表里输入字母定位")
		}, func(look s.Attr) {
			ui.Button("取消").Style(theme.Ghost, look).OnClick(close)
			ui.Button(func() string {
				if existing.Get() != nil {
					return "打开该工作区"
				}
				return "使用这个目录"
			}).Style(theme.Primary, look).Disabled(func() bool { return listing.Get() == nil || atDrives() }).Tooltip(keys.Label("mod+enter")).OnClick(use)
		})
	})
	ui.Watch(cur.Get, func(i, _ int) {
		if i >= 0 {
			rows.ScrollTo(i, 0)
		}
	})
}

// pathForm is the path bar as a text box: Enter goes to the path.
func pathForm(c *ui.Context, typing *ui.Signal[string], editing *ui.Signal[bool], focusList func(), visit func(string),
	goTo func(string, int, func()), textKey func(ui.TextKey) bool) {
	in := ui.TextInput(typing).Placeholder("绝对路径或 ~/…，回车前往").OnSubmit(func() { goTo(strings.TrimSpace(typing.Peek()), -1, focusList) }).
		OnTextKey(textKey)
	in.Style(pathBox, s.Margin(0, 0, 0, 4)).AutoFocus().Label("路径").OnFocus(func(has bool) {
		if !has {
			editing.Set(false)
		}
	})
	c.Post(func() { in.SetTextSelection(0, utf8.RuneCountInString(typing.Peek())) })
}

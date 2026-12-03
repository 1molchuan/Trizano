package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// view lays the window out as Cursor's: the chat (the hub's page) on the
// left, the editor in the middle, the file tree on the right.
func (a *app) view(c *ui.Context) {
	l := looks[c.Theme().Dark]
	c.SetTheme(l.ui)
	if t := a.active; t != nil && t.buf.Modified() && c.Shortcut(ui.Cmd, ui.KeyS) {
		a.save(t, false)
	}
	ui.Split(c, &a.chatWidth, func() {
		ui.WebView(c, a.web).Fill()
	}, func() {
		ui.Split(c, &a.treeWidth, func() { a.editorPane(c, l) }, func() { a.treePane(c, l) }).SplitSecond().Fill()
	}).Fill()
	if a.closing != nil && ui.AlertDialog(c, &a.asking, "放弃未保存的修改？", path.Base(a.closing.path)+" 有未保存的修改，关闭后会丢失。", "放弃修改", "取消") == 0 {
		a.close(a.closing)
	}
	if a.err != nil {
		c.Toast(a.err.Error())
		a.err = nil
	}
}

func (a *app) editorPane(c *ui.Context, l look) {
	ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.tabStrip(c, l)
		t := a.active
		if t == nil {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, "在右侧的文件树里打开文件").TextColor(l.ui.TextMuted)
			})
			return
		}
		// The breadcrumbs.
		ui.Row(c).Height(22).PaddingX(12).Gap(4).AlignItems(ui.Center).Children(func() {
			for i, part := range strings.Split(t.path, "/") {
				if i > 0 {
					ui.Icon(c, chevron).Size(12, 12).TextColor(l.ui.TextMuted)
				}
				ui.Text(c, part).FontSize(12).TextColor(l.ui.TextMuted)
			}
		})
		if t.conflict {
			ui.Row(c).Gap(8).Padding(6, 12).AlignItems(ui.Center).Background(l.accent).Children(func() {
				ui.Text(c, "磁盘上的文件已被修改，没有保存。").Grow(1).TextColor(l.ui.Warning)
				if button(c, l, "覆盖", "", false).Clicked() {
					a.save(t, true)
				}
				if button(c, l, "放弃我的修改", "", false).Clicked() {
					t.conflict = false
					a.load(t)
				}
			})
		}
		body := ui.Column(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			c.Key(t.path)
			switch {
			case t.note != "":
				ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, t.note).TextColor(l.ui.TextMuted) })
			case t.diff != nil:
				// Keeping the last change ends the review, and t.diff, as
				// the diff builds: the bar still takes the one it showed.
				d := t.diff
				d.Theme = l.code
				editor.DiffView(c, d).Grow(1).AutoFocus()
				a.reviewBar(c, l, t, d)
			default:
				t.edit.Theme = l.code
				editor.View(c, t.edit).Grow(1).AutoFocus()
			}
		})
		if d := t.diff; d != nil {
			i, inside := d.CurrentHunk()
			switch {
			case inside && body.Shortcut(ui.Cmd, ui.KeyN):
				a.revert(t, i)
			case inside && body.Shortcut(ui.Cmd, ui.KeyY):
				a.keep(t, i)
			case body.Shortcut(ui.Cmd, ui.KeyEnter):
				a.acceptFile(t)
			}
		}
	})
}

func (a *app) tabStrip(c *ui.Context, l look) {
	ui.Row(c).Height(35).Shrink(0).Background(l.sidebar).AlignItems(ui.Stretch).BorderWidth(0, 0, 1, 0).BorderColor(l.ui.Border).Children(func() {
		for _, t := range a.tabs {
			c.Key(t.path)
			active := t == a.active
			head := ui.Row(c).Gap(6).PaddingStart(12).PaddingEnd(6).AlignItems(ui.Center).BorderWidth(0, 1, 0, 0).BorderColor(l.ui.Border)
			if active {
				head.Background(l.ui.Background)
			}
			if head.Clicked() {
				a.active = t
			}
			head.Children(func() {
				name := ui.Text(c, path.Base(t.path)).NoWrap()
				if !active {
					name.TextColor(l.ui.TextMuted)
				}
				if f := a.pending[t.path]; f != nil {
					counts(c, l, f)
				}
				// The close button: a dot while there are unsaved edits,
				// a cross on hover; as Cursor's.
				x := ui.Box(c).Size(20, 20).Radius(4).Center()
				if x.Hovered() {
					x.Background(l.accent)
				}
				x.Children(func() {
					switch {
					case t.buf.Modified() && !x.Hovered():
						ui.Box(c).Size(8, 8).Radius(4).Background(l.ui.Text)
					case active || head.Hovered():
						ui.Icon(c, cross).Size(14, 14).TextColor(l.ui.TextMuted)
					}
				})
				if x.Label("关闭").Clicked() {
					if t.buf.Modified() {
						a.closing, a.asking = t, true
					} else {
						a.close(t)
					}
				}
			})
		}
	})
}

// reviewBar floats at the bottom of the diff: the changes, one after the
// other, and the whole file's.
func (a *app) reviewBar(c *ui.Context, l look, t *tab, d *editor.DiffState) {
	n := len(d.Hunks())
	i, inside := d.CurrentHunk()
	ui.Row(c).Attach(ui.AnchorBottom, ui.AnchorBottom).Bottom(16).Gap(4).Padding(4).AlignItems(ui.Center).
		Radius(8).Background(l.ui.Background).Border(1, l.ui.Border).Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, 0.16)).Children(func() {
		if n > 0 {
			prev := i - 1
			if !inside {
				prev = i
			}
			if button(c, l, "↑", "", false).Label("上一处").Clicked() {
				d.GoToHunk((prev + n) % n)
				d.Focus()
			}
			label := fmt.Sprintf("%d 处改动", n)
			if inside {
				label = fmt.Sprintf("第 %d / %d 处", i+1, n)
			}
			ui.Text(c, label).FontSize(12).TextColor(l.ui.TextMuted).PaddingX(4)
			if button(c, l, "↓", "", false).Label("下一处").Clicked() {
				d.GoToHunk((i + 1) % n)
				d.Focus()
			}
		}
		if button(c, l, "全部拒绝", "", false).Clicked() {
			a.rejectFile(t)
		}
		if button(c, l, "全部接受", ui.ShortcutText(ui.Cmd, ui.KeyEnter), true).Clicked() {
			a.acceptFile(t)
		}
		if next := a.nextFile(t.path); next != "" && button(c, l, "下一个文件", "", false).Clicked() {
			a.open(next)
		}
	})
}

// hunkActions builds the buttons on a change of t's diff.
func (a *app) hunkActions(t *tab) func(*ui.Context, ui.Element, *editor.DiffHunkActions) {
	return func(c *ui.Context, bar ui.Element, h *editor.DiffHunkActions) {
		l := looks[c.Theme().Dark]
		if !bar.Hovered() {
			bar.Opacity(0.85)
		}
		bar.Gap(4).Children(func() {
			if button(c, l, "拒绝", ui.ShortcutText(ui.Cmd, ui.KeyN), false).Clicked() {
				a.revert(t, h.Index)
			}
			if button(c, l, "接受", ui.ShortcutText(ui.Cmd, ui.KeyY), true).Clicked() {
				a.keep(t, h.Index)
			}
		})
	}
}

func (a *app) treePane(c *ui.Context, l look) {
	ui.Column(c).Fill().AlignItems(ui.Stretch).Background(l.sidebar).Children(func() {
		ui.Text(c, strings.ToUpper(a.ws.Title)).FontSize(11).Bold().TextColor(l.ui.TextMuted).Padding(10, 12).SingleLine()
		ui.Scroll(c).Grow(1).Children(func() {
			tree := ui.TreeBase(c)
			tree.Root.AlignItems(ui.Stretch).Children(func() { a.treeItems(c, l, tree, "") })
		})
	})
}

// treeItems builds the items of a directory, listing it as it shows.
func (a *app) treeItems(c *ui.Context, l look, tree ui.TreeParts, dir string) {
	for _, e := range a.entries(dir) {
		c.Key(e.Path)
		var open *bool
		if e.Directory {
			open = &a.dir(e.Path).open
		}
		item := tree.Item(open)
		row := item.Row.Height(22).Gap(4).PaddingStart(8 + 12*float32(item.Depth())).PaddingEnd(8).AlignItems(ui.Center)
		switch {
		case a.active != nil && a.active.path == e.Path:
			row.Background(l.selected)
		case row.Hovered():
			row.Background(l.accent)
		}
		if row.Clicked() {
			if e.Directory {
				*open = !*open
			} else {
				a.open(e.Path)
			}
		}
		row.Children(func() {
			icon := ui.Box(c).Size(16, 16).Center()
			if e.Directory {
				icon.Children(func() {
					arrow := ui.Icon(c, chevron).Size(14, 14).TextColor(l.ui.TextMuted)
					if *open {
						arrow.Rotate(90)
					}
				})
			}
			name := ui.Text(c, path.Base(e.Path)).Grow(1).SingleLine()
			if e.Ignored {
				name.TextColor(l.ui.TextMuted)
			}
			if f := a.pending[e.Path]; f != nil {
				counts(c, l, f)
			}
		})
		item.Group(func() { a.treeItems(c, l, tree, e.Path) })
	}
}

// counts shows a file's added and removed lines, as +12 −3.
func counts(c *ui.Context, l look, f *nodev1.ReviewFile) {
	ui.Text(c, fmt.Sprintf("+%d", f.Added)).FontSize(11).TextColor(l.added)
	ui.Text(c, fmt.Sprintf("−%d", f.Removed)).FontSize(11).TextColor(l.deleted)
}

// button is a small one, as Cursor's: its label, then its key, dimmer.
func button(c *ui.Context, l look, label, key string, primary bool) ui.Element {
	b := ui.ButtonBase(c).Gap(6).Height(24).PaddingX(8).Radius(5).KeepFocus()
	bg, fg := l.accent, l.ui.Text
	if b.Hovered() {
		bg = l.selected
	}
	if primary {
		bg, fg = l.ui.Accent, l.ui.AccentText
	}
	b.Background(bg).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(fg)
		if key != "" {
			ui.Text(c, key).FontSize(11).TextColor(fg).Opacity(0.6)
		}
	})
	return b
}

// Lucide's chevron-right and x, the web app's icons.
var (
	chevron = mustSVG(`<path d="m9 18 6-6-6-6"/>`)
	cross   = mustSVG(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
)

func mustSVG(paths string) *ui.SVG {
	s, err := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
	if err != nil {
		panic(err)
	}
	return s
}

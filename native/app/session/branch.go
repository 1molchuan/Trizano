package session

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// BranchMenu: w-64 rounded-menu bg-popover shadow-panel p-1; its items
	// h-8 rounded-lg px-2.5 gap-2 text-sm.
	branchPanel = s.Of(s.Width(256), s.Padding(4), s.Radius(14), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowPanel)
	branchItem  = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Height(32), s.Gap(8), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.Background(s.Transparent), s.BorderWidth(0),
		theme.TextSM, s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	branchHere = s.Of(s.Cursor(s.CursorDefault), s.Hover(s.Background(s.Transparent)))
	branchRule = s.Of(s.Height(1), s.Margin(4, 0), s.Background(s.Palette.Border))
	branchList = s.MaxHeight(256)
)

// branchRow is the work tree's branch, how it diverged and what changed,
// which opens the branch menu (BranchRow); none outside a repository.
func branchRow(a at) {
	tree := git.For(a.h.m, a.h.act).Watch(git.Key{Node: a.key.Node, Workspace: a.ws.GetName(), Worktree: a.se.Info.Peek().GetWorktreePath()}, false)
	status := tree.Status.Get
	open := ui.NewSignal(false)
	var row ui.Element
	ui.Show(func() bool { return status().GetRepository() }, func() {
		row = ui.Button("").Label("分支").Style(ctxRow).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			icon.Of(icon.GitBranch, 14).Style(subtle)
			ui.Text(func() string {
				if b := status().GetBranch(); b != "" {
					return b
				}
				return "分离于 " + status().GetHead()
			}).Style(oneLine)
			ui.Row().Style(s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), s.Gap(8), small).Children(func() {
				num := func(on func() bool, color s.Color, text func() string) {
					ui.Text(text).Style(s.TextColor(color)).Hidden(func() bool { return !on() })
				}
				ui.Row().Style(s.Gap(4)).Children(func() {
					num(func() bool { return status().GetAhead() > 0 }, theme.InfoForeground, func() string { return fmt.Sprintf("↑%d", status().GetAhead()) })
					num(func() bool { return status().GetBehind() > 0 }, theme.WarningForeground, func() string { return fmt.Sprintf("↓%d", status().GetBehind()) })
				})
				files := func() bool { return len(status().GetFiles()) > 0 }
				lines := func() bool { return status().GetInsertions() > 0 || status().GetDeletions() > 0 }
				ui.Row().Style(s.Gap(4)).Children(func() {
					num(func() bool { return files() && status().GetInsertions() > 0 }, theme.DiffAdd, func() string { return fmt.Sprintf("+%d", status().GetInsertions()) })
					num(func() bool { return files() && status().GetDeletions() > 0 }, theme.DiffDel, func() string { return fmt.Sprintf("−%d", status().GetDeletions()) })
					num(func() bool { return files() && !lines() }, theme.WarningForeground, func() string { return fmt.Sprintf("%d 处变更", len(status().GetFiles())) })
				})
			})
		})
		phone := func() bool { return a.h.c.Size().Peek().Width < phoneMax }
		place := ui.Placement{Side: ui.SideRight, Align: s.Start, Offset: 12, EdgeMargin: 8}
		if phone() {
			place = ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4, EdgeMargin: 8}
		}
		ui.PopoverBase(row, open, func(panel ui.Element) {
			panel.Style(branchPanel).Label("分支菜单")
			branchMenu(a, func() { open.Set(false) })
		}, place)
	})
}

// branchMenu is the work tree's branches to switch to, a new branch, and the
// way to its changes (BranchMenu).
func branchMenu(a at, done func()) {
	h := a.h
	key := git.Key{Node: a.key.Node, Workspace: a.ws.GetName(), Worktree: a.se.Info.Peek().GetWorktreePath()}
	branches := ui.NewSignalFunc[[]*nodev1.Branch](nil, nil)
	loaded := ui.NewSignal(false)
	query := ui.NewSignal("")
	creating := ui.NewSignal(false)
	scope := h.act.Scope()
	var res *nodev1.ListBranchesResponse
	ui.Watch(h.m.Epoch.Get, func(int, int) {
		scope.Do(func(ctx context.Context) (err error) {
			res, err = h.act.Node(key.Node).Git.ListBranches(ctx, &nodev1.ListBranchesRequest{Workspace: key.Workspace, Worktree: key.Worktree})
			return err
		}, h.attempt("无法列出分支", func() {
			branches.Set(res.GetBranches())
			loaded.Set(true)
		}))
	})
	shown := func() []*nodev1.Branch {
		var out []*nodev1.Branch
		for _, b := range branches.Get() {
			if strings.Contains(strings.ToLower(b.GetName()), strings.ToLower(query.Get())) {
				out = append(out, b)
			}
		}
		return out
	}
	finish := func() {
		done()
		a.close()
	}
	choose := func(name string) {
		toast.Confirm(h.c, toast.Request{Title: "切换到分支 " + name + "？", Action: "切换"}, func(yes bool) {
			if yes {
				git.For(h.m, h.act).SwitchBranch(scope, key, name, false, func(git.Result) { finish() })
			}
		})
	}
	create := func() {
		git.For(h.m, h.act).SwitchBranch(scope, key, strings.TrimSpace(query.Peek()), true, func(git.Result) { finish() })
	}
	var input ui.Element
	ui.Row().Style(s.Height(32), s.Gap(8), s.Padding(0, 10), theme.TextSM).Children(func() {
		ui.Show(creating.Get, func() { icon.Of(icon.GitBranchPlus, 16).Style(subtle) }, func() { icon.Of(icon.Search, 16).Style(subtle) })
		input = ui.TextInputBase(query).Placeholder(func() string {
			if creating.Get() {
				return "新分支名称，回车创建"
			}
			return "查找分支…"
		}).OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter {
				return false
			}
			// The branch checked out is no choice: Enter takes the first
			// other match.
			if creating.Peek() && strings.TrimSpace(query.Peek()) != "" {
				create()
			} else if !creating.Peek() {
				for _, b := range ui.Untrack(shown) {
					if !b.GetCurrent() {
						choose(b.GetName())
						break
					}
				}
			}
			return true
		}).Label("查找分支").Style(s.Grow(1), s.MinWidth(0), s.PlaceholderColor(theme.Placeholder)).AutoFocus()
	})
	ui.Box().Style(branchRule)
	ui.Show(func() bool { return !creating.Get() }, func() {
		ui.Column().Children(func() {
			ui.Show(loaded.Get, func() {
				ui.List(shown, func(b *nodev1.Branch) string { return b.GetName() }, func(b *nodev1.Branch, _ ui.ListRow) {
					look := s.Of(branchItem)
					if b.GetRemote() {
						look = s.Of(look, s.TextColor(s.Palette.TextMuted))
					}
					if b.GetCurrent() {
						look = s.Of(look, branchHere)
					}
					ui.Button("").Label(b.GetName()).Style(look).Disabled(b.GetCurrent()).OnClick(func() { choose(b.GetName()) }).Children(func() {
						icon.Of(icon.Check, 14).Style(s.Invisible(!b.GetCurrent()))
						ui.Text(b.GetName()).Style(oneLine)
					})
				}).RowHeight(32).Style(branchList)
				ui.Show(func() bool { return len(shown()) == 0 }, func() {
					ui.Text("没有匹配的分支").Style(s.Padding(6, 10), theme.TextSM, s.TextColor(s.Palette.TextMuted))
				})
			}, func() {
				ui.Column().Style(s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon.Spinner(16, "加载中") })
			})
		})
	}, func() {
		ui.Row().Style(s.Justify(s.End), s.Gap(4), s.Padding(4, 4, 0, 4)).Children(func() {
			ui.Button("").Label("返回").Style(theme.Ghost, theme.ButtonXS).OnClick(func() {
				creating.Set(false)
				input.Focus()
			}).Children(func() {
				icon.Of(icon.ArrowLeft, 14)
				ui.Text("返回")
			})
			ui.Button("创建").Style(theme.Primary, theme.ButtonXS).Disabled(func() bool { return strings.TrimSpace(query.Get()) == "" }).OnClick(create)
		})
	})
	ui.Box().Style(branchRule)
	ui.Show(func() bool { return !creating.Get() }, func() {
		ui.Button("").Label("新建分支…").Style(branchItem).OnClick(func() {
			creating.Set(true)
			input.Focus()
		}).Children(func() {
			icon.Of(icon.GitBranchPlus, 16).Style(subtle)
			ui.Text("新建分支…")
		})
	})
	ui.Button("").Label("查看更改").Style(branchItem).OnClick(func() {
		a.ps.Open(scopeOf(a.key), layout.Diff)
		finish()
	}).Children(func() {
		icon.Of(icon.FileDiff, 16).Style(subtle)
		ui.Text("查看更改")
	})
}

package gitpane

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// worktreeArg is the worktree a GitService call takes for a work tree: ""
// when it holds the workspace, so the review stays at hand.
func worktreeArg(wt *nodev1.Worktree, workspace string) string {
	if slices.Contains(wt.GetWorkspaces(), workspace) {
		return ""
	}
	return wt.GetPath()
}

// busy reports whether a session runs or waits for the person.
func busy(s *nodev1.Session) bool {
	return s.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING || s.GetAttention()
}

// worktreeSessions are the sessions not archived of each work tree, by its
// path: those running or waiting first, then the latest.
func worktreeSessions(worktrees []*nodev1.Worktree, sessions []*nodev1.Session) map[string][]*nodev1.Session {
	byPath := map[string][]*nodev1.Session{}
	for _, se := range sessions {
		if se.GetArchiveTime() != nil {
			continue
		}
		if wt := git.WorktreeOf(worktrees, se); wt != nil {
			byPath[wt.GetPath()] = append(byPath[wt.GetPath()], se)
		}
	}
	for _, list := range byPath {
		slices.SortStableFunc(list, func(a, b *nodev1.Session) int {
			if busy(a) != busy(b) {
				if busy(a) {
					return -1
				}
				return 1
			}
			return b.GetUpdateTime().AsTime().Compare(a.GetUpdateTime().AsTime())
		})
	}
	return byPath
}

// removeBlocked says why a work tree cannot be removed now, "" when it can.
func removeBlocked(wt *nodev1.Worktree, sessions []*nodev1.Session) string {
	switch {
	case wt.GetMain():
		return "主工作区不能移除"
	case wt.GetLocked() && wt.GetLockReason() != "":
		return "已锁定（" + wt.GetLockReason() + "），请先解锁"
	case wt.GetLocked():
		return "已锁定，请先解锁"
	case slices.ContainsFunc(sessions, func(s *nodev1.Session) bool {
		return s.GetArchiveTime() == nil && s.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING
	}):
		return "有运行中的会话，请先停止"
	}
	return ""
}

// infos are the sessions of a node as it last told them, read bound.
func infos(m *state.App, node string) []*nodev1.Session {
	var out []*nodev1.Session
	for _, n := range m.Nodes.Get() {
		if n.ID == node {
			for _, se := range n.Sessions.Get() {
				out = append(out, se.Info.Get())
			}
		}
	}
	return out
}

// whenBack calls fn as the window comes back to the front or into sight.
func whenBack(fn func()) {
	c := ui.Current()
	active, hidden := c.WindowActive(), c.WindowHidden()
	first := true
	ui.Watch(func() bool { return active.Get() && !hidden.Get() }, func(on, _ bool) {
		if on && !first {
			fn()
		}
		first = false
	})
}

var (
	// The worktrees' toolbar: h-9 border-b px-3 text-[13px] text-subtle.
	wtToolbar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(36), s.NoShrink(true), s.Padding(0, 12), s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.Divider), s.FontSize(13), s.TextColor(theme.Subtle))
	// A card: rounded-xl border p-3 gap-2, bg-card/45 (border-strong
	// hovered); the one viewed bg-accent/35 with the primary's border.
	card = s.Of(s.Gap(8), s.Padding(12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Card.Alpha(0.45)),
		s.Hover(s.BorderColor(s.Palette.BorderStrong)))
	cardViewed = s.Of(s.BorderColor(s.Palette.Accent.Alpha(0.45)), s.Background(s.Palette.SurfaceHover.Alpha(0.35)), s.Hover(s.BorderColor(s.Palette.Accent.Alpha(0.45))),
		s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Accent.Alpha(0.15)}))
	wrapRow     = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(6))
	cardBranch  = s.Of(s.FontWeight(s.Medium), s.FontSize(13), s.TextColor(s.Palette.Text), oneLine)
	cardPath    = s.Of(theme.Mono, s.FontSize(11), muted, s.SingleLine(true))
	headLine    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), theme.TextXS, muted)
	cardButtons = s.Of(wrapRow, s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider.Alpha(0.7)))
	// A Badge at sm: h-4 rounded-[.25rem] px-[3px] text-[.625rem] medium.
	badgeBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(16), s.MinWidth(16), s.Padding(0, 3), s.Radius(4), s.BorderWidth(1),
		s.BorderColor(s.Transparent), s.FontSize(10), s.FontWeight(s.Medium), s.NoShrink(true))
	badgePhone     = s.Of(s.Height(20), s.MinWidth(20), theme.TextXS)
	badgeOutline   = s.Of(s.BorderColor(theme.Input), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text))
	badgeSecondary = s.Of(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text))
	badgeInfo      = s.Of(s.Background(theme.InfoBadge), s.TextColor(theme.InfoForeground))
	badgeWarning   = s.Of(s.Background(theme.WarningBadge), s.TextColor(theme.WarningForeground))
	badgeError     = s.Of(s.Background(theme.ErrorBadge), s.TextColor(theme.DestructiveForeground))
	// A session's capsule: rounded-full border px-2 py-0.5 text-xs gap-1.5,
	// at most 52 wide; the session shown bg-primary/10.
	capsule = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MaxWidth(208), s.Padding(2, 8), s.Radius(999), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background.Alpha(0.8)), theme.TextXS, s.TextColor(s.Palette.Text.Alpha(0.85)), s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(s.Palette.BorderStrong), s.Background(s.Palette.SurfaceHover)))
	capsuleOn   = s.Of(s.BorderColor(s.Palette.Accent.Alpha(0.4)), s.Background(s.Palette.Accent.Alpha(0.1)), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	errorBanner = s.Of(s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.3)), s.Background(s.Palette.Danger.Alpha(0.08)),
		theme.TextXS, s.TextColor(theme.DestructiveForeground))
	removeButton = s.Of(ghostXS, s.Margin(0, 0, 0, s.AutoMargin), s.TextColor(theme.DestructiveForeground), s.Hover(s.Background(s.Palette.Danger.Alpha(0.1))))
)

// badge is a Badge at sm, h-5 text-xs on a phone.
func badge(text string, look s.Attr, ic *ui.SVG) ui.Element {
	return ui.Row().Style(badgeBox, look, s.When(phone(), badgePhone)).Children(func() {
		if ic != nil {
			icon.Of(ic, 10)
		}
		ui.Text(text).Style(oneLine)
	})
}

// worktreesView is the work trees of the repository (WorktreesView): each
// with its branch, HEAD, state, the sessions in it and what to do with it.
func worktreesView(p panes.Props, worktree string) {
	m, ws, node := p.M, p.Workspace.Peek().GetName(), p.Key.Node
	g, ps, n := git.For(m, p.Act), panes.Use(), nav.Use()
	list, refresh := g.Worktrees(node, ws)
	// Fetched again as the window comes back; never polled.
	whenBack(refresh)
	worktrees := func() []*nodev1.Worktree { return list.List.Get().GetWorktrees() }
	byPath := ui.NewMemoFunc(func() map[string][]*nodev1.Session { return worktreeSessions(worktrees(), infos(m, node)) }, nil)
	session := p.Session.Info.Get
	viewingOwn := func() bool { return worktree == session().GetWorktreePath() }
	removing, small := ui.NewSignal(""), phone()

	toolbar := func() {
		ui.Row().Style(wtToolbar).Children(func() {
			ui.Text(func() string {
				if list.List.Get() == nil {
					return "Worktrees"
				}
				return fmt.Sprintf("共 %d 个 Worktree", len(worktrees()))
			}).Style(oneLine, tnum)
			ui.Button("").Label("回到本会话的 worktree").Style(s.Dynamic(func() s.Attr {
				if viewingOwn() {
					return s.Of(ghostXS, s.Margin(0, 0, 0, s.AutoMargin))
				}
				return s.Of(outlineXS, s.Margin(0, 0, 0, s.AutoMargin))
			}), s.When(small, phoneXS)).Disabled(viewingOwn).OnClick(func() {
				own := session().GetWorktreePath()
				ps.ShowGit(p.Scope, layout.GitChanges, &own)
			}).Children(func() {
				icon.Of(icon.CornerUpLeft, 12)
				ui.Text("回到本会话的 worktree")
			})
		})
	}
	type phase uint8
	const (
		loading phase = iota
		failed
		emptyList
		cards
	)
	panes.Frame(p, layout.Diff, panes.FrameOptions{Tabs: tabs(p, layout.GitWorktrees), Actions: func() { panes.Button(icon.RefreshCw, "刷新").OnClick(refresh) }, Toolbar: toolbar}, func() {
		ui.DynamicOn(func() phase {
			switch {
			case list.List.Get() == nil && list.Error.Get() == "":
				return loading
			case list.List.Get() == nil:
				return failed
			case len(worktrees()) == 0:
				return emptyList
			}
			return cards
		}, func(ph phase) {
			switch ph {
			case loading:
				ui.Column().Style(centered).Children(func() { icon.Spinner(16, "加载中") })
			case failed:
				panes.Empty(icon.GitBranch, list.Error.Peek(), "重试", refresh)
			case emptyList:
				panes.Empty(icon.GitBranch, "当前仓库没有 Worktree", "", nil)
			default:
				ui.Text(func() string { return "刷新失败：" + list.Error.Get() }).Style(errorBanner, s.Margin(12, 12, 0, 12)).Hidden(func() bool { return list.Error.Get() == "" })
				ui.List(worktrees, func(wt *nodev1.Worktree) string { return wt.GetPath() }, func(wt *nodev1.Worktree, _ ui.ListRow) {
					arg := worktreeArg(wt, ws)
					sessions := func() []*nodev1.Session { return byPath.Get()[wt.GetPath()] }
					worktreeCard(p, wt, worktreeCardOf{
						sessions: sessions,
						viewed:   arg == worktree,
						own:      func() bool { return git.WorktreeOf(worktrees(), session()).GetPath() == wt.GetPath() },
						blocked:  func() string { return removeBlocked(wt, sessions()) },
						view:     func() { ps.ShowGit(p.Scope, layout.GitChanges, &arg) },
						open: func(kind string) {
							n.Go(nav.Route{Page: nav.Home, Node: node, Workspace: ws, Worktree: arg, Kind: kind})
						},
						remove: func() { removing.Set(wt.GetPath()) },
					})
				}).RowStyle(s.Padding(12, 12, 0, 12)).Label("Worktrees").Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 0, 12, 0))
			}
		})
		back(p)
	})
	ui.DynamicOn(removing.Get, func(path string) {
		all := ui.Untrack(worktrees)
		i := slices.IndexFunc(all, func(w *nodev1.Worktree) bool { return w.GetPath() == path })
		if i == -1 {
			return
		}
		wt := all[i]
		removeDialog(p, wt, ui.Untrack(byPath.Get)[path], worktree, func() { removing.Set("") })
	})
}

// worktreeCardOf is what a card shows of its work tree and what it does.
type worktreeCardOf struct {
	sessions func() []*nodev1.Session
	viewed   bool
	own      func() bool
	blocked  func() string
	view     func()
	open     func(kind string)
	remove   func()
}

// worktreeCard is a work tree (WorktreeCard): its branch and badges, its
// path, its HEAD, its sessions, and its buttons.
func worktreeCard(p panes.Props, wt *nodev1.Worktree, o worktreeCardOf) {
	shortSha := wt.GetHead()[:min(7, len(wt.GetHead()))]
	detached := wt.GetBranch() == "" && shortSha != ""
	c, small := ui.Current(), phone()
	ui.Column().Style(card, s.When(o.viewed, cardViewed)).Label(cmp.Or(wt.GetBranch(), shortSha, "尚无提交")).Children(func() {
		ui.Row().Style(wrapRow).Children(func() {
			icon.Of(icon.GitBranch, 14).Style(subtle, noShrink)
			ui.Text(cmp.Or(wt.GetBranch(), shortSha, "尚无提交")).Style(cardBranch, s.When(detached, theme.Mono)).Tooltip(cmp.Or(wt.GetBranch(), wt.GetHead()))
			if detached {
				badge("分离 HEAD", badgeOutline, nil)
			}
			if wt.GetMain() {
				badge("主工作区", badgeSecondary, nil)
			} else {
				badge("linked", badgeOutline, nil)
			}
			if o.viewed {
				badge("当前查看", badgeInfo, nil)
			} else {
				ui.Show(o.own, func() { badge("本会话", badgeSecondary, nil) })
			}
			if wt.GetLocked() {
				text := "已锁定"
				if wt.GetLockReason() != "" {
					text = "已锁定：" + wt.GetLockReason()
				}
				badge(text, s.Of(badgeWarning, s.MaxWidth(176)), icon.Lock).Tooltip(cmp.Or(wt.GetLockReason(), "已锁定"))
			}
			if wt.GetPrunable() {
				badge("目录缺失", badgeError, icon.TriangleAlert)
			}
			ui.Row().Style(s.Gap(8), s.Margin(0, 0, 0, s.AutoMargin), noShrink, theme.TextXS, tnum).Children(func() {
				if wt.GetUpstream() != "" || wt.GetAhead() > 0 || wt.GetBehind() > 0 {
					ui.Text(fmt.Sprintf("↑%d ↓%d", wt.GetAhead(), wt.GetBehind())).Style(muted).Tooltip(wt.GetUpstream())
				}
				switch {
				case wt.GetChangedFiles() > 0:
					badge(fmt.Sprintf("%d 个未提交文件", wt.GetChangedFiles()), badgeWarning, nil)
				case !wt.GetPrunable():
					ui.Text("干净").Style(s.FontSize(11), muted)
				}
			})
		})
		ui.Text(wt.GetPath()).Style(cardPath).Tooltip(wt.GetPath())
		if shortSha != "" || wt.GetHeadSubject() != "" {
			ui.Row().Style(headLine).Children(func() {
				if shortSha != "" {
					ui.Text(shortSha).Style(theme.Mono, s.FontSize(11), s.TextColor(s.Palette.Text.Alpha(0.7)), noShrink)
				}
				ui.Text(cmp.Or(wt.GetHeadSubject(), "（无提交说明）")).Style(oneLine, s.Grow(1), s.TextColor(s.Palette.Text.Alpha(0.85)))
				if t := wt.GetHeadTime(); t != nil {
					ui.Text(usage.FormatRelativeTime(t.AsTime(), c.Now())).Style(s.FontSize(11), tnum, noShrink).
						Tooltip(t.AsTime().Local().Format("2006/1/2 15:04:05"))
				}
			})
		}
		ui.Show(func() bool { return len(o.sessions()) > 0 }, func() {
			ui.Row().Style(wrapRow, s.Padding(2, 0, 0, 0)).Children(func() {
				ui.For(o.sessions, func(se *nodev1.Session) string { return se.GetName() }, func(se *nodev1.Session) {
					sessionCapsule(p, se, se.GetName() == p.Session.Info.Peek().GetName())
				})
			})
		})
		ui.Row().Style(cardButtons).Children(func() {
			cardButton := func(look s.Attr, ic *ui.SVG, text, missing string, do func()) {
				b := ui.Button("").Style(look, s.When(small, phoneXS)).Disabled(wt.GetPrunable()).OnClick(do).Children(func() {
					icon.Of(ic, 12)
					ui.Text(text)
				})
				if wt.GetPrunable() {
					b.Tooltip(missing)
				}
			}
			view := outlineXS
			if o.viewed {
				view = s.Of(theme.Secondary, theme.ButtonXS)
			}
			cardButton(view, icon.Diff, "查看变更", "目录缺失，无法查看变更", o.view)
			cardButton(ghostXS, icon.MessageSquarePlus, "在此新建会话", "目录缺失，无法新建会话", func() { o.open("") })
			cardButton(ghostXS, icon.Users, "发起讨论", "目录缺失，无法发起讨论", func() { o.open("discussion") })
			ui.DynamicOn(o.blocked, func(why string) {
				if why != "" {
					ui.Button("").Label("移除").Style(ghostXS, s.Margin(0, 0, 0, s.AutoMargin), muted, s.When(small, phoneXS)).Disabled(true).Tooltip(why).Children(func() {
						icon.Of(icon.Trash2, 12)
						ui.Text("移除")
					})
					return
				}
				ui.Button("").Label("移除").Style(removeButton, s.When(small, phoneXS)).OnClick(o.remove).Children(func() {
					icon.Of(icon.Trash2, 12)
					ui.Text("移除")
				})
			})
		})
	})
}

// sessionCapsule is a session of a work tree, which goes to it.
func sessionCapsule(p panes.Props, se *nodev1.Session, active bool) {
	n := nav.Use()
	st := sidebar.StatusOf(se)
	title := se.GetTitle()
	if st != 0 {
		title = fmt.Sprintf("%s（%s）", se.GetTitle(), theme.Statuses[st].Label)
	}
	ui.Row().Style(capsule, s.When(active, capsuleOn)).Role(ui.RoleLink).Label(cmp.Or(se.GetTitle(), "未命名会话")).Tooltip(title).
		OnClick(func() { n.Go(nav.SessionOf(state.KeyOf(p.Key.Node, se.GetName()))) }).Children(func() {
		icon.Agent(se.GetAgent(), 14)
		ui.Text(cmp.Or(se.GetTitle(), "未命名会话")).Style(oneLine)
		if st != 0 {
			sidebar.Dot(st)
		}
	})
}

var (
	// The question (AlertDialog): on bg-white/48 (bg-black/28 dark), p-4,
	// max-w-lg rounded-2xl; under sm it sticks to the bottom.
	scrim      = s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(0, 0, 0, 0.28))
	backdrop   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(scrim), s.Align(s.Center), s.Padding(16))
	dialogBox  = s.Of(s.Width(s.Fill), s.MaxWidth(512), s.Radius(theme.Radius2XL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Clip))
	dialogHead = s.Of(s.Gap(8), s.Padding(24))
	heading    = s.Of(s.FontSize(20), s.FixedLineHeight(20), s.FontWeight(s.Semibold))
	explain    = s.Of(theme.TextSM, muted)
	dialogBody = s.Of(s.Gap(12), s.Padding(0, 24, 20, 24), theme.TextSM)
	// Its boxes: rounded-xl border bg-muted/40 px-3 py-2.5 text-xs gap-1.
	infoBox = s.Of(s.Gap(4), s.Padding(10, 12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), theme.TextXS)
	optBox  = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10), s.Padding(10, 12), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Muted.Alpha(0.4)), theme.TextXS, s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Muted.Alpha(0.65))))
	optOff     = s.Of(s.Background(theme.Muted.Alpha(0.2)), s.Opacity(0.6), s.Cursor(s.CursorNotAllowed), s.Hover(s.Background(theme.Muted.Alpha(0.2))))
	dialogFoot = s.Of(s.Direction(s.Horizontal), s.Justify(s.End), s.Gap(8), s.Padding(16, 24), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.72)))
)

// removeDialog asks to remove a linked work tree (RemoveWorktreeDialog):
// it archives the sessions in it first, then removes it, by force and with
// its branch as ticked; close closes it.
func removeDialog(p panes.Props, wt *nodev1.Worktree, sessions []*nodev1.Session, viewed string, close func()) {
	g, ps, scope := git.For(p.M, p.Act), panes.Use(), p.Act.Scope()
	force, deleteBranch, removing := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	shut := func() {
		if !removing.Peek() {
			close()
		}
	}
	remove := func() {
		removing.Set(true)
		var archive func(i int)
		archive = func(i int) {
			if i == len(sessions) {
				g.RemoveWorktree(scope, p.Key.Node, p.Workspace.Peek().GetName(), wt.GetPath(), force.Peek(), deleteBranch.Peek(), func(removed bool) {
					removing.Set(false)
					if !removed {
						return
					}
					if viewed == wt.GetPath() {
						own := p.Session.Info.Peek().GetWorktreePath()
						if own == wt.GetPath() {
							own = ""
						}
						ps.ShowGit(p.Scope, layout.GitWorktrees, &own)
					}
					close()
				})
				return
			}
			se := sessions[i]
			archived := true
			var res *nodev1.UpdateSessionResponse
			scope.Do(func(ctx context.Context) error {
				var err error
				res, err = p.Act.Node(p.Key.Node).Sessions.UpdateSession(ctx, &nodev1.UpdateSessionRequest{Name: se.GetName(), Archived: &archived})
				return err
			}, func(err error) {
				if err != nil {
					removing.Set(false)
					p.M.Report(fmt.Errorf("无法归档会话「%s」：%w", se.GetTitle(), err))
					return
				}
				p.Act.PutSession(p.Key.Node, res.GetSession())
				archive(i + 1)
			})
		}
		archive(0)
	}
	option := func(on *ui.Signal[bool], off bool, title, words string) {
		ui.Row().Style(optBox, s.When(off, optOff)).OnClick(func() {
			if !off && !removing.Peek() {
				on.Set(!on.Peek())
			}
		}).Children(func() {
			ui.Checkbox(on, "").Label(title).Disabled(func() bool { return off || removing.Get() }).Style(s.Margin(2, 0, 0, 0), noShrink)
			ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
				ui.Text(title).Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				ui.Text(words).Style(muted)
			})
		})
	}
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(backdrop).Modal().OverlayShortcut(0, ui.KeyEscape, shut).Children(func() {
			ui.Spacer()
			ui.Column().Style(dialogBox).Label("移除 Worktree？").OnPressOutside(shut).Children(func() {
				ui.Column().Style(dialogHead).Children(func() {
					ui.Text("移除 Worktree？").Style(heading)
					words := "将从磁盘移除该 Worktree 目录。"
					if wt.GetPrunable() {
						words = "目录已缺失，移除将清理该 Worktree 的 Git 记录。"
					}
					ui.Text(words).Style(explain)
				})
				ui.Column().Style(dialogBody).Children(func() {
					ui.Column().Style(infoBox).Children(func() {
						branch := cmp.Or(wt.GetBranch(), "无分支")
						if wt.GetBranch() == "" && wt.GetHead() != "" {
							branch = "分离于 " + wt.GetHead()[:min(7, len(wt.GetHead()))]
						}
						ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
							ui.Text("分支").Style(muted, noShrink)
							ui.Text(branch).Style(s.FontWeight(s.Medium), oneLine)
						})
						ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
							ui.Text("路径").Style(muted, noShrink)
							ui.Text(wt.GetPath()).Style(theme.Mono, s.FontSize(11), s.BreakAll(true), s.MinWidth(0), s.TextColor(s.Palette.Text.Alpha(0.85)))
						})
					})
					if len(sessions) > 0 {
						ui.Column().Style(infoBox, s.Gap(6), s.Background(theme.Muted.Alpha(0.3))).Children(func() {
							ui.Text(fmt.Sprintf("移除前将同时归档以下 %d 个会话：", len(sessions))).Style(s.FontWeight(s.Medium))
							ui.ScrollView().Style(s.MaxHeight(128), s.Gap(4)).Children(func() {
								for _, se := range sessions {
									ui.Row().Style(s.Gap(6), s.TextColor(s.Palette.Text.Alpha(0.9))).Children(func() {
										icon.Agent(se.GetAgent(), 14)
										ui.Text(cmp.Or(se.GetTitle(), "未命名会话")).Style(oneLine, s.Grow(1))
										if st := sidebar.StatusOf(se); st != 0 {
											sidebar.Dot(st)
										}
									})
								}
							})
						})
					}
					forceWords := "即使存在未提交改动也强制移除（git worktree remove --force）"
					if wt.GetChangedFiles() > 0 {
						forceWords = fmt.Sprintf("当前有 %d 个未提交文件，勾选后将丢弃并删除目录", wt.GetChangedFiles())
					}
					option(force, false, "强制删除未提交的改动", forceWords)
					branchWords := "当前处于分离 HEAD 状态，无可删除的本地分支"
					if wt.GetBranch() != "" {
						branchWords = fmt.Sprintf("仅安全删除已合并的分支「%s」（git branch -d）", wt.GetBranch())
					}
					option(deleteBranch, wt.GetBranch() == "", "同时删除本地分支", branchWords)
				})
				ui.Row().Style(dialogFoot).Children(func() {
					ui.Button("取消").Style(theme.Ghost).Disabled(removing).OnClick(shut)
					ui.Button("").Label("移除").Style(theme.Destructive).Disabled(removing).OnClick(remove).Children(func() {
						ui.Show(removing.Get, func() { icon.Spinner(14, "正在移除") })
						ui.Text(func() string {
							if removing.Get() {
								return "正在移除…"
							}
							return "移除"
						})
					})
				})
			})
			ui.Box().Style(s.Grow(3))
		})
	})
}

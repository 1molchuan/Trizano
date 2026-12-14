package session

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The header's widths from which its parts show, as the web's container
// queries (@md 28rem, @lg 32rem, @xl 36rem, @2xl 42rem, @3xl 48rem) have
// them; and the window's, from which the Git chip and the IDE button show
// (md) and the open-in button (sm).
const (
	atMD, atLG, atXL, at2XL, at3XL = 448, 512, 576, 672, 768
	windowSM                       = 640
)

var (
	// .glass-header (whose blur MyGo does not draw), h-topbar, gap-2, px-3,
	// a line below.
	bar = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.Padding(0, 12),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.Background(s.Palette.Background.Alpha(0.86)))
	awayBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true), s.Margin(0, 0, 0, -4))
	iconBtn = s.Of(theme.Ghost, theme.ButtonIconSM, s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	crumbs  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Grow(1), s.MinWidth(0), s.Gap(6), theme.TextSM)
	place   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
	slash   = s.TextColor(s.Palette.TextMuted.Alpha(0.45))
	oneLine = s.Of(s.SingleLine(true), s.MinWidth(0))
	// The workspace's link: rounded-md px-1 py-0.5, muted till hovered.
	wsLink = s.Of(bare, s.Padding(2, 4), s.Radius(theme.RadiusMD), s.MinWidth(0), s.Cursor(s.CursorPointer), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// crumbChip: rounded-full border-border/80 bg-card/80 px-2 py-0.5
	// text-[11px], muted.
	chip      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true), s.Gap(4), s.Padding(2, 8), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Card.Alpha(0.8)), s.FontSize(11), s.FixedLineHeight(16), s.TextColor(s.Palette.TextMuted))
	chipLink  = s.Of(bare, chip, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	clayChip  = s.Of(chip, s.BorderColor(theme.Clay.Alpha(0.3)), s.Background(theme.Clay.Alpha(0.1)), s.TextColor(theme.Clay))
	titleCell = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Grow(1), s.MinWidth(40), s.Gap(8))
	// The title's trigger: rounded-md px-1 py-0.5, the accent while hovered
	// or open.
	titleBtn  = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.MinWidth(0), s.Gap(4), s.Padding(2, 4), s.Radius(theme.RadiusMD), s.Background(s.Transparent), s.BorderWidth(0), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	titleOpen = s.Background(s.Palette.SurfaceHover)
	titleText = s.Of(oneLine, s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
	// A menu's item as the web's: min-h-7, rounded-sm.
	menuItemLook = s.Of(s.MinHeight(28), s.Radius(theme.RadiusSM))
	chevron      = s.TextColor(s.Palette.TextMuted.Alpha(0.7))
	// The rename field: rounded-sm px-1, a ring of --ring at half inside it,
	// whole while focused.
	renameField = s.Of(s.Grow(1), s.MinWidth(0), s.Padding(0, 4), s.Radius(theme.RadiusSM), s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Palette.Focus.Alpha(0.5)),
		s.FontWeight(s.Medium), theme.TextSM, s.Focused(s.BorderColor(s.Palette.Focus)))
	trailingRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))
	// GitChangesChip: h-7 rounded-full border px-2.5, mono text-[11px].
	gitChip = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.NoShrink(true), s.Gap(6), s.Padding(0, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(theme.Card.Alpha(0.8)), s.FontSize(11), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	gitRule = s.Of(s.Width(1), s.Height(12), s.Background(s.Palette.Border))
	// IdeButton: h-7 rounded-md px-2 gap-0.5, text-xs muted.
	ideBtn = s.Of(bare, s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.NoShrink(true), s.Gap(2), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.Background(s.Transparent), s.BorderWidth(0),
		theme.TextXS, s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

// Header is a session's header atop its chat (ChatHeader): where it is, its
// title opening its menu, its state, and at its end the open-in and IDE
// buttons and trailing, the pane's toggles. sidebar is the window's sidebar,
// whose toggle the top-left pane's header holds while it is away.
func Header(m *state.App, act state.Actions, key state.SessionKey, pane *stage.Pane, sidebar panes.Sidebar, trailing func()) {
	c := ui.Current()
	h := hosts[c]
	se := ui.Untrack(func() *state.Session { return m.Session(key) })
	n := ui.Untrack(func() *state.Node { return nodeOf(m, key.Node) })
	info := se.Info.Get
	ws := ui.NewMemo(func() *nodev1.Workspace { return workspaceOf(n, info().GetWorkspace()) })
	ps := panes.Use()
	// The panes' toggle sits in this header unless the panes show beside the
	// chat, where their last column's header holds it.
	toggle := func() bool {
		v, l := ps.View(scopeOf(key)), ps.Layout(scopeOf(key))
		shown := (len(l.Columns) > 0 || v.Launcher) && !v.Away
		return !(shown && v.Mode == layout.ModeColumns)
	}
	away := func() bool { return pane.TopLeft() && sidebar.Away() }
	el := ui.Row().Style(bar, titlebar.Inset(away, func() bool { return pane.TopRight() && toggle() }, 12, 12)).Label("会话头部")
	width := el.Size()
	below := func(w float32) func() bool { return func() bool { return width.Get().Width < w } }
	window := c.Size()
	phone := func() bool { return window.Get().Width < phoneMax }
	scope := scopeOf(key)
	entry := h.scripts.Watch(key.Node, se.Info.Peek().GetWorkspace())

	ui.Show(pane.Focused, func() {
		keys.Handle(keys.SessionSearch, func() { h.hooks.Search(key) })
		ui.Show(func() bool { return h.set.CanOpenIn(c) }, func() { keys.Handle(keys.EditorOpen, func() { OpenIn(c, key) }) })
	})

	el.Children(func() {
		titlebar.Handle(pane.Top)
		ui.Show(away, func() {
			ui.Row().Style(awayBox).Children(func() {
				ui.Box().Tooltip(panes.Hint("展开侧边栏", keys.SidebarToggle)).Children(sidebar.Trigger)
				usage.QuotaRing(m, act, usage.RingOptions{Size: 26, Side: ui.SideBottom, Align: s.Start})
				ui.Button("").Label("新会话").Tooltip(panes.Hint("新会话", keys.SessionNew)).Style(iconBtn).Hidden(phone).
					OnClick(func() { startSession(h) }).Children(func() { icon.Of(icon.SquarePen, 16) })
			})
		})
		ui.Row().Style(crumbs).Label("会话位置").Children(func() {
			ui.Row().Style(place).Hidden(below(at2XL)).Children(func() {
				icon.Of(icon.Server, 14).Style(s.Opacity(0.8))
				ui.Text(func() string { return n.Info.Get().GetTitle() }).Style(oneLine)
			})
			ui.Text("/").Style(slash).Hidden(below(at2XL))
			ui.Button("").Label("在这个工作区新建会话").Tooltip("在这个工作区新建会话").Style(wsLink).Hidden(below(atLG)).
				OnClick(func() { h.nav.Go(nav.Route{Node: key.Node, Workspace: info().GetWorkspace()}) }).
				Children(func() { ui.Text(func() string { return ws.Get().GetTitle() }).Style(oneLine) })
			ui.Text("/").Style(slash).Hidden(below(atLG))
			ui.Show(func() bool { return info().GetParent().GetSession() != "" }, func() {
				ui.Button("").Label("返回父会话").Tooltip("返回父会话").Style(chipLink, theme.TextXS).OnClick(func() {
					p := info().GetParent()
					node := p.GetNodeId()
					if node == "" {
						node = key.Node
					}
					h.nav.Go(nav.SessionOf(state.KeyOf(node, p.GetSession())))
				}).Children(func() {
					icon.Of(icon.CornerUpLeft, 12)
					ui.Text("父会话")
				})
			})
			ui.Row().Style(titleCell).Children(func() {
				titleMenu(h, key, se, pane)
				ui.Show(func() bool { return isDiscussion(info()) && info().GetDiscussion() != nil }, func() {
					ui.Row().Style(clayChip).Hidden(below(at2XL)).Children(func() {
						ui.Text(func() string {
							d := info().GetDiscussion()
							return fmt.Sprintf("%s · %d 人", d.GetModeSnapshot().GetTitle(), len(d.GetParticipants()))
						})
					})
				})
				ui.Show(func() bool { return info().GetForkedFrom() != "" }, func() {
					at := func() int32 { return info().GetForkedAtTurn() }
					ui.Button("").Label("查看分叉源会话").Style(chipLink).Hidden(below(at3XL)).
						Tooltip(func() string {
							if at() > 0 {
								return fmt.Sprintf("查看分叉源会话（第 %d 轮）", at())
							}
							return "查看分叉源会话"
						}).
						OnClick(func() { h.nav.Go(nav.SessionOf(state.KeyOf(key.Node, info().GetForkedFrom()))) }).
						Children(func() {
							icon.Of(icon.GitFork, 12).Style(s.TextColor(theme.Clay))
							ui.Text(func() string {
								if at() > 0 {
									return fmt.Sprintf("分叉自第 %d 轮", at())
								}
								return "分叉会话"
							})
						})
				})
				ui.Show(func() bool { return info().GetWorktreeBranch() != "" }, func() {
					ui.Row().Style(chip, s.MaxWidth(176)).Hidden(below(atXL)).
						Tooltip(func() string {
							if p := info().GetWorktreePath(); p != "" {
								return "Git Worktree: " + p
							}
							return info().GetWorktreeBranch()
						}).
						Children(func() {
							icon.Of(icon.GitBranch, 12).Style(s.TextColor(theme.Clay))
							ui.Text(func() string { return info().GetWorktreeBranch() }).Style(oneLine)
						})
				})
			})
		})
		ui.Row().Style(trailingRow).Children(func() {
			statusPill(m, key, n, se)
			multiHidden := func(w float32) func() bool { return func() bool { return pane.Multi() && width.Get().Width < w } }
			ui.DynamicOn(func() string { return info().GetWorktreePath() }, func(worktree string) {
				ui.Box().Hidden(multiHidden(atMD)).Children(func() { gitChanges(h, key, scope, se.Info.Peek().GetWorkspace(), worktree, phone) })
			})
			ui.Row().Style(trailingRow).Hidden(multiHidden(atLG)).Children(func() {
				ui.Show(func() bool { return !phone() || c.Preferences().Pointer != ui.PointerCoarse }, func() { openInButton(h, key, n, se, ws, entry) })
				ui.Button("").Label("IDE").Tooltip("在 IDE 窗口中打开这个工作区").Style(ideBtn).Hidden(phone).
					OnClick(func() {
						h.nav.Go(nav.Route{Page: nav.IDE, Node: key.Node, Workspace: idOf(info().GetWorkspace()), Session: key.Session})
					}).
					Children(func() {
						ui.Text("IDE")
						icon.Of(icon.ArrowUpRight, 14)
					})
			})
			trailing()
		})
	})
}

// startSession goes to a new session in the focused pane's workspace
// (useStartSession).
func startSession(h *host) {
	r := nav.Route{}
	if c := h.split.FocusedContent(); c.Kind == layout.KindSession {
		if se := h.m.Session(c.SessionKey()); se != nil {
			r.Node, r.Workspace = c.Node, se.Info.Peek().GetWorkspace()
		}
	}
	h.nav.Go(r)
}

// titleMenu is the session's title opening its menu (TitleMenu): the search
// of its timeline, another session beside it, then its actions; renaming
// edits the title in place.
// EmbeddedTitle uses the same session actions without the stage split menu.
func EmbeddedTitle(se *state.Session, search func()) {
	titleActions(hosts[ui.Current()], se.Key, se, nil, search)
}

func titleMenu(h *host, key state.SessionKey, se *state.Session, pane *stage.Pane) {
	titleActions(h, key, se, pane, func() { h.hooks.Search(key) })
}

func titleActions(h *host, key state.SessionKey, se *state.Session, pane *stage.Pane, search func()) {
	info := se.Info.Get
	renaming := ui.NewSignal(false)
	open := ui.NewSignal(false)
	ui.Show(renaming, func() {
		current := se.Info.Peek().GetTitle()
		text := ui.NewSignal(current)
		done := func() {
			if renaming.Peek() {
				renaming.Set(false)
				Rename(h.c, key, strings.TrimSpace(text.Peek()))
			}
		}
		in := ui.TextInputBase(text).OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyEnter:
				done()
			case ui.KeyEscape:
				// Esc ends the rename only, not the turn or a sheet around the
				// header.
				text.Set(current)
				done()
			default:
				return false
			}
			return true
		})
		in.SetTextSelection(0, len([]rune(current)))
		in.Label("会话标题").Style(renameField).OnFocusLeave(done).AutoFocus()
	}, func() {
		ui.Button("").Label(func() string { return info().GetTitle() + " 的操作" }).Style(titleBtn, s.When(open.Get, titleOpen)).
			PopoverMenuButton(func(m *ui.Menu) {
				m.Style(s.Width(240)).ItemStyle(menuItemLook)
				panes.MenuItem(m, icon.Search, "会话内搜索", keys.SessionSearch).OnClick(search)
				if pane != nil && !pane.Single() {
					splitMenu(h, m, pane)
				}
				m.Separator()
				actions := Actions(h.c, key, Opts{Rename: func() { renaming.Set(true) }, Handoff: func() { Handoff(h.c, key, 0, "", nil) }})
				var shown []Action
				for _, a := range actions {
					if pane == nil && (a.ID == "pin" || a.ID == "unpin" || a.ID == "archive" || a.ID == "handoff") {
						continue
					}
					if a.ID != "split-open" {
						shown = append(shown, a)
					}
				}
				MenuItems(m, shown)
			}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.Start}, Open: open}).
			Children(func() {
				generating := func() bool { return info().GetTitleGenerating() }
				ui.Show(generating, func() {
					icon.Of(icon.Sparkles, 14).Style(s.TextColor(s.Palette.Accent), theme.Pulse(1, func() bool { return true })).Label("正在自动生成标题")
				})
				// animate-pulse opacity-80 while the title is written.
				ui.Text(func() string { return info().GetTitle() }).Style(titleText, theme.Pulse(0.8, generating))
				icon.Of(icon.ChevronDown, 14).Style(chevron)
			})
	})
}

// splitMenu is another session to open beside the pane, the most recently
// active first, or closing the pane (SplitMenu).
func splitMenu(h *host, m *ui.Menu, pane *stage.Pane) {
	label := "与另一会话分屏对比"
	if pane.Multi() {
		label = "分屏对比"
	}
	m.Submenu(label, func(m *ui.Menu) {
		m.Style(s.Width(256), s.MaxHeight(288)).ItemStyle(menuItemLook)
		if pane.CanClose() {
			panes.MenuItem(m, icon.X, "关闭当前面板", "").OnClick(pane.Close)
			m.Separator()
		}
		open := map[state.SessionKey]bool{}
		for _, l := range layout.Leaves(h.split.Root.Peek()) {
			if l.Content.Kind == layout.KindSession {
				open[l.Content.SessionKey()] = true
			}
		}
		nodes := model.Snapshot(h.m.Nodes.Peek())
		candidates := model.SplitCandidates(nodes, open)
		if len(candidates) == 0 {
			m.Item("没有其他可分屏的活跃会话").Disabled(true)
		}
		for _, p := range candidates {
			k := p.S.Key
			node := nodeOf(h.m, k.Node).Info.Peek().GetTitle()
			m.Item(p.S.Info.Peek().GetTitle()).Disabled(!pane.CanSplitRight()).Trailing(node).Content(func(ui.MenuItemContent) {
				ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
					icon.Agent(p.S.Info.Peek().GetAgent(), 14)
					ui.Text(p.S.Info.Peek().GetTitle()).Style(oneLine)
				})
			}).OnClick(func() { h.split.Split(pane.ID, layout.Row, layout.SplitOpts{Content: layout.SessionContent(k)}) })
		}
	}).Content(func(ui.MenuItemContent) {
		ui.Row().Style(s.Gap(8)).Children(func() {
			icon.Of(icon.Columns2, 16)
			ui.Text(label)
		})
	})
}

// statusOf is what a session needs from the person, if anything
// (useSessionStatus): the kind of prompt it waits on once its timeline
// tells, or that its running parent answers for it.
func statusOf(m *state.App, key state.SessionKey, info *nodev1.Session) theme.Status {
	switch {
	case info.GetAttention():
		if p := info.GetParent(); p.GetSession() != "" {
			node := p.GetNodeId()
			if node == "" {
				node = key.Node
			}
			if ps := m.Session(state.KeyOf(node, p.GetSession())); ps != nil && ps.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
				return theme.ParentHandling
			}
		}
		return waitingOn(m.Timeline(key).Items.Get())
	case info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING:
		return theme.Working
	case info.GetState() == nodev1.SessionState_SESSION_STATE_FAILED:
		return theme.Failed
	}
	return 0
}

// waitingOn is the kind of the prompt a session waits on, "waiting" until
// its timeline tells.
func waitingOn(items []*state.Item) theme.Status {
	for i := len(items) - 1; i >= 0; i-- {
		p := items[i].Value.Get().GetPrompt()
		if p == nil || p.GetState() != nodev1.PromptState_PROMPT_STATE_PENDING {
			continue
		}
		switch p.GetKind() {
		case nodev1.PromptKind_PROMPT_KIND_PLAN:
			return theme.Plan
		case nodev1.PromptKind_PROMPT_KIND_QUESTION:
			return theme.Question
		}
		return theme.Approval
	}
	return theme.Waiting
}

// statusPill is the session's state, its dot and words, with the time its
// turn has run while it works (StatusPill, useTurnElapsed).
func statusPill(m *state.App, key state.SessionKey, n *state.Node, se *state.Session) {
	c := ui.Current()
	sn := seen.Use()
	status := ui.NewMemo(func() theme.Status {
		if st := statusOf(m, key, se.Info.Get()); st != 0 {
			return st
		}
		if sn.Unseen(se) {
			return theme.Completed
		}
		return 0
	})
	ui.DynamicOn(status.Get, func(st theme.Status) {
		if st == 0 {
			return
		}
		look := theme.Statuses[st]
		label := ui.NewSignal(look.Label)
		ui.Row().Style(s.Gap(4), s.NoShrink(true), theme.TextXS, s.TextColor(look.Text)).Label("会话状态").Children(func() {
			dot := ui.Box().Style(theme.Dot, s.Background(look.Dot))
			if look.Pulse {
				dot.Style(theme.StatusPulse(nil))
			}
			ui.Text(label)
		})
		if st != theme.Working {
			return
		}
		// The time shows while the node is online and tells when the turn
		// began, one tick a second, or a minute while the window's looping
		// animations rest (theme.Ticks).
		looping := theme.Looping(c)
		ui.Show(func() bool { return online(n) && se.Info.Get().GetTurnStartTime() != nil }, func() {
			ui.Watch(func() *timestamppb.Timestamp { return se.Info.Get().GetTurnStartTime() }, func(start, _ *timestamppb.Timestamp) {
				var stop func()
				var tick func()
				tick = func() {
					label.Set(look.Label + " " + format.LiveDuration(c.Now().Sub(start.AsTime())))
					stop = c.After(theme.Ticks(looping, time.Second), tick)
				}
				tick()
				ui.Watch(looping.Get, func(on, was bool) {
					if on && !was {
						stop()
						tick()
					}
				})
				ui.OnCleanup(func() {
					stop()
					label.Set(look.Label)
				})
			})
		})
	})
}

// gitChanges is the "+N −M" and "↑ahead ↓behind" chip of the session's
// work tree, once it has changes or diverged from upstream, which opens the
// Git pane (GitChangesChip). The header keeps the status fresh.
func gitChanges(h *host, key state.SessionKey, scope, workspace, worktree string, phone func() bool) {
	tree := git.For(h.m, h.act).Watch(git.Key{Node: key.Node, Workspace: workspace, Worktree: worktree}, false)
	ps := panes.Use()
	status := tree.Status.Get
	ui.Show(func() bool {
		st := status()
		return st.GetRepository() && (len(st.GetFiles()) > 0 || st.GetAhead() > 0 || st.GetBehind() > 0)
	}, func() {
		summary := func() string {
			st := status()
			var parts []string
			if len(st.GetFiles()) > 0 {
				parts = append(parts, fmt.Sprintf("%d 个变更文件", len(st.GetFiles())))
			}
			if st.GetAhead() > 0 {
				parts = append(parts, fmt.Sprintf("领先上游 %d 个提交", st.GetAhead()))
			}
			if st.GetBehind() > 0 {
				parts = append(parts, fmt.Sprintf("落后上游 %d 个提交", st.GetBehind()))
			}
			return strings.Join(parts, " · ")
		}
		ui.Button("").Label(func() string { return "查看变更（" + summary() + "）" }).Tooltip(func() string { return panes.Hint("查看 "+summary(), keys.PaneDiff)() }).
			Style(gitChip).Hidden(phone).OnClick(func() { ps.Open(scope, layout.Diff) }).Children(func() { changeCounts(status) })
	})
}

// changeCounts is a status's "+N −M" (or "N 处变更" for changes without
// lines) and, with divergence, its "↑ahead ↓behind" after a rule.
func changeCounts(status func() *nodev1.GitStatus) {
	files := func() bool { return len(status().GetFiles()) > 0 }
	lines := func() bool { return status().GetInsertions() > 0 || status().GetDeletions() > 0 }
	diverged := func() bool { return status().GetAhead() > 0 || status().GetBehind() > 0 }
	count := func(on func() bool, color s.Color, text func() string) {
		ui.Text(text).Style(s.TextColor(color)).Hidden(func() bool { return !on() })
	}
	ui.Row().Style(s.Gap(4)).Hidden(func() bool { return !files() }).Children(func() {
		count(func() bool { return lines() && status().GetInsertions() > 0 }, theme.DiffAdd, func() string { return fmt.Sprintf("+%d", status().GetInsertions()) })
		count(func() bool { return lines() && status().GetDeletions() > 0 }, theme.DiffDel, func() string { return fmt.Sprintf("−%d", status().GetDeletions()) })
		count(func() bool { return !lines() }, theme.WarningForeground, func() string { return fmt.Sprintf("%d 处变更", len(status().GetFiles())) })
	})
	ui.Box().Style(gitRule).Hidden(func() bool { return !files() || !diverged() })
	ui.Row().Style(s.Gap(4)).Hidden(func() bool { return !diverged() }).Children(func() {
		count(func() bool { return status().GetAhead() > 0 }, theme.InfoForeground, func() string { return fmt.Sprintf("↑%d", status().GetAhead()) })
		count(func() bool { return status().GetBehind() > 0 }, theme.WarningForeground, func() string { return fmt.Sprintf("↓%d", status().GetBehind()) })
	})
}

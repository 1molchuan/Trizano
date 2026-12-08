package sidebar

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// indent is a level of a tree: an icon and its gap, so a child's icon starts
// under its parent's title.
const indent = 24

// confirmFor is how long the archive button asks to be clicked again, as
// the web's CONFIRM_MS.
const confirmFor = 3 * time.Second

// railX is the middle of the icon of a row at depth, where the rail down its
// children runs.
func railX(depth int) float32 { return float32(inset+depth*indent) + 8 }

var (
	rowGroup = s.Of(s.Position(s.Relative))
	// A row: rounded-lg gap-2 pe-2, h-8 (min-h-10 py-1 with a second line),
	// the accent while hovered, --sidebar-selected while shown.
	lineBase = s.Of(s.Gap(8), s.Radius(theme.RadiusLG), s.Cursor(s.CursorPointer), s.GroupHover(s.Background(s.Palette.SurfaceHover)))
	lineOne  = s.Height(32)
	lineTwo  = s.MinHeight(40)
	lineOn   = s.Of(s.Background(theme.SidebarSelected), s.GroupHover(s.Background(theme.SidebarSelected)))
	// A rail down the children of an open row: 1 wide, the foreground at 20%.
	rail = s.Of(s.Position(s.Absolute), s.Width(1), s.Top(0), s.Background(s.Palette.Text.Alpha(0.2)))
	// The mark holds the dot of a state on its corner, ringed in the
	// sidebar's color.
	markDot  = s.Of(s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(2), s.BorderColor(theme.Sidebar), s.Position(s.Absolute), s.Right(-4), s.Bottom(-4))
	titleCol = s.Of(s.Grow(1), s.MinWidth(0))
	titleRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0))
	subRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0), theme.TextXS, toneMuted)
	meta     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))
	tailText = s.Of(theme.TextXS, toneMuted, s.FontFeatures("tnum"))
	away     = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted.Alpha(0.8)))
	// The count of a parent's children: text-[10px] leading-4; shut, in a
	// pill, amber while one waits.
	kidsBase    = s.Of(s.FontSize(10), s.FixedLineHeight(16), s.FontFeatures("tnum"))
	kidsOpen    = s.Of(kidsBase, s.Padding(0, 2), s.TextColor(s.Palette.TextMuted.Alpha(0.7)))
	kidsWaiting = s.Of(kidsBase, s.Padding(0, 4), s.Radius(theme.RadiusSM), s.Background(theme.WaitingBadge), s.TextColor(theme.Statuses[theme.Waiting].Text))
	kidsShut    = s.Of(kidsBase, s.Padding(0, 4), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover.Alpha(0.7)), toneMuted)
	// The button over the end of a row while it is hovered.
	action      = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(6), s.Direction(s.Horizontal), s.Align(s.Center))
	actionHover = s.Of(s.Invisible(true), s.GroupHover(s.Invisible(false)))
	actionIcon  = s.Of(theme.Ghost, theme.ButtonIconXS, toneMuted, s.Hover(s.Background(s.Palette.SurfaceHover), toneText))
	confirmBtn  = s.Of(theme.Ghost, theme.ButtonXS, s.Background(theme.Sidebar), s.TextColor(theme.DestructiveForeground), s.Hover(s.Background(s.Palette.SurfaceHover)))
	// The arrow showing a row's children, over its mark.
	toggleBox = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Direction(s.Horizontal), s.Align(s.Center))
	toggleBtn = s.Of(s.Width(16), s.Height(16), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), toneMuted, s.Hover(toneText))
	// The rename field: h-7 rounded-md bg-sidebar px-2 text-sm, ringed.
	renameRow   = s.Of(s.Height(32), s.Direction(s.Horizontal), s.Align(s.Center))
	renameField = s.Of(s.Height(28), s.Grow(1), s.MinWidth(0), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.Background(theme.Sidebar), theme.TextSM,
		s.BorderWidth(1), s.BorderColor(s.Palette.Focus.Alpha(0.5)), s.Focused(s.BorderColor(s.Palette.Focus)))
	// A terminal's row: h-8 gap-2 rounded-lg ps-2.5 pe-2 text-[13px].
	termBase = s.Of(s.Height(32), s.Gap(8), s.Radius(theme.RadiusLG), s.Padding(0, 8, 0, inset), s.FontSize(13), s.Cursor(s.CursorPointer),
		s.GroupHover(s.Background(s.Palette.SurfaceHover)))
	termOn  = s.Of(termBase, lineOn, toneText)
	termOff = s.Of(termBase, toneMuted)
)

// titlePulse is the pulse of a title being written, animate-pulse; made as
// it starts, for none to run while no title is written.
func titlePulse() s.Attr {
	return ui.LiveOpacity(ui.Keyframes([]ui.Keyframe{{Value: 1}, {At: time.Second, Value: 0.5}, {At: 2 * time.Second, Value: 1}}, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))
}

// said is whether a state is one a person has to act on, said in words at
// the end of a row; the others show as the dot on its mark.
func said(st theme.Status) bool { return st >= theme.Waiting && st <= theme.Plan || st == theme.Failed }

// status is what a session needs from the person, as the web's
// useSessionStatus: an answer, patience, a look at a failure or at finished
// work; 0 for nothing. A session waiting tells on what once its timeline
// is loaded.
func (sb *side) status(se *state.Session) theme.Status {
	info := se.Info.Get()
	if info.GetAttention() {
		if par := info.GetParent(); par.GetSession() != "" {
			node := par.GetNodeId()
			if node == "" {
				node = se.Key.Node
			}
			if p := sb.m.Session(state.KeyOf(node, par.GetSession())); p != nil && p.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
				return theme.ParentHandling
			}
		}
		items := sb.m.Timeline(se.Key).Items.Get()
		for i := len(items) - 1; i >= 0; i-- {
			if p := items[i].Value.Get().GetPrompt(); p != nil && p.GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
				switch p.GetKind() {
				case nodev1.PromptKind_PROMPT_KIND_PLAN:
					return theme.Plan
				case nodev1.PromptKind_PROMPT_KIND_QUESTION:
					return theme.Question
				}
				return theme.Approval
			}
		}
		return theme.Waiting
	}
	switch info.GetState() {
	case nodev1.SessionState_SESSION_STATE_RUNNING:
		return theme.Working
	case nodev1.SessionState_SESSION_STATE_FAILED:
		return theme.Failed
	}
	if sb.seen.Unseen(se) {
		return theme.Completed
	}
	return 0
}

// elapsed is how long a turn has run, as the web's formatLiveDuration.
func elapsed(d time.Duration) string {
	sec := max(0, int(d.Seconds()))
	m, h := sec/60, sec/3600
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %02dm", h, m%60)
	case m > 0:
		return fmt.Sprintf("%dm %02ds", m, sec%60)
	}
	return fmt.Sprintf("%ds", sec)
}

// What ends a session's row.
const (
	tailNone uint8 = iota
	tailArchived
	tailSaid
	tailRunning
	tailTime
)

// sessionRow is a session's row, or its rename field while it is renamed.
func (sb *side) sessionRow(r row) {
	depth := min(int(r.depth), model.MaxTreeDepth)
	ui.Show(func() bool { return sb.editing.Is(r.session) }, func() {
		se := r.session
		title := se.Info.Peek().GetTitle()
		ui.Row().Style(renameRow, s.Padding(0, 8, 0, float32(inset+depth*indent+20))).Children(func() {
			sb.renameField("会话标题", title, func(t string) {
				if t != "" && t != title {
					sb.update(r.node.ID, "无法重命名", &nodev1.UpdateSessionRequest{Name: se.Info.Peek().GetName(), Title: proto.String(t)}, nil)
				}
			})
		})
	}, func() { sb.sessionLine(r, depth) })
}

// sessionLine is a session's row, one line high: the agent's mark with
// the state as a dot on its corner, the title, and the state in words or
// the time. Its place, branch and delegation show in its tip; right click
// for its actions, double click the title of the one shown to rename it,
// hover for the archive button. A row with children swaps its mark for the
// arrow showing them as it is hovered; open, they hang under it on rails.
func (sb *side) sessionLine(r row, depth int) {
	se, n := r.session, r.node
	info := se.Info.Get
	archived := func() bool { return info().GetArchiveTime() != nil }
	status := ui.NewMemo(func() theme.Status {
		if archived() {
			return 0
		}
		return sb.status(se)
	})
	active := func() bool { return sb.isOpen.Is(se.Key) }
	label := func() theme.Status {
		if st := status.Get(); online(n) && said(st) {
			return st
		}
		return 0
	}
	quiet := func() bool { return online(n) && !archived() && status.Get() == 0 && !active() }
	dot := func() theme.Status {
		if !online(n) || label() != 0 {
			return 0
		}
		if st := status.Get(); st != 0 {
			return st
		}
		if r.toggle && !r.open {
			switch {
			case r.kids.Waiting > 0:
				return theme.Waiting
			case r.kids.Running > 0:
				return theme.Working
			}
		}
		return 0
	}
	where := func() string {
		var parts []string
		if r.place || sb.set.SidebarShowMachine.Get() {
			parts = append(parts, n.Info.Get().GetTitle())
		}
		if r.place || sb.set.SidebarShowWorkspace.Get() {
			parts = append(parts, workspaceTitle(n, info().GetWorkspace()))
		}
		return strings.Join(parts, " / ")
	}
	branch := func() bool { return sb.set.SidebarShowBranch.Get() && info().GetWorktreeBranch() != "" }
	second := func() bool { return where() != "" || branch() }
	confirming := ui.NewSignal(false)
	shownAtClick := false

	li := ui.Box().Group().Style(rowGroup)
	li.Children(func() {
		for level := range depth {
			bottom := float32(0)
			if r.ends&(1<<level) != 0 {
				bottom = 6
			}
			ui.Box().Style(rail, s.Left(railX(level)-0.5), s.Bottom(bottom))
		}
		if r.open && r.toggle && int(r.depth) < model.MaxTreeDepth {
			// From under this row's icon: calc(50% + 10px).
			ui.Box().Style(rail, s.Left(railX(depth)-0.5), s.Bottom(0), s.Top(func() s.Length {
				if second() {
					return 30
				}
				return 26
			}))
		}
		size, fontSize := float32(16), float32(13)
		if depth > 0 {
			size, fontSize = 14, 12.5
		}
		look := s.Of(lineBase, s.FontSize(fontSize), s.Padding(0, 8, 0, float32(inset+depth*indent)))
		line := ui.Row().Style(s.Dynamic(func() s.Attr {
			st := s.Of(look, lineOne)
			if second() {
				st = s.Of(look, lineTwo, s.Padding(4, 8, 4, float32(inset+depth*indent)))
			}
			if active() {
				return s.Of(st, lineOn)
			}
			return st
		}), s.Opacity(func() float32 {
			if !online(n) || archived() {
				return 0.55
			}
			return 1
		})).Label(func() string { return info().GetTitle() }).OnClick(func() { sb.nav.Go(nav.SessionOf(se.Key)) }).Drag(dnd.Session{Key: se.Key}).OnPointer(func(ev ui.PointerEvent) {
			// Double clicking renames only the row shown as the double
			// click began: its first click opened another row.
			if ev.Kind != ui.PointerPress || ev.Button != 0 {
				return
			}
			if ev.Clicks == 1 {
				shownAtClick = sb.focused.Peek() == se.Key
			} else if ev.Clicks == 2 && shownAtClick {
				sb.renaming.Set(se)
			}
		})
		line.Children(func() {
			markHover := s.GroupHover(s.Opacity(1))
			if r.toggle {
				markHover = s.Of(s.GroupHover(s.Opacity(0)), s.When(sb.coarse, s.Opacity(0)))
			}
			ui.Box().Style(mark16, s.Opacity(func() float32 {
				if quiet() {
					return 0.55
				}
				return 1
			}), markHover).Children(func() {
				icon.Agent(se.Info.Peek().GetAgent(), size)
				ui.DynamicOn(dot, func(st theme.Status) {
					if st != 0 {
						Dot(st).Style(markDot)
					}
				})
			})
			ui.Column().Style(titleCol).Children(func() {
				generating := func() bool { return online(n) && !archived() && info().GetTitleGenerating() }
				ui.Row().Style(titleRow, s.Dynamic(func() s.Attr {
					var tone s.Attr
					switch st := status.Get(); {
					case !online(n) || archived():
						tone = toneMuted
					case label() != 0 || st == theme.Completed:
						tone = s.Of(toneText, s.FontWeight(s.Medium))
					case quiet():
						tone = toneMuted
					default:
						tone = toneText
					}
					if generating() {
						return s.Of(tone, titlePulse())
					}
					return tone
				})).Children(func() {
					ui.Show(generating, func() { icon.Of(icon.Sparkles, 12).Style(s.TextColor(s.Palette.Accent)) })
					ui.Text(func() string { return info().GetTitle() }).Style(one)
				})
				ui.Row().Style(subRow).Hidden(func() bool { return !second() }).Children(func() {
					ui.Text(where).Style(one).Hidden(func() bool { return where() == "" })
					ui.Text("·").Style(s.NoShrink(true)).Hidden(func() bool { return where() == "" || !branch() })
					ui.Show(branch, func() {
						icon.Of(icon.GitBranch, 12)
						ui.Text(func() string { return info().GetWorktreeBranch() }).Style(one)
					})
				})
			})
			ui.Row().Style(meta, s.Dynamic(func() s.Attr {
				if confirming.Get() {
					return s.Invisible(true)
				}
				return s.GroupHover(s.Invisible(true))
			})).Children(func() {
				if par := se.Info.Peek().GetParent(); r.depth > 0 && par.GetNodeId() != "" && par.GetNodeId() != n.ID {
					ui.Text(func() string { return "@" + n.Info.Get().GetTitle() }).Style(away)
				}
				if r.toggle {
					look := kidsShut
					switch {
					case r.open:
						look = kidsOpen
					case r.kids.Waiting > 0:
						look = kidsWaiting
					}
					ui.Text(strconv.Itoa(r.kids.Total)).Style(look)
				}
				ui.DynamicOn(func() uint8 {
					switch {
					case archived():
						return tailArchived
					case label() != 0:
						return tailSaid
					case online(n) && status.Get() == theme.Working:
						return tailRunning
					case sb.set.SidebarShowTime.Get():
						return tailTime
					}
					return tailNone
				}, func(kind uint8) {
					switch kind {
					case tailArchived:
						ui.Text("已归档").Style(theme.TextXS, toneMuted)
					case tailSaid:
						ui.Text(func() string { return theme.Statuses[label()].Label }).Style(theme.TextXS, s.FontWeight(s.Medium), s.TextColor(func() s.Color { return theme.Statuses[label()].Text }))
					case tailRunning:
						sb.second.use()
						ui.Text(func() string {
							if start := info().GetTurnStartTime(); start != nil {
								return elapsed(sb.second.now().Sub(start.AsTime()))
							}
							return ""
						}).Style(tailText)
					case tailTime:
						sb.minute.use()
						ui.Text(func() string { return Ago(time.Unix(info().GetUpdateTime().GetSeconds(), 0), sb.minute.now()) }).Style(tailText)
					}
				})
			})
		})
		ui.TooltipBase(line, func() string { return info().GetTitle() }, func(tip ui.Element) {
			tip.Style(tipBox)
			sb.sessionHint(r, status)
		})
		if r.toggle {
			ui.Row().Style(toggleBox, s.Left(float32(inset+depth*indent))).Children(func() {
				label := "展开子会话"
				turn := s.Rotate(0)
				if r.open {
					label, turn = "折叠子会话", s.Rotate(90)
				}
				ui.ButtonBase().Label(label).Style(toggleBtn, s.Dynamic(sb.hoverOnly)).OnClick(func() { sb.view.SetParentExpanded(se.Key, !r.open) }).
					Children(func() { icon.Of(icon.ChevronRight, 14).Style(turn) })
			})
		}
		ui.Row().Style(action, s.Dynamic(func() s.Attr {
			if confirming.Get() {
				return s.Of()
			}
			return actionHover
		})).Children(func() {
			ui.Show(archived, func() {
				hint(ui.Button("").Label("取回").Style(actionIcon).OnClick(func() { sb.setArchived(n.ID, se.Info.Peek(), false) }).
					Children(func() { icon.Of(icon.ArchiveRestore, 14) }), "取回")
			}, func() {
				ui.Show(confirming, func() {
					ui.OnCleanup(sb.c.After(confirmFor, func() { confirming.Set(false) }))
					ui.Button("确认归档").Style(confirmBtn).OnClick(func() { sb.setArchived(n.ID, se.Info.Peek(), true) })
				}, func() {
					hint(ui.Button("").Label("归档").Style(actionIcon).OnClick(func() {
						if sb.set.ConfirmArchive.Peek() {
							confirming.Set(true)
						} else {
							sb.setArchived(n.ID, se.Info.Peek(), true)
						}
					}).Children(func() { icon.Of(icon.Archive, 14) }), "归档")
				})
			})
		})
	})
	contextMenu(li, 208, func(m *ui.MenuParts) { sb.sessionMenu(m, n, se) })
}

// sessionHint is what a row keeps off its line: its state, place, branch,
// and where it sits in a delegation.
func (sb *side) sessionHint(r row, status *ui.Memo[theme.Status]) {
	se, n := r.session, r.node
	info := se.Info.Get
	muted := toneMuted
	ui.Text(func() string { return info().GetTitle() }).Style(s.FontWeight(s.Medium))
	ui.Show(func() bool { return status.Get() != 0 }, func() {
		ui.Text(func() string {
			st := status.Get()
			text := theme.Statuses[st].Label
			if start := info().GetTurnStartTime(); start != nil && online(n) && st == theme.Working {
				text += " " + elapsed(sb.c.Now().Sub(start.AsTime()))
			}
			return text
		}).Style(s.TextColor(func() s.Color { return theme.Statuses[status.Get()].Text }))
	})
	ui.Text(func() string { return n.Info.Get().GetTitle() + " / " + workspaceTitle(n, info().GetWorkspace()) }).Style(muted)
	ui.Text(func() string { return "分支 " + info().GetWorktreeBranch() }).Style(muted).Hidden(func() bool { return info().GetWorktreeBranch() == "" })
	parent := func() string {
		par := info().GetParent()
		if par.GetSession() == "" {
			return ""
		}
		node := par.GetNodeId()
		if node == "" {
			node = n.ID
		}
		if p := sb.m.Session(state.KeyOf(node, par.GetSession())); p != nil {
			return p.Info.Get().GetTitle()
		}
		return ""
	}
	ui.Text(func() string { return "主代理：" + parent() }).Style(muted).Hidden(func() bool { return parent() == "" })
	if k := r.kids; k.Total > 0 {
		text := fmt.Sprintf("%d 个子会话", k.Total)
		if k.Waiting > 0 {
			text += fmt.Sprintf(" · %d 个待处理", k.Waiting)
		}
		if k.Running > 0 {
			text += fmt.Sprintf(" · %d 个运行中", k.Running)
		}
		ui.Text(text).Style(muted)
	}
}

// workspaceTitle is the title of a node's workspace, its name when the node
// has it no more.
func workspaceTitle(n *state.Node, name string) string {
	for _, w := range n.Workspaces.Get() {
		if w.GetName() == name {
			return w.GetTitle()
		}
	}
	return name
}

// renameField edits title in place: Enter, or the focus leaving it, keeps
// what was typed, trimmed, and Escape keeps title; done gets the title kept.
func (sb *side) renameField(label, title string, done func(title string)) {
	draft := ui.NewSignal(title)
	ended := false
	end := func(t string) {
		if ended {
			return
		}
		ended = true
		sb.renaming.Set(nil)
		done(strings.TrimSpace(t))
	}
	field := ui.TextInput(draft).OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEnter:
			end(draft.Peek())
		case ui.KeyEscape:
			end(title)
		default:
			return false
		}
		return true
	})
	field.SetTextSelection(0, utf8.RuneCountInString(title))
	field.OnFocusLeave(func() { end(draft.Peek()) }).AutoFocus().Style(renameField).Label(label)
}

// editors are the titles of the editors "open in" starts, as the web's EDITORS.
var editors = map[settings.Editor]string{
	settings.EditorVSCode: "VS Code", settings.EditorCursor: "Cursor", settings.EditorWindsurf: "Windsurf",
	settings.EditorVSCodeInsiders: "VS Code Insiders", settings.EditorZed: "Zed",
}

// canOpenIn says the device can open an editor: any but a phone, as the
// web's useCanOpenIn.
func (sb *side) canOpenIn() bool {
	return sb.c.Size().Peek().Width >= 768 || sb.c.Preferences().Pointer != ui.PointerCoarse
}

// sessionMenu is a session's actions, the web's SessionActionItems.
func (sb *side) sessionMenu(m *ui.MenuParts, n *state.Node, se *state.Session) {
	info, key := se.Info.Peek(), se.Key
	menuItem(m, icon.Pencil, "重命名").OnClick(func() { sb.renaming.Set(se) })
	regen := "AI 重新生成标题"
	if info.GetTitleGenerating() {
		regen = "正在生成标题…"
	}
	menuItem(m, icon.Sparkles, regen).Disabled(info.GetTitleGenerating()).OnClick(func() { sb.regenerate(n.ID, info) })
	menuItem(m, icon.Columns2, "在右侧分屏打开").Disabled(sb.hooks.SplitFull(key)).OnClick(func() {
		sb.hooks.OpenBeside(key)
		if p := sb.nav.Current().Page; p != nav.Home && p != nav.Session {
			sb.nav.Go(nav.SessionOf(key))
		}
	})
	if info.GetPinned() {
		menuItem(m, icon.PinOff, "取消置顶").OnClick(func() { sb.setPinned(n.ID, info, false) })
	} else {
		menuItem(m, icon.Pin, "置顶").OnClick(func() { sb.setPinned(n.ID, info, true) })
	}
	if info.GetArchiveTime() != nil {
		menuItem(m, icon.ArchiveRestore, "取回").OnClick(func() { sb.setArchived(n.ID, info, false) })
	} else {
		menuItem(m, icon.Archive, "归档").OnClick(func() { sb.setArchived(n.ID, info, true) })
	}
	menuItem(m, icon.Copy, "复制会话 ID").OnClick(func() { sb.copyText(key.Session, "已复制会话 ID") })
	// The session's own checkout; none when its workspace was removed under it.
	root := info.GetWorktreePath()
	if root == "" {
		for _, w := range n.Workspaces.Peek() {
			if w.GetName() == info.GetWorkspace() {
				root = w.GetPath()
			}
		}
	}
	if root != "" {
		menuItem(m, icon.Folder, "复制工作目录").OnClick(func() { sb.copyText(root, "已复制工作目录") })
		if sb.canOpenIn() {
			menuItem(m, icon.CodeXml, "在 "+editors[sb.set.Editor.Peek()]+" 中打开").OnClick(func() { sb.hooks.OpenIn(n.ID, root) })
		}
	}
	if info.GetAgent() != "discussion" {
		usable := false
		for _, a := range n.Agents.Peek() {
			usable = usable || a.GetId() == info.GetAgent() && a.GetUnavailableReason() == ""
		}
		menuItem(m, icon.SquareTerminal, "在终端打开原版 CLI").Disabled(!usable).OnClick(func() {
			sb.openTerminal(n.ID, &nodev1.CreateTerminalRequest{Workspace: info.GetWorkspace(), Agent: info.GetAgent()})
		})
	}
	separator(m)
	menuItem(m, icon.Trash2, "删除会话").Style(menuDanger).OnClick(func() { sb.remove(n.ID, info) })
}

// update changes a session, and puts what the node answered in the model;
// title says what failed.
func (sb *side) update(node, title string, req *nodev1.UpdateSessionRequest, then func()) {
	var res *nodev1.UpdateSessionResponse
	sb.attempt(title, func(ctx context.Context) (err error) {
		res, err = sb.act.Node(node).Sessions.UpdateSession(ctx, req)
		return err
	}, func() {
		sb.act.PutSession(node, res.GetSession())
		if then != nil {
			then()
		}
	})
}

func (sb *side) setPinned(node string, info *nodev1.Session, pinned bool) {
	title := "无法取消置顶"
	if pinned {
		title = "无法置顶"
	}
	sb.update(node, title, &nodev1.UpdateSessionRequest{Name: info.GetName(), Pinned: proto.Bool(pinned)}, nil)
}

// setArchived archives the session or brings it back. Archiving offers to
// undo: in the footer when it is on screen, else in a toast.
func (sb *side) setArchived(node string, info *nodev1.Session, archived bool) {
	title := "无法取回"
	if archived {
		title = "无法归档"
	}
	sb.update(node, title, &nodev1.UpdateSessionRequest{Name: info.GetName(), Archived: proto.Bool(archived)}, func() {
		if !archived || sb.undo.Offer(node, info) {
			return
		}
		toast.Show(sb.c, toast.Toast{Title: "已归档「" + info.GetTitle() + "」", Tone: toast.Success, Action: "撤销",
			OnAction: func() { sb.setArchived(node, info, false) }})
	})
}

// undoArchive brings back the session archived last, while its undo is on
// offer.
func (sb *side) undoArchive() {
	if o := sb.undo.Take(); o != nil {
		sb.setArchived(o.Node, o.Session, false)
	}
}

func (sb *side) regenerate(node string, info *nodev1.Session) {
	var res *nodev1.RegenerateSessionTitleResponse
	sb.attempt("无法自动生成标题", func(ctx context.Context) (err error) {
		res, err = sb.act.Node(node).Sessions.RegenerateSessionTitle(ctx, &nodev1.RegenerateSessionTitleRequest{Name: info.GetName()})
		return err
	}, func() {
		sb.act.PutSession(node, res.GetSession())
		toast.Show(sb.c, toast.Toast{Title: "会话标题已更新", Description: res.GetSession().GetTitle(), Tone: toast.Success, Duration: copiedFor})
	})
}

// remove deletes the session once the person confirmed, when the settings
// ask to.
func (sb *side) remove(node string, info *nodev1.Session) {
	del := func(removeWorktree bool) {
		sb.attempt("无法删除会话", func(ctx context.Context) error {
			_, err := sb.act.Node(node).Sessions.DeleteSession(ctx, &nodev1.DeleteSessionRequest{Name: info.GetName(), RemoveWorktree: removeWorktree})
			return err
		}, nil)
	}
	if !sb.set.ConfirmDelete.Peek() && info.GetWorktreePath() == "" {
		del(false)
		return
	}
	what, about := "会话", "对话记录会一起删除，无法恢复。"
	if info.GetAgent() == "discussion" {
		what, about = "讨论室", "讨论室记录会被删除，参与者的子会话将保留并自动归档。"
	}
	r := toast.Request{Title: "删除" + what + "「" + info.GetTitle() + "」？", Description: about, Action: "删除", Destructive: true}
	if info.GetWorktreePath() != "" {
		r.Option = &toast.Option{Label: "同时清理 Git Worktree 目录", Description: "仅在无未提交改动时安全移除（" + cmp.Or(info.GetWorktreeBranch(), info.GetWorktreePath()) + "）"}
	}
	toast.ConfirmWithOption(sb.c, r, func(yes, removeWorktree bool) {
		if yes {
			del(removeWorktree)
		}
	})
}

// openTerminal opens a terminal and shows it.
func (sb *side) openTerminal(node string, req *nodev1.CreateTerminalRequest) {
	var res *nodev1.CreateTerminalResponse
	sb.attempt("无法打开终端", func(ctx context.Context) (err error) {
		res, err = sb.act.Node(node).Terminals.CreateTerminal(ctx, req)
		return err
	}, func() {
		sb.nav.Go(nav.Route{Page: nav.Terminal, Node: node, Terminal: strings.TrimPrefix(res.GetTerminal().GetName(), "terminals/")})
	})
}

// workspaceMenu is a workspace folder's actions.
func (sb *side) workspaceMenu(m *ui.MenuParts, n *state.Node, ws *nodev1.Workspace) {
	menuItem(m, icon.SquarePen, "在此新建会话").OnClick(func() { sb.nav.Go(nav.Route{Node: n.ID, Workspace: ws.GetName()}) })
	menuItem(m, icon.SquareTerminal, "打开终端").OnClick(func() { sb.openTerminal(n.ID, &nodev1.CreateTerminalRequest{Workspace: ws.GetName()}) })
	menuItem(m, icon.BookOpen, "项目知识").OnClick(func() { sb.hooks.Knowledge(n.ID, ws) })
	if sb.canOpenIn() {
		menuItem(m, icon.CodeXml, "在 "+editors[sb.set.Editor.Peek()]+" 中打开").OnClick(func() { sb.hooks.OpenIn(n.ID, ws.GetPath()) })
	}
	menuItem(m, icon.Copy, "复制路径").OnClick(func() { sb.copyText(ws.GetPath(), "已复制路径") })
	menuItem(m, icon.Download, "导入本机 CLI 会话…").OnClick(func() { sb.hooks.Import(n.ID, ws) })
	menuItem(m, icon.ListChecks, "项目脚本…").OnClick(func() { sb.hooks.Scripts(n.ID, ws) })
	separator(m)
	menuItem(m, icon.Trash2, "移除工作区").Style(menuDanger).OnClick(func() {
		del := func() {
			sb.attempt("无法移除工作区", func(ctx context.Context) error {
				_, err := sb.act.Node(n.ID).Workspaces.DeleteWorkspace(ctx, &nodev1.DeleteWorkspaceRequest{Name: ws.GetName()})
				return err
			}, nil)
		}
		if !sb.set.ConfirmDelete.Peek() {
			del()
			return
		}
		toast.Confirm(sb.c, toast.Request{Title: "移除工作区「" + ws.GetTitle() + "」？", Description: "只从列表里移除，目录和其中的文件不受影响。工作区里还有会话或终端时不能移除。",
			Action: "移除", Destructive: true}, func(yes bool) {
			if yes {
				del()
			}
		})
	})
}

// terminalRow is a terminal under its workspace: its shell's or agent's
// mark, its title, what it is doing, closing it, and its menu.
func (sb *side) terminalRow(r row) {
	t, n := r.term, r.node
	info := t.Info.Get
	id := strings.TrimPrefix(t.Name, "terminals/")
	active := func() bool {
		cur := sb.nav.Current()
		return cur.Page == nav.Terminal && cur.Node == n.ID && cur.Terminal == id
	}
	exited := func() bool { return info().GetState() == nodev1.TerminalState_TERMINAL_STATE_EXITED }
	mark := func() {
		if a := t.Info.Peek().GetAgent(); a != "" {
			icon.Agent(a, 16)
			return
		}
		icon.Of(icon.SquareTerminal, 16).Style(s.TextColor(func() s.Color {
			if info().GetPersistent() {
				return theme.Clay.Alpha(0.8)
			}
			return s.Palette.TextMuted
		}))
	}
	ui.Show(func() bool { return sb.editing.Is(t) }, func() {
		title := t.Info.Peek().GetTitle()
		ui.Row().Style(renameRow, s.Gap(8), s.Padding(0, 8, 0, inset)).Children(func() {
			mark()
			sb.renameField("终端名称", title, func(to string) {
				if to == "" || to == title {
					return
				}
				sb.attempt("无法重命名终端", func(ctx context.Context) error {
					_, err := sb.act.Node(n.ID).Terminals.UpdateTerminal(ctx, &nodev1.UpdateTerminalRequest{Name: t.Name, Title: to})
					return err
				}, nil)
			})
		})
	}, func() {
		li := ui.Box().Group().Style(rowGroup)
		li.Children(func() {
			ui.Row().Style(s.Dynamic(func() s.Attr {
				if active() {
					return termOn
				}
				return termOff
			})).OnClick(func() { sb.nav.Go(nav.Route{Page: nav.Terminal, Node: n.ID, Terminal: id}) }).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && active() {
					sb.renaming.Set(t)
				}
			}).Children(func() {
				mark()
				title := ui.Text(func() string { return info().GetTitle() }).Style(grow, s.Dynamic(func() s.Attr {
					if exited() {
						return s.Of(toneMuted, s.Strikethrough(true))
					}
					return s.Of()
				}))
				hint(title, func() string { return info().GetTitle() })
				ui.Row().Style(meta, s.GroupHover(s.Invisible(true))).Children(func() {
					ui.DynamicOn(func() uint8 {
						switch i := info(); {
						case exited():
							return 1
						case i.GetAttention():
							return 2
						case i.GetBusy():
							return 3
						}
						return 0
					}, func(k uint8) {
						switch k {
						case 1:
							ui.Text("已退出").Style(theme.Text2XS, toneMuted)
						case 2:
							hint(ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Palette.Warning), livePulse()).Label("终端需要关注"), func() string {
								if reason := info().GetAttentionReason(); reason != "" {
									return reason
								}
								return "终端需要关注"
							})
						case 3:
							hint(ui.Box().Style(theme.Dot, s.Background(theme.Clay), livePulse()).Label("命令执行中"), "命令执行中")
						}
					})
					if t.Info.Peek().GetAgent() != "" {
						cli := icon.Of(icon.SquareTerminal, 14).Label("原版 CLI").Style(s.TextColor(func() s.Color {
							if info().GetPersistent() {
								return theme.Clay.Alpha(0.8)
							}
							return s.Palette.TextMuted
						}))
						hint(cli, func() string {
							if info().GetPersistent() {
								return "持久化 tmux 原版 CLI"
							}
							return "原版 CLI"
						})
					}
				})
			})
			ui.Row().Style(action, actionHover).Children(func() {
				hint(ui.Button("").Label(func() string { return "关闭终端 " + info().GetTitle() }).Style(actionIcon).OnClick(func() { sb.closeTerminal(n.ID, t, active()) }).
					Children(func() { icon.Of(icon.X, 14) }), "关闭终端")
			})
		})
		contextMenu(li, 192, func(m *ui.MenuParts) {
			menuItem(m, icon.Pencil, "重命名").OnClick(func() { sb.renaming.Set(t) })
			menuItem(m, icon.PictureInPicture2, "在新窗口打开").OnClick(func() { sb.hooks.TerminalWindow(n.ID, t.Name) })
			separator(m)
			menuItem(m, icon.X, "关闭终端").Style(menuDanger).OnClick(func() { sb.closeTerminal(n.ID, t, active()) })
		})
	})
}

// livePulse is status-pulse, on what is mounted only while it shows.
func livePulse() s.Attr {
	return ui.LiveOpacity(ui.Keyframes(pulse, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))
}

// closeTerminal ends a terminal, once the person confirmed when it runs and
// the settings ask to; a terminal shown leaves for Home.
func (sb *side) closeTerminal(node string, t *state.Terminal, shown bool) {
	info := t.Info.Peek()
	kill := func() {
		sb.attempt("无法关闭终端", func(ctx context.Context) error {
			_, err := sb.act.Node(node).Terminals.KillTerminal(ctx, &nodev1.KillTerminalRequest{Name: t.Name})
			return err
		}, func() {
			if shown {
				sb.nav.Go(nav.Route{})
			}
		})
	}
	if !sb.set.ConfirmTerminalClose.Peek() || info.GetState() != nodev1.TerminalState_TERMINAL_STATE_RUNNING {
		kill()
		return
	}
	toast.Confirm(sb.c, toast.Request{Title: "关闭终端「" + info.GetTitle() + "」？", Description: "其中运行的进程会被结束。", Action: "关闭", Destructive: true}, func(yes bool) {
		if yes {
			kill()
		}
	})
}

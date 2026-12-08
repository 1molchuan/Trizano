package knowledgepane

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The project todos (TodosTab.tsx), and a todo's row, which a plan's
// detail lists too: edited in place, locked behind those it depends on,
// sent to a session, the done ones last.

// sentFor is how long the toasts of a todo sent and of todos cleared show,
// as their 2200.
const sentFor = 2200 * time.Millisecond

var (
	// A todo: items-start gap-2 border-b px-1.5 py-2, bg-accent/70 rounded
	// while hovered, at 75% once done.
	todoRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), s.Padding(8, 6), s.BorderColor(theme.Divider), s.Hover(s.Radius(theme.RadiusLG), s.Background(s.Palette.SurfaceHover.Alpha(0.7))))
	ruled     = s.BorderWidth(0, 0, 1, 0)
	todoDone  = s.Opacity(0.75)
	todoWords = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(6))
	// The box: size-[15px] rounded-[4px] bordered, filled with the primary
	// once done, faint while locked.
	box       = s.Of(s.Width(15), s.Height(15), s.NoShrink(true), s.Margin(2, 0, 0, 0), s.Padding(0), s.Radius(4), s.BorderWidth(1), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
	boxDone   = s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	boxLocked = s.Of(s.BorderColor(s.Palette.BorderStrong.Alpha(0.6)), s.Background(theme.Card), s.Opacity(0.5), s.Hover(s.Opacity(1)))
	boxOpen   = s.Of(s.BorderColor(s.Palette.BorderStrong), s.Background(theme.Card), s.Hover(s.BorderColor(s.Palette.Text)))
	todoText  = s.Of(grow, s.FontSize(12.5), s.LineHeight(1.375), s.TextColor(s.Palette.Text), s.Cursor(s.CursorText), s.BreakAll(false))
	struck    = s.Of(muted, s.Strikethrough(true))
	lockMark  = s.Of(iconButton, s.Margin(2, 0, 0, 0), s.TextColor(theme.WarningForeground))
	todoPlan  = s.Of(s.MaxWidth(112), s.NoShrink(true), one, s.Margin(1, 0, 0, 0), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.Padding(2, 6), s.FontSize(10),
		s.FixedLineHeight(14), muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))
	blockerTip = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Margin(4, 0, 0, 0), s.Radius(theme.RadiusMD), s.Background(theme.WarningSurface), s.Padding(4, 8),
		s.FontSize(10.5), s.TextColor(theme.WarningForeground))
	todoField = s.Of(theme.Field, s.Height(26), s.Width(s.Fill), s.Radius(theme.RadiusMD), s.BorderColor(s.Palette.Focus), s.Background(theme.Card), s.Padding(0, 8), s.FontSize(12.5), s.Shadow([]s.BoxShadow{}))
	fieldHint = s.Of(s.Margin(2, 0, 0, 0), s.FontSize(10), muted)
	sendMark  = s.Of(trigger, reveal)
)

// todoOf is the todo of a name as last loaded, nil once it is gone.
func (sh *shell) todoOf(name string) func() *nodev1.ProjectTodo {
	return ui.NewMemo(func() *nodev1.ProjectTodo {
		todos := sh.w.Knowledge.Get().Todos
		if i := slices.IndexFunc(todos, func(t *nodev1.ProjectTodo) bool { return t.Name == name }); i >= 0 {
			return todos[i]
		}
		return nil
	}).Get
}

func names[T interface{ GetName() string }](xs []T) []string {
	var out []string
	for _, x := range xs {
		out = append(out, x.GetName())
	}
	return out
}

func (sh *shell) todosTab() {
	items := sh.rows(func() []string { return names(knowledge.SortTodos(sh.found.Get().Todos)) })
	ui.DynamicOn(sh.readOnly.Get, func(readOnly bool) {
		ui.List(items, func(k string) string { return k }, func(k string, r ui.ListRow) {
			switch k {
			case adderRow:
				adderBar("knowledge:todo:"+sh.w.Key(), "添加项目待办…", false, sh.readOnly.Get, func(text string, done func(bool)) {
					attempt(sh.c, sh.scope, "添加待办失败", func(ctx context.Context) error {
						_, err := sh.act.Node(sh.node).Knowledge.CreateTodo(ctx, &nodev1.CreateTodoRequest{Workspace: sh.w.Name, Text: text})
						return err
					}, done)
				})
			case noneRow:
				ui.Text("没有匹配的项目待办").Style(emptyText)
			default:
				sh.todoRow(k, readOnly, true, func() bool { return r.Index() < len(items())-1 })
			}
		}).Style(grow, s.MinHeight(0), listPad)
	})
}

// move swaps a todo with the one above or below it among all.
func (sh *shell) move(name string, by int) {
	order := names(sh.todos())
	i := slices.Index(order, name)
	order[i], order[i+by] = order[i+by], order[i]
	attempt(sh.c, sh.scope, "排序待办失败", func(ctx context.Context) error {
		_, err := sh.act.Node(sh.node).Knowledge.ReorderTodos(ctx, &nodev1.ReorderTodosRequest{Workspace: sh.w.Name, Names: order})
		return err
	}, nil)
}

func (sh *shell) clearDone() {
	var res *nodev1.ClearDoneTodosResponse
	attempt(sh.c, sh.scope, "清除已完成待办失败", func(ctx context.Context) error {
		var err error
		res, err = sh.act.Node(sh.node).Knowledge.ClearDoneTodos(ctx, &nodev1.ClearDoneTodosRequest{Workspace: sh.w.Name})
		return err
	}, func(ok bool) {
		if ok && res.GetRemoved() > 0 {
			toast.Show(sh.c, toast.Toast{Title: fmt.Sprintf("已清除 %d 条已完成待办", res.GetRemoved()), Tone: toast.Success, Duration: sentFor})
		}
	})
}

// updateTodo changes a todo, saying what failed under title.
func (sh *shell) updateTodo(title string, req *nodev1.UpdateTodoRequest) {
	attempt(sh.c, sh.scope, title, func(ctx context.Context) error {
		_, err := sh.act.Node(sh.node).Knowledge.UpdateTodo(ctx, req)
		return err
	}, nil)
}

// sendCurrent sends text to the session, queued while it runs.
func (sh *shell) sendCurrent(text string) {
	se := sh.session()
	mode := nodev1.SendMode_SEND_MODE_UNSPECIFIED
	if se.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING {
		mode = nodev1.SendMode_SEND_MODE_QUEUE
	}
	attempt(sh.c, sh.scope, "发送失败", func(ctx context.Context) error {
		_, err := sh.act.Node(sh.node).Sessions.SendMessage(ctx, &nodev1.SendMessageRequest{Session: se.GetName(), Text: text, Mode: mode})
		return err
	}, func(ok bool) {
		if !ok {
			return
		}
		title := "已发送到当前会话"
		if mode == nodev1.SendMode_SEND_MODE_QUEUE {
			title = "已加入当前会话排队"
		}
		toast.Show(sh.c, toast.Toast{Title: title, Tone: toast.Success, Duration: sentFor})
	})
}

// newSession starts a session of the workspace with text, in a new
// worktree whose branch is named after title when prefix is not "", and
// then runs with it.
func (sh *shell) newSession(text, prefix, title string, then func(*nodev1.Session)) {
	sh.h.NewSession(sh.node, sh.w.Name, text, branchFor(prefix, title), func(se *nodev1.Session) {
		if se != nil {
			sh.act.PutSession(sh.node, se)
			then(se)
		}
	})
}

func (sh *shell) goTo(se *nodev1.Session) {
	sh.nav.Go(nav.SessionOf(state.KeyOf(sh.node, se.GetName())))
}

// todoRow is a todo: its box, its words or the field editing them, its
// lock and, with tagged, its plan; while the node is online its menus, a
// context menu, and its moves. ruled says a line goes under it.
func (sh *shell) todoRow(name string, readOnly, tagged bool, ruledBelow func() bool) {
	todo := sh.todoOf(name)
	done := func() bool { return todo().GetDone() }
	blockers := func() []*nodev1.ProjectTodo { return knowledge.TodoBlockers(todo(), sh.todos()) }
	locked := func() bool { return len(blockers()) > 0 }
	waits := func() string {
		var words []string
		for _, b := range blockers() {
			words = append(words, b.Text)
		}
		return "等待前置待办完成：" + strings.Join(words, "、")
	}
	editing, tip := ui.NewSignal(false), ui.NewSignal(false)
	draft := ui.NewSignal("")
	startEdit := func() {
		if !readOnly {
			draft.Set(todo().GetText())
			editing.Set(true)
		}
	}
	commit := func() {
		if !editing.Peek() {
			return
		}
		editing.Set(false)
		text := strings.TrimSpace(draft.Peek())
		if text != "" && text != todo().GetText() {
			sh.updateTodo("更新待办失败", &nodev1.UpdateTodoRequest{Name: name, Text: &text})
		}
	}
	sendNew := func(worktree bool) {
		prefix := ""
		if worktree {
			prefix = "todo"
		}
		sh.newSession(todo().GetText(), prefix, todo().GetText(), sh.goTo)
	}
	remove := func() { sh.k.ScheduleDelete(sh.node, sh.w.Name, knowledge.DeleteTodo, name, todo().GetText()) }
	doneCount := func() int {
		return len(slices.DeleteFunc(slices.Clone(sh.todos()), func(t *nodev1.ProjectTodo) bool { return !t.Done }))
	}
	at := func() int { return slices.Index(names(sh.todos()), name) }
	canUp := func() bool { return tagged && !done() && at() > 0 }
	canDown := func() bool {
		active := len(sh.todos()) - doneCount()
		return tagged && !done() && at() >= 0 && at() < active-1
	}
	sendItems := func(m menu) {
		if sh.session() != nil {
			m.item(icon.CornerDownRight, "发到当前会话", func() { sh.sendCurrent(todo().GetText()) })
		}
		m.item(icon.Plus, "发到新会话", func() { sendNew(false) })
		m.item(icon.GitBranch, "发到新 worktree 会话", func() { sendNew(true) })
	}
	clearItem := func(m menu) {
		if done() && doneCount() > 0 {
			m.separator()
			m.item(icon.Check, fmt.Sprintf("清除已完成（%d）", doneCount()), sh.clearDone)
		}
	}

	row := ui.Row().Group().Style(todoRow, s.When(ruledBelow, ruled), s.When(done, todoDone))
	row.Children(func() {
		ui.Button("").Role(ui.RoleCheckBox).Checked(done).Label(func() string {
			if done() {
				return "取消完成 " + todo().GetText()
			}
			return "完成 " + todo().GetText()
		}).Disabled(readOnly).Style(box, s.Dynamic(func() s.Attr {
			switch {
			case done():
				return boxDone
			case locked():
				return boxLocked
			}
			return boxOpen
		})).OnClick(func() {
			next := !done()
			sh.updateTodo("更新待办状态失败", &nodev1.UpdateTodoRequest{Name: name, Done: &next})
		}).Children(func() { icon.Of(icon.Check, 10).Hidden(func() bool { return !done() }) })

		ui.Column().Style(grow).Children(func() {
			ui.DynamicOn(editing.Get, func(on bool) {
				if on {
					ui.TextInput(draft).OnTextKey(func(k ui.TextKey) bool {
						switch k.Key {
						case ui.KeyEnter:
							commit()
						case ui.KeyEscape:
							editing.Set(false)
						default:
							return false
						}
						return true
					}).Label("编辑项目待办").AutoFocus().Style(todoField).OnFocusLeave(commit)
					ui.Text("Enter 保存 · Esc 或清空取消").Style(fieldHint)
					return
				}
				ui.Row().Style(todoWords).Children(func() {
					highlight(func() string { return todo().GetText() }, sh.query.Get).Style(todoText, s.When(done, struck)).Focusable().OnClick(startEdit)
					ui.Show(locked, func() {
						ui.Button("").Label("查看前置依赖").Tooltip(waits).Style(lockMark).OnClick(func() { tip.Set(!tip.Peek()) }).Children(func() { icon.Of(icon.Lock, 12) })
					})
					if tagged {
						plan := func() string { return sh.planTitle(todo().GetPlan()) }
						ui.Show(func() bool { return plan() != "" }, func() {
							ui.Text(plan).Tooltip(func() string { return "所属计划：" + plan() }).Style(todoPlan).OnClick(func() { sh.openPlan(todo().GetPlan()) })
						})
					}
				})
			})
			ui.Show(func() bool { return locked() && tip.Get() }, func() {
				ui.Row().Style(blockerTip).Children(func() {
					icon.Of(icon.Lock, 12)
					ui.Text(waits).Style(one)
				})
			})
		})

		if readOnly {
			return
		}
		ui.Row().Style(s.Gap(2), s.NoShrink(true)).Hidden(editing.Get).Children(func() {
			sendOpen := ui.NewSignal(false)
			send := ui.MenuBase(sendOpen)
			send.Trigger.Label("发送到会话").Tooltip("发送到会话").Style(sendMark, s.When(sendOpen.Get, s.Of(triggerOpen, shown))).Children(func() { icon.Of(icon.SendPlane, 12) })
			popupMenu(send, sh.c, 208, sendItems)
			open := ui.NewSignal(false)
			more := sh.menuButton("待办操作", 208, open, func(m menu) {
				m.item(icon.Pencil, "编辑", startEdit)
				m.sub(icon.SendPlane, "发到会话", 208, sendItems)
				if plans := sh.plans(); len(plans) > 0 {
					m.sub(icon.FileText, "关联计划", 208, func(sub menu) {
						link := func(plan string) {
							req := &nodev1.UpdateTodoRequest{Name: name, Plan: &plan}
							if plan != todo().GetPlan() {
								req.DependsOn = &nodev1.ProjectTodoDependencies{}
							}
							sh.updateTodo("更新关联计划失败", req)
						}
						sub.marked("不关联计划", func() bool { return todo().GetPlan() == "" }, func() { link("") })
						for _, p := range plans {
							sub.marked(p.Title, func() bool { return todo().GetPlan() == p.Name }, func() { link(p.Name) })
						}
					})
				}
				if plan := todo().GetPlan(); plan != "" {
					peers := slices.DeleteFunc(slices.Clone(sh.todos()), func(t *nodev1.ProjectTodo) bool { return t.Plan != plan || t.Name == name })
					if len(peers) > 0 {
						m.sub(icon.Link2, "前置依赖", 208, func(sub menu) {
							for _, peer := range peers {
								on := func() bool { return slices.Contains(todo().GetDependsOn(), peer.Name) }
								sub.marked(peer.Text, on, func() {
									deps := slices.DeleteFunc(slices.Clone(todo().GetDependsOn()), func(d string) bool { return d == peer.Name })
									if !on() {
										deps = append(deps, peer.Name)
									}
									sh.updateTodo("更新前置依赖失败", &nodev1.UpdateTodoRequest{Name: name, DependsOn: &nodev1.ProjectTodoDependencies{Names: deps}})
								})
							}
						})
					}
				}
				if canUp() || canDown() {
					m.separator()
					if canUp() {
						m.item(icon.ArrowUp, "上移", func() { sh.move(name, -1) })
					}
					if canDown() {
						m.item(icon.ArrowDown, "下移", func() { sh.move(name, 1) })
					}
				}
				m.separator()
				m.danger(icon.Trash2, "删除", remove)
				clearItem(m)
			})
			more.Style(reveal, s.When(open.Get, shown))
		})
		contextMenu(sh.c, row, 208, func(m menu) {
			m.item(icon.Pencil, "编辑", startEdit)
			sendItems(m)
			m.separator()
			m.danger(icon.Trash2, "删除", remove)
			clearItem(m)
		})
	})
}

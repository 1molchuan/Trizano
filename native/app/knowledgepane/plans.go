package knowledgepane

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The plans (PlansTab.tsx): rows with the progress of their "## Steps",
// whose time gives way to their actions while hovered; a plan opens as its
// Markdown first, with ways to carry it out in a new session, an editor
// that saves over the file only if it is the one read, and the plan's
// todos under it.

// savedFor is how long the toasts of a plan or a file saved show, as their
// 1800.
const savedFor = 1800 * time.Millisecond

var (
	// A plan: h-[38px] border-b px-2 gap-2, rounded bg-accent while hovered,
	// bg-selected while open.
	planRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(38), s.Gap(8), s.Padding(0, 8), s.BorderColor(theme.Divider), s.Cursor(s.CursorPointer), s.Hover(s.Radius(theme.RadiusLG), s.BorderColor(s.Transparent), s.Background(s.Palette.SurfaceHover)))
	planOpen  = s.Of(s.Radius(theme.RadiusLG), s.BorderColor(s.Transparent), s.Background(s.Palette.SurfacePressed), s.Hover(s.Background(s.Palette.SurfacePressed)))
	planTitle = s.Of(grow, one, s.FontWeight(s.Medium), s.FontSize(12.5), s.TextColor(s.Palette.Text))
	// The time, and in its place the actions while hovered: min-w-12.
	planTail = s.Of(s.MinWidth(48), s.NoShrink(true), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.End))
	planTime = s.Of(s.FontSize(11), muted, tabular, s.Opacity(1), s.GroupHover(s.Opacity(0)), s.GroupFocusWithin(s.Opacity(0)))
	planActs = s.Of(reveal, s.Position(s.Absolute), s.Right(0))
	rowPin   = s.Of(iconButton, s.Width(20), s.Height(20), s.Hover(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)))
	// The plan's name in its bar: semibold text-[13px].
	detailTitle = s.Of(grow, one, s.FontWeight(s.Semibold), s.FontSize(13), s.TextColor(s.Palette.Text))
	// The plan's todos under it: border-t px-4 py-3.
	planTodos   = s.Of(s.Padding(12, 16), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	planTodosHd = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Margin(0, 0, 8, 0), theme.TextXS)
	// The field adding a todo to the plan: rounded-lg border-input bg-card
	// ps-2.5 pe-1 py-0.5; its input h-6 text-xs.
	planAdder = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 8, 0), s.Padding(2, 4, 2, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Input),
		s.Background(theme.Card), s.FocusWithin(s.BorderColor(s.Palette.Focus)))
	noBody = s.Of(theme.TextXS, muted)
)

// planOf is the plan of a name as last loaded, nil once it is gone.
func (sh *shell) planOf(name string) func() *nodev1.Plan {
	return ui.NewMemo(func() *nodev1.Plan {
		plans := sh.w.Knowledge.Get().Plans
		if i := slices.IndexFunc(plans, func(p *nodev1.Plan) bool { return p.Name == name }); i >= 0 {
			return plans[i]
		}
		return nil
	}).Get
}

func steps(plan func() *nodev1.Plan) func() (int32, int32, bool) {
	return func() (int32, int32, bool) {
		pr := plan().GetProgress()
		return pr.GetDone(), pr.GetTotal(), pr != nil
	}
}

func (sh *shell) plansTab() {
	found := func() []string { return names(sh.found.Get().Plans) }
	cur := ui.NewMemo(func() string {
		if n := sh.selPlan.Get(); slices.Contains(found(), n) {
			return n
		}
		return ""
	})
	items := sh.rows(found)
	sh.master(cur.Get, func() {
		ui.List(items, func(k string) string { return k }, func(k string, r ui.ListRow) {
			switch k {
			case adderRow:
				adderBar("knowledge:plan:"+sh.w.Key(), "输入计划标题并创建…", false, sh.readOnly.Get, func(title string, done func(bool)) {
					var res *nodev1.CreatePlanResponse
					attempt(sh.c, sh.scope, "创建计划失败", func(ctx context.Context) error {
						var err error
						res, err = sh.act.Node(sh.node).Knowledge.CreatePlan(ctx, &nodev1.CreatePlanRequest{Workspace: sh.w.Name, Title: title})
						return err
					}, func(ok bool) {
						if ok {
							sh.selPlan.Set(res.GetPlan().GetName())
						}
						done(ok)
					})
				})
			case noneRow:
				ui.Text("没有匹配的计划").Style(emptyText)
			default:
				sh.planRow(k, cur.Get, func() bool { return r.Index() < len(items())-1 })
			}
		}).Style(grow, s.MinHeight(0), listPad)
	}, sh.planDetail, "选择一个计划查看预览或实施")
}

func (sh *shell) deletePlan(p *nodev1.Plan) {
	if sh.selPlan.Peek() == p.Name {
		sh.selPlan.Set("")
	}
	sh.k.ScheduleDelete(sh.node, sh.w.Name, knowledge.DeletePlan, p.Name, p.Title)
}

// planRow is a plan in the list: its title, its progress, whether it is
// pinned, and how long ago it changed, which gives way to its actions.
func (sh *shell) planRow(name string, cur func() string, ruledBelow func() bool) {
	plan := sh.planOf(name)
	pinned := sh.pinned(name)
	open := ui.NewSignal(false)
	ui.Row().Group().Style(planRow, s.When(ruledBelow, ruled), s.When(func() bool { return cur() == name }, planOpen)).Label(func() string { return plan().GetTitle() }).
		Focusable().OnClick(func() { sh.selPlan.Set(name) }).Children(func() {
		highlight(func() string { return plan().GetTitle() }, sh.query.Get).Style(planTitle)
		progress(steps(plan))
		icon.Of(icon.Pin, 12).Style(muted).Hidden(func() bool { return !pinned() })
		ui.Row().Style(planTail).Children(func() {
			ui.Text(func() string { return since(plan().GetUpdateTime()) }).Style(planTime, s.When(open.Get, s.Opacity(0)))
			ui.Row().Style(planActs, s.When(open.Get, shown)).Children(func() {
				ui.Show(sh.canPin, func() {
					ui.Button("").Label(func() string { return pinLabel(pinned()) }).Tooltip(func() string { return pinLabel(pinned()) }).Style(rowPin).
						OnClick(func() { sh.togglePin(name) }).Children(func() { icon.Of(icon.Pin, 12) })
				})
				sh.planMenu(plan, nil, nil, open)
			})
		})
	})
}

// planMenu is a plan's ⋯ menu (PlanMenu); text, once read, offers to copy
// it, and improve to send the plan to a new session to improve it.
func (sh *shell) planMenu(plan func() *nodev1.Plan, text func() string, improve func(), open *ui.Signal[bool]) {
	sh.menuButton("计划更多操作", 192, open, func(m menu) {
		p, readOnly := plan(), sh.readOnly.Get()
		if sh.session() != nil && !readOnly {
			ic := icon.Pin
			if sh.pinned(p.Name)() {
				ic = icon.PinOff
			}
			m.item(ic, pinLabel(sh.pinned(p.Name)()), func() { sh.togglePin(p.Name) })
		}
		if improve != nil && !readOnly {
			m.item(icon.Sparkles, "在新会话中改进", improve)
		}
		if p.Session != "" {
			m.item(icon.ArrowUpRight, "查看关联会话", func() { sh.openSession(p.Session) })
		}
		m.item(icon.Copy, "复制路径", func() { copyText(sh.c, p.Path, "已复制计划文件路径") })
		if text != nil {
			m.item(icon.Copy, "复制内容", func() { copyText(sh.c, text(), "已复制计划内容") })
		}
		if !readOnly {
			m.separator()
			m.danger(icon.Trash2, "删除", func() { sh.deletePlan(p) })
		}
	})
}

// planDetail is a plan open: its Markdown and its todos, or its editor.
func (sh *shell) planDetail(name string) {
	plan := sh.planOf(name)
	editing, loading, saving, conflict, launching := ui.NewSignal(false), ui.NewSignal(true), ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	loadError, text, saved, newTodo := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	sha := ""
	dirty := func() bool { return text.Get() != saved.Get() }
	api := sh.act.Node(sh.node).Knowledge
	load := func(silent bool) {
		if !silent {
			loading.Set(true)
		}
		var res *nodev1.ReadPlanResponse
		sh.scope.Do(func(ctx context.Context) error {
			var err error
			res, err = api.ReadPlan(ctx, &nodev1.ReadPlanRequest{Name: name})
			return err
		}, func(err error) {
			if err == nil {
				text.Set(res.GetText())
				saved.Set(res.GetText())
				sha = res.GetSha256()
				conflict.Set(false)
				loadError.Set("")
			} else if !silent {
				loadError.Set(toast.Message(err))
			}
			if !silent {
				loading.Set(false)
			}
		})
	}
	first := true
	ui.Watch(sh.pollTick.Get, func(int, int) {
		if first {
			first = false
			load(false)
		} else if !editing.Peek() && !dirty() {
			// The poll shows what agents wrote meanwhile.
			load(true)
		}
	})
	save := func(overwrite bool) {
		if sh.readOnly.Peek() || saving.Peek() {
			return
		}
		saving.Set(true)
		body := text.Peek()
		var res *nodev1.WritePlanResponse
		sh.scope.Do(func(ctx context.Context) error {
			expected := sha
			if overwrite {
				cur, err := api.ReadPlan(ctx, &nodev1.ReadPlanRequest{Name: name})
				if err != nil {
					return err
				}
				expected = cur.GetSha256()
			}
			var err error
			res, err = api.WritePlan(ctx, &nodev1.WritePlanRequest{Name: name, Text: body, ExpectedSha256: expected})
			return err
		}, func(err error) {
			saving.Set(false)
			switch {
			case err == nil:
				saved.Set(body)
				sha = res.GetSha256()
				conflict.Set(false)
				toast.Show(sh.c, toast.Toast{Title: "计划已保存", Tone: toast.Success, Duration: savedFor})
			case connect.CodeOf(err) == connect.CodeFailedPrecondition:
				conflict.Set(true)
			default:
				toast.Show(sh.c, toast.Toast{Title: "保存计划失败", Description: toast.Message(err), Tone: toast.Error})
			}
		})
	}
	launch := func(improve, worktree bool) {
		if launching.Peek() || sh.readOnly.Peek() {
			return
		}
		launching.Set(true)
		p := plan()
		prompt, prefix := knowledge.ImplementPrompt(p), ""
		if improve {
			prompt = knowledge.ImprovePrompt(p)
		}
		if worktree {
			prefix = "plan"
		}
		sh.h.NewSession(sh.node, sh.w.Name, prompt, branchFor(prefix, p.Title), func(se *nodev1.Session) {
			launching.Set(false)
			if se == nil {
				return
			}
			sh.act.PutSession(sh.node, se)
			attempt(sh.c, sh.scope, "记录计划关联会话失败", func(ctx context.Context) error {
				_, err := api.SetPlanSession(ctx, &nodev1.SetPlanSessionRequest{Name: name, Session: se.GetName()})
				return err
			}, func(bool) { sh.goTo(se) })
		})
	}

	ui.Row().Style(detailBar).Children(func() {
		ui.Show(func() bool { return !sh.wide() }, func() {
			ui.Button("").Label("返回计划列表").Style(theme.Ghost, theme.ButtonIconXS).OnClick(func() { sh.selPlan.Set("") }).Children(func() { icon.Of(icon.ArrowLeft, 14) })
		})
		ui.Text(func() string { return plan().GetTitle() }).Style(detailTitle)
		progress(steps(plan))
		ui.Show(func() bool { return !sh.readOnly.Get() && !editing.Get() }, func() {
			parts := ui.MenuBase(ui.NewSignal(false))
			parts.Trigger.Label("实施").Style(theme.Primary, theme.ButtonXS, s.NoShrink(true)).Disabled(launching.Get).Children(func() {
				ui.Text(func() string {
					if launching.Get() {
						return "启动中…"
					}
					return "实施"
				})
				icon.Of(icon.ChevronDown, 12)
			})
			popupMenu(parts, sh.c, 192, func(m menu) {
				m.item(icon.Plus, "在新会话中实施", func() { launch(false, false) })
				m.item(icon.GitBranch, "在新 worktree 中实施", func() { launch(false, true) })
			})
		})
		ui.Show(func() bool { return !sh.readOnly.Get() && editing.Get() }, func() {
			ui.Button(func() string {
				if saving.Get() {
					return "保存中…"
				}
				return "保存"
			}).Style(theme.Primary, theme.ButtonXS, s.NoShrink(true)).Disabled(func() bool { return saving.Get() || !dirty() }).OnClick(func() { save(false) })
		})
		ui.Show(func() bool { return !sh.readOnly.Get() }, func() { editToggle(editing, "计划", func() { editing.Set(!editing.Peek()) }) })
		sh.planMenu(plan, text.Peek, func() { launch(true, false) }, ui.NewSignal(false))
	})
	ui.Show(conflict.Get, func() { conflictBanner(saving.Get, func() { load(false) }, func() { save(true) }) })
	ui.DynamicOn(func() int {
		switch {
		case loading.Get():
			return 0
		case loadError.Get() != "":
			return 1
		case editing.Get():
			return 2
		}
		return 3
	}, func(shows int) {
		switch shows {
		case 0:
			ui.Column().Style(center).Children(func() { icon.Spinner(24, "加载中") })
		case 1:
			ui.Column().Style(failed).Children(func() {
				ui.Text(loadError.Get).Style(failedText)
				ui.Button("重试").Style(theme.Outline, theme.ButtonXS).OnClick(func() { load(false) })
			})
		case 2:
			ui.TextArea(text).ReadOnly(sh.readOnly.Get).OnTextKey(saveKey(func() { save(false) })).Label("编辑计划 Markdown").AutoFocus().Style(editor)
		default:
			sh.planPreview(name, text.Get, newTodo)
		}
	})
}

func branchFor(prefix, title string) string {
	if prefix == "" {
		return ""
	}
	return knowledge.WorktreeBranch(prefix, title, "")
}

// planPreview is a plan's Markdown without its title, and its todos.
func (sh *shell) planPreview(name string, text func() string, newTodo *ui.Signal[string]) {
	body := func() string { return knowledge.StripLeadingPlanTitle(text()) }
	mine := func() []*nodev1.ProjectTodo {
		return knowledge.SortTodos(slices.DeleteFunc(slices.Clone(sh.todos()), func(t *nodev1.ProjectTodo) bool { return t.Plan != name }))
	}
	add := func() {
		typed := newTodo.Peek()
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" || sh.readOnly.Peek() {
			return
		}
		attempt(sh.c, sh.scope, "添加计划待办失败", func(ctx context.Context) error {
			_, err := sh.act.Node(sh.node).Knowledge.CreateTodo(ctx, &nodev1.CreateTodoRequest{Workspace: sh.w.Name, Text: trimmed, Plan: name})
			return err
		}, func(ok bool) {
			if ok && newTodo.Peek() == typed {
				newTodo.Set("")
			}
		})
	}
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(page, s.Padding(14, 16)).Children(func() {
			ui.Show(func() bool { return strings.TrimSpace(body()) != "" }, func() {
				markdown.View(body, sh.md()).DragAxis(s.Horizontal)
			}, func() {
				ui.Text("尚无正文，点击右上角编辑按钮开始编写计划和 ## Steps。").Style(noBody)
			})
		})
		ui.Column().Style(planTodos).Children(func() {
			ui.Row().Style(planTodosHd).Children(func() {
				ui.Text("此计划下的项目待办").Style(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
				ui.Text(func() string {
					todos := mine()
					done := len(slices.DeleteFunc(slices.Clone(todos), func(t *nodev1.ProjectTodo) bool { return !t.Done }))
					return fmt.Sprintf("%d/%d", done, len(todos))
				}).Style(theme.Mono, s.FontSize(11), muted, tabular)
			})
			ui.Show(func() bool { return !sh.readOnly.Get() }, func() {
				ui.Row().Style(planAdder).Children(func() {
					ui.TextInput(newTodo).Placeholder("为此计划添加待办…").OnSubmit(add).Label("为此计划添加待办").Style(bare, grow, s.Height(24), theme.TextXS, s.TextColor(s.Palette.Text))
					ui.Button("添加").Style(theme.Ghost, theme.ButtonXS).Disabled(func() bool { return strings.TrimSpace(newTodo.Get()) == "" }).OnClick(add)
				})
			})
			ui.DynamicOn(sh.readOnly.Get, func(readOnly bool) {
				todos := func() []string { return names(mine()) }
				ui.For(todos, func(k string) string { return k }, func(k string) {
					sh.todoRow(k, readOnly, false, func() bool { t := todos(); return len(t) > 0 && t[len(t)-1] != k })
				})
			})
		})
	})
}

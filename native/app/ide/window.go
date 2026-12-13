// Package ide is the IDE window (web/src/components/ide): the app's other
// face, which "IDE ↗" in a conversation switches the whole window to, laid
// out as VS Code's and Cursor's workbench: a title bar with the menus, an
// activity bar and a primary sidebar of views (the explorer, search, what
// awaits review, source control, scripts), the editor group over the
// terminal panel, the agent's chat on the other side, and the status bar.
// Without a project it shows the welcome page.
//
// The window is assembled from what other packages make: the files pane's
// tree, tabs and open file (filespane.Part), the editor (editor), the
// terminal pane, the git status and its writes (git), and the timeline and
// the composer, which the window's shell hands over in Hooks.
package ide

import (
	"strconv"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/settingsui/sections"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/workspace"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the window asks of the shell around it.
type Hooks struct {
	// Timeline and Composer make the conversation of the agent panel: the
	// timeline and the composer of a session, as the stage makes them.
	Timeline, Composer func(key state.SessionKey)
	// Terminal makes the terminal pane of the bottom panel.
	Terminal func(p panes.Props)
	// Graph shows the flowchart of a discussion mode's trial run, in a dialog
	// of the title it is given.
	Graph func(g *nodev1.DiscussionGraph, title string)
	// Chrome is the desktop's own title bar; nil with the system's, and in a
	// browser.
	Chrome *Chrome
}

// Chrome is what a window with a title bar of its own asks of the bar: room
// at its ends for the controls the window draws, and the bar to drag the
// window by (hasCustomTitleBar, onDesktopDragMouseDown). The buttons of the
// bar are not drag regions.
type Chrome struct {
	Start, End float32
	Drag       func(bar ui.Element)
}

// window is the IDE window of a model.
type window struct {
	m     *state.App
	act   state.Actions
	c     *ui.Context
	n     *nav.Nav
	set   *settings.Settings
	ps    *layout.Panes
	lay   *layout.IDE
	files *filespane.Files
	hooks Hooks
	// rpc is the scope of the window's calls, which ends with it.
	rpc state.Scope
	// A new session can still be starting while another project is shown.
	starting map[string]*ui.Signal[bool]
	hist     *History
	// projects are the workspaces the window can open.
	projects *ui.Memo[[]project]
	// picking says the project switcher is open.
	picking *ui.Signal[bool]
	// commands are the IDE's commands of the project shown, as they are now:
	// the menus and the palette list them.
	commands func() []IdeCommand
}

var (
	// The window: min-h-0 flex-1 flex-col, the page's face.
	rootBox  = s.Of(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text))
	centered = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24), theme.TextSM, muted)
)

// View makes the window of the route: the welcome page or a project. A
// phone has no IDE window.
func View(m *state.App, act state.Actions, files *filespane.Files, hooks Hooks) {
	c := ui.Current()
	n := nav.Use()
	phone := func() bool { return c.Size().Get().Width < panes.PhoneMax }
	ui.Show(phone, func() {
		ui.Column().Style(rootBox, s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(24), s.TextAlign(s.Center), theme.TextSM).Children(func() {
			icon.Of(icon.Monitor, 24).Style(muted)
			ui.Text("IDE 窗口请在电脑上使用").Style(muted)
			ui.Button("返回首页").Style(theme.Outline, theme.ButtonSM).OnClick(func() { n.Go(nav.Route{}) })
		})
	}, func() {
		st := store.Use()
		set := settings.Use()
		w := &window{m: m, act: act, c: c, n: n, set: set, ps: panes.Use(), files: files, hooks: hooks, rpc: act.Scope(), hist: newHistory(),
			lay: layout.UseIDE(st, set.IDEAuxDefaultVisible.Peek(), set.IDEPanelDefaultVisible.Peek()), picking: ui.NewSignal(false),
			starting: make(map[string]*ui.Signal[bool])}
		w.projects = projects(m)
		windows[c] = w
		ui.OnCleanup(func() { delete(windows, c) })
		w.desktop()
	})
}

// windows are the IDE windows made, for the palette and the settings to ask
// for their commands.
var windows = map[*ui.Context]*window{}

// A session owns its checkout. Only a new chat takes one from the URL.
type target struct {
	node     *state.Node
	project  *nodev1.Workspace
	worktree string
	problem  string
}

func (w *window) target() target {
	p, ok := PlaceOf(w.n.Current())
	if !ok {
		return target{}
	}
	var t target
	for _, n := range w.m.Nodes.Get() {
		if n.ID == p.Node {
			t.node = n
			t.project = n.Directory(p.Workspace, "")
			break
		}
	}
	switch {
	case t.project == nil:
		t.problem = "找不到这个项目，可能已被移除，或它的机器还没连上"
	case p.Session == "":
		t.worktree = p.Worktree
	default:
		se := w.m.Session(p.Key())
		if se == nil || se.Info.Get().GetWorkspace() != p.Workspace {
			t.problem = "找不到这个项目中的会话"
		} else {
			t.worktree = se.Info.Get().GetWorktreePath()
		}
	}
	return t
}

func (w *window) desktop() {
	ui.Column().Style(rootBox).Children(func() {
		ui.DynamicOn(w.target, func(t target) {
			switch {
			case t.problem != "":
				w.bars(func() {
					ui.Column().Style(centered).Children(func() {
						ui.Show(func() bool { return w.m.Stream.Get() == state.Live }, func() {
							ui.Text(t.problem)
							ui.Button("打开其他项目").Style(theme.Outline, theme.ButtonSM).OnClick(func() { w.picking.Set(true) })
						}, func() { icon.Spinner(16, "正在连接") })
					})
				})
			case t.project == nil:
				w.bars(w.welcome)
			case t.worktree == "":
				w.workbench(t, t.project)
			default:
				w.openWorktree(t)
			}
		})
	})
}

func (w *window) openWorktree(t target) {
	type result struct {
		ws      *nodev1.Workspace
		problem string
	}
	resolved := ui.NewSignal(result{})
	t.node.ResolveWorktree(w.act, w.act.Scope(), t.project.GetName(), t.worktree, func(ws *nodev1.Workspace, err error) {
		if err != nil {
			message := "无法打开工作树"
			if connect.CodeOf(err) == connect.CodeUnimplemented {
				message = "节点不支持工作树编辑，请升级节点"
			}
			resolved.Set(result{problem: message + "：" + toast.Message(err)})
			return
		}
		resolved.Set(result{ws: ws})
	})
	ui.DynamicOn(resolved.Get, func(r result) {
		if r.ws != nil {
			w.workbench(t, r.ws)
			return
		}
		w.bars(func() {
			ui.Column().Style(centered).Children(func() {
				if r.problem == "" {
					icon.Spinner(16, "正在打开工作树")
					return
				}
				ui.Text(t.worktree)
				ui.Text(r.problem)
				ui.Show(func() bool { return w.n.Current().Session != "" }, func() {
					ui.Button("返回会话，只读查看工作树文件").Style(theme.Outline, theme.ButtonSM).OnClick(func() { p, _ := PlaceOf(w.n.Current()); w.n.Go(nav.SessionOf(p.Key())) })
				})
				ui.Button("打开其他项目").Style(theme.Outline, theme.ButtonSM).OnClick(func() { w.picking.Set(true) })
			})
		})
	})
}

// bars are the title bar and the status bar around a page without a project.
func (w *window) bars(body func()) {
	w.commands = w.welcomeCommands
	w.titleBar(func() { w.picker(func() string { return "打开项目…" }) }, nil, nil)
	body()
	ui.Show(w.set.IDEStatusBarVisible.Get, func() { w.statusBar(nil) })
}

// addWorkspace has the person pick a directory of a machine to add as a
// workspace, and opens it once the model has it (openCreated).
func (w *window) addWorkspace() {
	workspace.Add(w.c, func(node, name string) {
		var stop func()
		open := func() {
			stop()
			w.n.Go(Link(node, name, ""))
		}
		has := func() bool {
			for _, n := range w.m.Nodes.Peek() {
				if n.ID == node {
					for _, ws := range n.Workspaces.Peek() {
						if ws.GetName() == name {
							return true
						}
					}
				}
			}
			return false
		}
		if has() {
			w.n.Go(Link(node, name, ""))
			return
		}
		// The workspace comes with the node's event, a moment after it is made.
		stop = w.act.OnNodeEvent(func(id string, _ *nodev1.Event) {
			if id == node && has() {
				open()
			}
		})
	})
}

// welcome is Cursor's welcome page: the mark, three ways in, and the
// projects worked on last.
func (w *window) welcome() {
	const recent = 5
	all := ui.NewSignal(false)
	card := s.Of(bare, s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Width(160), s.Height(72), s.Padding(12), s.Radius(theme.RadiusLG),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Background(theme.Card.Alpha(0.6)), s.FontSize(13), s.FixedLineHeight(20), s.TextAlign(s.Start), hoverable)
	scroll := ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).DragAxis(s.Vertical)
	scroll.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.MinHeight(func() s.Length { return s.Px(scroll.Size().Get().Height) })).Children(func() {
			ui.Column().Style(s.Width(func() s.Length { return s.Px(min(510, 0.9*w.c.Size().Get().Width)) }), s.Gap(24), s.Padding(40, 0)).Children(func() {
				ui.Column().Style(s.Align(s.Start), s.Gap(4)).Children(func() {
					ui.Row().Style(row, s.Gap(10)).Children(func() {
						ui.Image(icon.Logo).Style(s.Width(36), s.Height(36))
						ui.Text("Trizano").Style(s.FontSize(30), s.FixedLineHeight(36), s.FontWeight(s.Semibold))
					})
					ui.ButtonBase().Label("设置").Style(bare, s.Margin(0, 0, 0, 48), theme.TextXS, s.TextColor(theme.InfoForeground), s.Hover(s.Underline(true))).
						OnClick(func() { w.openSettings("general") }).Children(func() { ui.Text("设置") })
				})
				ui.Row().Style(s.Gap(12), s.Align(s.Start)).Children(func() {
					for _, c := range []struct {
						ic    *ui.SVG
						label string
						run   func()
					}{
						{icon.FolderOpen, "打开项目", func() { w.picking.Set(true) }},
						{icon.FolderPlus, "打开文件夹", w.addWorkspace},
						{icon.Server, "连接机器", func() { w.n.Go(nav.Route{Page: nav.Machines}) }},
					} {
						ui.ButtonBase().Label(c.label).Style(card).OnClick(c.run).Children(func() {
							icon.Of(c.ic, 16).Style(muted)
							ui.Text(c.label)
						})
					}
				})
				ui.Show(func() bool { return len(w.projects.Get()) > 0 }, func() {
					ui.Column().Style(s.Gap(4), s.FontSize(13), s.FixedLineHeight(20)).Children(func() {
						ui.Row().Style(row, s.Justify(s.SpaceBetween), theme.TextXS, muted).Children(func() {
							ui.Text("最近的项目")
							ui.Show(func() bool { return len(w.projects.Get()) > recent }, func() {
								ui.ButtonBase().Label("查看全部").Style(bare, muted, s.Hover(s.TextColor(s.Palette.Text))).OnClick(func() { all.Set(!all.Peek()) }).Children(func() {
									ui.Text(func() string {
										if all.Get() {
											return "收起"
										}
										return "查看全部 (" + strconv.Itoa(len(w.projects.Get())) + ")"
									})
								})
							})
						})
						shown := ui.NewMemoFunc(func() []project {
							if all.Get() || len(w.projects.Get()) <= recent {
								return w.projects.Get()
							}
							return w.projects.Get()[:recent]
						}, nil)
						ui.Dynamic(func() {
							for _, p := range shown.Get() {
								ui.ButtonBase().Label(p.title()).Style(bare, s.Width(s.Fill), s.Gap(16), s.Padding(4, 8), s.Margin(0, -8), s.Radius(theme.RadiusMD), s.TextAlign(s.Start), hoverable).
									OnClick(func() { w.n.Go(p.route()) }).Children(func() {
									ui.Row().Style(s.NoShrink(true), s.Gap(4)).Children(func() {
										ui.Text(p.title())
										ui.Text("[" + p.nodeTitle() + "]").Style(muted)
									})
									ui.Text(p.ws.GetPath()).Style(pathText).TruncateStart()
								})
							}
						})
					})
				})
			})
		})
	})
}

// openSettings shows a section of the settings over the page.
func (w *window) openSettings(section string) { sections.Open(w.n, section, "") }

package terminal

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/titlebar"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	"github.com/1molchuan/trizano/native/term"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// placeFrom is the width from which the page's header shows where the
// terminal runs (sm), and ideFrom the IDE button (md).
const placeFrom, ideFrom = 640, 768

var (
	page = s.Of(s.Grow(1), s.MinHeight(0))
	// PageHeader: the top bar's height, gap-2, px-3, a line under it.
	pageHeader = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(theme.TopBar), s.NoShrink(true), s.Gap(8), s.Padding(0, 12),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	pageTitle  = s.Of(theme.TextSM, s.FontWeight(s.Medium), s.SingleLine(true), s.MinWidth(0))
	pageRename = s.Of(s.Width(160), s.Height(20), s.Padding(0, 4), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Focus.Alpha(0.5)),
		s.Background(s.Transparent), theme.TextSM, s.FontWeight(s.Medium), s.Focused(s.BorderColor(s.Palette.Focus)))
	pagePlace  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 0, 4), s.MinWidth(0), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	pageButton = s.Of(theme.Ghost, theme.ButtonIconSM, s.Hover(s.Background(s.Palette.SurfaceHover)))
	// IdeButton: h-7, px-2, gap-0.5, rounded-md, muted text-xs.
	ideButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.NoShrink(true), s.Gap(2), s.Padding(0, 8), s.Radius(theme.RadiusMD),
		theme.TextXS, s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	pageBody = s.Of(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Background))
	gone     = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16), theme.TextSM, s.TextColor(s.Palette.TextMuted))
)

// Page is a terminal's page (TerminalPage.tsx), a shell's or an agent's
// own interface: its name, which a double click renames, where it runs,
// its buttons, and the terminal attached; that it was closed once the
// hub's events tell the node no longer has it.
func Page(m *state.App, act state.Actions, node, name string, hooks Hooks) {
	found := ui.NewMemo(func() *state.Terminal {
		for _, n := range m.Nodes.Get() {
			if n.ID != node {
				continue
			}
			if i := slices.IndexFunc(n.Terminals.Get(), func(t *state.Terminal) bool { return t.Name == name }); i >= 0 {
				return n.Terminals.Get()[i]
			}
		}
		return nil
	})
	ui.Column().Style(page).Children(func() {
		ui.DynamicOn(found.Get, func(t *state.Terminal) {
			if t == nil {
				ui.Row().Style(pageHeader, titlebar.Inset(hooks.Away, titlebar.Always, 12, 12)).Children(func() {
					titlebar.Handle(nil)
					hooks.Trigger()
				})
				ui.Column().Style(gone).Children(func() {
					ui.Show(func() bool { return m.Stream.Get() == state.Live }, func() {
						ui.Text("这个终端已经关闭")
						ui.Button("返回首页").Style(theme.Outline).OnClick(func() { nav.Use().Go(nav.Route{}) })
					}, func() { icon.Spinner(16, "加载中") })
				})
				return
			}
			pageOf(m, act, node, t, hooks)
		})
	})
}

// pageOf is the page of a terminal the node has.
func pageOf(m *state.App, act state.Actions, node string, t *state.Terminal, hooks Hooks) {
	c, n, ps, set := ui.Current(), nav.Use(), panes.Use(), settings.Use()
	scope := act.Scope()
	size := c.Size()
	nodes := m.Nodes.Peek()
	nd := nodes[slices.IndexFunc(nodes, func(x *state.Node) bool { return x.ID == node })]
	info := t.Info.Get
	shells := ui.NewSignalFunc[[]*nodev1.Shell](nil, nil)
	api := ui.NewSignal[*Screen](nil).OwnedWrite()
	renaming, finding := ui.NewSignal(false), ui.NewSignal(false)
	rpc := func() *state.NodeClients { return act.Node(node) }

	scope.Post(func() {
		var got []*nodev1.Shell
		scope.Do(func(ctx context.Context) error {
			res, err := rpc().Terminals.ListShells(ctx, &nodev1.ListShellsRequest{})
			got = res.GetShells()
			return err
		}, func(err error) {
			if err != nil {
				fail(c, "无法获取 Shell 列表", err)
				return
			}
			shells.Set(got)
		})
	})
	saved := func() string {
		id := ps.TerminalShell(node)
		if slices.ContainsFunc(shells.Peek(), func(sh *nodev1.Shell) bool { return sh.GetId() == id }) {
			return id
		}
		return ""
	}
	newShell := func(shell string) {
		if shell != "" {
			ps.SetTerminalShell(node, shell)
		} else {
			shell = saved()
		}
		var made *nodev1.Terminal
		scope.Do(func(ctx context.Context) error {
			res, err := rpc().Terminals.CreateTerminal(ctx, &nodev1.CreateTerminalRequest{Workspace: info().GetWorkspace(), Shell: shell})
			made = res.GetTerminal()
			return err
		}, func(err error) {
			if err != nil {
				fail(c, "无法新建终端", err)
				return
			}
			n.Go(nav.Route{Page: nav.Terminal, Node: node, Terminal: strings.TrimPrefix(made.GetName(), "terminals/")})
		})
	}
	renamed := func(title string) {
		renaming.Set(false)
		if title == "" || title == info().GetTitle() {
			return
		}
		scope.Do(func(ctx context.Context) error {
			_, err := rpc().Terminals.UpdateTerminal(ctx, &nodev1.UpdateTerminalRequest{Name: t.Name, Title: title})
			return err
		}, func(err error) {
			if err != nil {
				fail(c, "无法重命名终端", err)
			}
		})
	}
	kill := func() {
		scope.Do(func(ctx context.Context) error {
			_, err := rpc().Terminals.KillTerminal(ctx, &nodev1.KillTerminalRequest{Name: t.Name})
			return err
		}, func(err error) {
			if err != nil {
				fail(c, "无法关闭终端", err)
				return
			}
			n.Go(nav.Route{})
		})
	}
	closeIt := func() {
		if !set.ConfirmTerminalClose.Peek() || !running(t) {
			kill()
			return
		}
		toast.Confirm(c, toast.Request{Title: "关闭终端「" + info().GetTitle() + "」？", Description: "其中运行的进程会被结束。", Action: "关闭", Destructive: true}, func(ok bool) {
			if ok {
				kill()
			}
		})
	}
	ws := func() *nodev1.Workspace {
		list := nd.Workspaces.Get()
		if i := slices.IndexFunc(list, func(w *nodev1.Workspace) bool { return w.GetName() == info().GetWorkspace() }); i >= 0 {
			return list[i]
		}
		return nil
	}
	findLabel := "在终端中查找 · " + keys.Label(keys.TerminalFindKeys())

	ui.Row().Style(pageHeader, titlebar.Inset(hooks.Away, titlebar.Always, 12, 12)).Children(func() {
		titlebar.Handle(nil)
		hooks.Trigger()
		if agent := t.Info.Peek().GetAgent(); agent != "" {
			icon.Agent(agent, 16)
		} else {
			icon.Of(icon.SquareTerminal, 16).Style(s.TextColor(s.Palette.TextMuted))
		}
		ui.Show(renaming.Get, func() {
			text := ui.NewSignal(t.Info.Peek().GetTitle())
			var field *ui.TextInputElement
			field = ui.TextInput(text).OnTextKey(func(k ui.TextKey) bool {
				switch k.Key {
				case ui.KeyEnter:
					renamed(strings.TrimSpace(text.Peek()))
				case ui.KeyEscape:
					renamed("")
				default:
					return false
				}
				return true
			})
			// Leaving the field keeps what it holds, unless Enter or Escape
			// ended the renaming first.
			field.OnFocusLeave(func() {
				if renaming.Peek() {
					renamed(strings.TrimSpace(text.Peek()))
				}
			}).OnFocus(func(in bool) {
				if in {
					field.SetTextSelection(0, len([]rune(text.Peek())))
				}
			}).Label("终端名称").Style(pageRename).AutoFocus()
		}, func() {
			ui.Text(func() string { return info().GetTitle() }).Style(pageTitle).Tooltip("双击重命名").
				OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
						renaming.Set(true)
					}
				})
		})
		ui.Text("已退出").Style(theme.TextXS, s.TextColor(s.Palette.TextMuted)).
			Hidden(func() bool { return info().GetState() != nodev1.TerminalState_TERMINAL_STATE_EXITED })
		ui.Row().Style(pagePlace).Hidden(func() bool { return size.Get().Width < placeFrom }).Children(func() {
			icon.Of(icon.Server, 12)
			ui.Text(func() string { return nd.Info.Get().GetTitle() }).Style(s.SingleLine(true))
			icon.Of(icon.Folder, 12).Style(s.Margin(0, 0, 0, 4))
			ui.Text(func() string { return ws().GetTitle() }).Style(s.SingleLine(true), s.MinWidth(0)).Tooltip(func() string { return ws().GetPath() })
		})
		ui.Spacer()
		ui.Row().Style(actionsRow).Children(func() {
			ui.Button("").Label("新建终端").Tooltip("新建终端").Style(pageButton).OnClick(func() { newShell("") }).Children(func() { icon.Of(icon.Plus, 16) })
			ui.Show(func() bool { return len(shells.Get()) > 1 }, func() {
				ui.Button("").Label("选择终端 Shell").Tooltip("选择 Shell 新建终端").Style(shellTrigger, s.TextColor(s.Palette.TextMuted)).PopoverMenuButton(func(m *ui.Menu) {
					active := saved()
					for _, sh := range shells.Peek() {
						if active == "" && sh.GetIsDefault() {
							active = sh.GetId()
						}
					}
					shellMenu(m, shells.Peek(), active, newShell)
				}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).Children(func() { icon.Of(icon.ChevronDown, 14) })
			})
		})
		ui.Button("").Label("重命名终端").Tooltip("重命名终端").Style(pageButton).OnClick(func() { renaming.Set(true) }).Children(func() { icon.Of(icon.Pencil, 16) })
		ui.Row().Style(ideButton).Label("IDE").Tooltip("在 IDE 窗口中打开这个工作区").Hidden(func() bool { return size.Get().Width < ideFrom }).
			OnClick(func() {
				n.Go(nav.Route{Page: nav.IDE, Node: node, Workspace: strings.TrimPrefix(info().GetWorkspace(), "workspaces/")})
			}).Children(func() {
			ui.Text("IDE")
			icon.Of(icon.ArrowUpRight, 14)
		})
		ui.Button("").Label("在终端中查找").Tooltip(findLabel).Style(pageButton).Disabled(func() bool { return api.Get() == nil }).
			OnClick(func() { finding.Set(true) }).Children(func() { icon.Of(icon.Search, 16) })
		ui.Button("").Label("关闭终端").Tooltip("关闭终端").Style(pageButton).OnClick(closeIt).Children(func() { icon.Of(icon.X, 16) })
	})
	ui.Show(func() bool { return finding.Get() && api.Get() != nil }, func() { findBar(api.Peek(), func() { finding.Set(false) }) })
	ui.Column().Style(pageBody).Children(func() {
		screenView(act, screenProps{
			node: node, name: t.Name,
			autoFocus: ui.NewSignal(true), focused: func() {},
			find:   func() { finding.Set(true) },
			status: func(term.Status) {}, ready: func() {},
			api: api,
			settled: func() {
				ws := t.Info.Peek().GetWorkspace()
				editor.For(m).CommandEnded(node, ws, layout.WsKey(node, ws))
			},
		})
	})
	phoneBar(api.Get)
}

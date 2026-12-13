// Package terminal is the terminals of the web client's
// web/src/components/panes/terminal and components/terminal: the terminal
// pane beside a session (Pane, the web's TerminalsPane), the page of one
// terminal (Page), and what they show: a terminal's screen, attached to the
// node through the hub (package term) and drawn by MyGo's terminal on
// desktops, xterm.js in browsers; its find bar; and a phone's keys.
package terminal

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	"github.com/1molchuan/trizano/native/term"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// fontSizes are the sizes the pane's menu offers.
var fontSizes = []int{12, 13, 14, 16}

// legacyShells are the titles of shells that terminals made before
// Terminal.shell existed carry, which read as a terminal's number.
var legacyShells = []string{"bash", "zsh", "sh", "fish", "dash", "ksh", "tcsh", "nu", "pwsh", "powershell", "cmd"}

// autoCreating are the workspaces whose first terminal is being made, so
// that a pane mounted twice makes one.
var autoCreating = map[string]bool{}

var (
	paneBody = s.Of(s.Grow(1), s.MinHeight(0))
	// The screen's place, which the connection's notice lies over.
	stack  = s.Of(s.Grow(1), s.MinHeight(0))
	notice = s.Of(s.Position(s.Absolute), s.Top(8), s.Left(8), s.Right(8), s.ZIndex(10), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
		s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover.Alpha(0.95)), s.Padding(6, 12),
		theme.TextXS, s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	noticeText = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
	actionsRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center))
	// The shell's menu trigger: h-7 w-4, text-subtle, its chevron 14.
	shellTrigger = s.Of(theme.Ghost, s.Padding(0), s.Width(16), s.Height(28), s.Radius(theme.RadiusMD), s.BorderWidth(0), s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(theme.Subtle), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	menuRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Width(s.Fill))
	menuLabel   = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
	menuDefault = s.Of(theme.Text2XS, s.TextColor(s.Palette.TextMuted))
	exited      = s.Of(s.TextColor(s.Palette.TextMuted), s.Strikethrough(true))
	renameField = s.Of(theme.Field, s.Height(28), s.Grow(1), s.MinWidth(0), s.FontSize(15))
)

// Hooks are what the terminal's views ask of the window's other views.
type Hooks struct {
	// Trigger is the sidebar's toggle while the sidebar is away, for the
	// page's header.
	Trigger func()
	// Away says the sidebar is away, which leaves the header's start to the
	// window's buttons.
	Away func() bool
	// Draft is the new-session panel. It takes focus when opened and
	// hands every file link to OpenFile since it has no files pane.
	Draft bool
	// OpenFile opens a path from the terminal at line (0 for none).
	// A session or the IDE handles relative paths in its own files pane.
	OpenFile func(p panes.Props, path string, line int)
	// PopOut shows a terminal of the node's in a window of its own, the
	// page of its id (the web's popup of /t/<node>/<id>).
	PopOut func(node, terminal string)
}

// paneState is what a pane shows of the workspace's terminals.
type paneState struct {
	p     panes.Props
	hooks Hooks
	c     *ui.Context
	ps    *layout.Panes
	set   *settings.Settings
	scope state.Scope
	node  *state.Node
	// ws is the workspace's name, and key its key in layout.Panes.
	ws, key string
	// place keeps a restarted terminal where the one it replaced was, by
	// name: the time it sorts by.
	place     *ui.Signal[map[string]int64]
	terminals *ui.Memo[[]*state.Terminal]
	current   *ui.Memo[*state.Terminal]
	shells    *ui.Signal[[]*nodev1.Shell]
	loaded    *ui.Signal[bool]
	preferred *ui.Memo[string]
	api       *ui.Signal[*Screen]
	// attachment is bumped by "重新连接", which attaches the shown terminal
	// afresh after the hub closed it for good.
	attachment *ui.Signal[int]
	// status is of the view it came from: a terminal switched to starts
	// with no notice.
	status *ui.Signal[viewStatus]
	// ready is the view whose shell can take text inserted.
	ready                               *ui.Signal[string]
	renaming, finding, starting, picked *ui.Signal[bool]
	// insertCreating is the nonce of the insert a terminal is being made
	// for, 0 for none.
	insertCreating int
}

type viewStatus struct {
	of string
	st term.Status
}

// Pane is the terminal pane (TerminalsPane.tsx): the workspace's docked
// shells in tabs, the one shown attached. A pane opened on a workspace
// without one starts one, and it takes the commands the session asks its
// terminal to run or insert.
func Pane(p panes.Props, hooks Hooks) { newPane(p, hooks).view() }

// newPane is the state of a pane being made, which loads the node's shells
// and follows the commands asked of the workspace's terminal.
func newPane(p panes.Props, hooks Hooks) *paneState {
	ps := panes.Use()
	nodes := p.M.Nodes.Peek()
	t := &paneState{
		p: p, hooks: hooks, c: ui.Current(), ps: ps, set: settings.Use(), scope: p.Act.Scope(),
		node: nodes[slices.IndexFunc(nodes, func(n *state.Node) bool { return n.ID == p.Key.Node })],
		ws:   p.Workspace.Peek().GetName(), key: p.WsKey(),
		place:  ui.NewSignalFunc(map[string]int64{}, maps.Equal),
		shells: ui.NewSignalFunc[[]*nodev1.Shell](nil, nil), loaded: ui.NewSignal(false),
		api: ui.NewSignal[*Screen](nil).OwnedWrite(), attachment: ui.NewSignal(0), status: ui.NewSignal(viewStatus{}), ready: ui.NewSignal(""),
		renaming: ui.NewSignal(false), finding: ui.NewSignal(false), starting: ui.NewSignal(false), picked: ui.NewSignal(hooks.Draft),
	}
	t.terminals = ui.NewMemoFunc(func() []*state.Terminal {
		place := t.place.Get()
		var out []*state.Terminal
		for _, tm := range t.node.Terminals.Get() {
			if v := tm.Info.Get(); v.GetDocked() && v.GetWorkspace() == t.ws && v.GetAgent() == "" {
				out = append(out, tm)
			}
		}
		at := func(tm *state.Terminal) int64 {
			if ms, ok := place[tm.Name]; ok {
				return ms
			}
			return tm.Info.Get().GetCreateTime().AsTime().UnixMilli()
		}
		slices.SortStableFunc(out, func(a, b *state.Terminal) int { return cmp.Compare(at(a), at(b)) })
		return out
	}, slices.Equal)
	t.current = ui.NewMemo(func() *state.Terminal {
		list, chosen := t.terminals.Get(), ps.Terminal(t.key)
		if i := slices.IndexFunc(list, func(tm *state.Terminal) bool { return tm.Name == chosen }); i >= 0 {
			return list[i]
		}
		if len(list) == 0 {
			return nil
		}
		return list[len(list)-1]
	})
	t.preferred = ui.NewMemo(func() string {
		saved := ps.TerminalShell(p.Key.Node)
		if saved == "" || !t.loaded.Get() || slices.ContainsFunc(t.shells.Get(), func(sh *nodev1.Shell) bool { return sh.GetId() == saved }) {
			return saved
		}
		return ""
	})

	// The node's shells, then, on a workspace without terminals, the first.
	t.scope.Post(func() {
		var got []*nodev1.Shell
		t.scope.Do(func(ctx context.Context) error {
			res, err := p.Act.Node(p.Key.Node).Terminals.ListShells(ctx, &nodev1.ListShellsRequest{})
			got = res.GetShells()
			return err
		}, func(err error) {
			if err != nil {
				fail(t.c, "无法获取 Shell 列表", err)
			}
			t.shells.Set(got)
			t.loaded.Set(true)
		})
	})
	ui.Watch(t.loaded.Get, func(loaded, _ bool) {
		if _, pending := ps.PendingCommand(t.key); !loaded || len(t.terminals.Peek()) > 0 || autoCreating[t.key] || pending {
			return
		}
		autoCreating[t.key] = true
		t.starting.Set(true)
		// Changing the workspace or closing its panel cancels the call
		// along with its completion callback.
		ui.OnCleanup(func() {
			if t.starting.Peek() {
				delete(autoCreating, t.key)
			}
		})
		t.create(nil, "", nil, func(*nodev1.Terminal) {
			delete(autoCreating, t.key)
			t.starting.Set(false)
		})
	})
	t.takeCommands()
	keys.Handle(keys.TerminalNew, func() { t.create(nil, "", nil, nil) })
	keys.Handle(keys.TerminalPrev, func() { t.cycle(-1) })
	keys.Handle(keys.TerminalNext, func() { t.cycle(1) })
	return t
}

// view makes the pane, its own tabs while it has terminals.
func (t *paneState) view() {
	ui.DynamicOn(func() bool { return len(t.terminals.Get()) > 0 }, func(any bool) {
		o := panes.FrameOptions{Actions: t.actions, Toolbar: t.toolbar}
		if any {
			o.Tabs = t.tabs
		}
		panes.Frame(t.p, layout.Terminal, o, t.body)
	})
}

// shownKey is the key of the screen shown, "" for none: a terminal
// attached afresh is another.
func (t *paneState) shownKey() string {
	cur := t.current.Get()
	if cur == nil {
		return ""
	}
	return fmt.Sprintf("%s#%d", cur.Name, t.attachment.Get())
}

// running reports whether the terminal's shell runs.
func running(tm *state.Terminal) bool {
	return tm != nil && tm.Info.Get().GetState() == nodev1.TerminalState_TERMINAL_STATE_RUNNING
}

// titleRunes is the longest a title a program set shows in a tab: about what
// a tab holds before it is cut off.
const titleRunes = 24

// labelOf is a terminal's tab, the i-th: the name it was given, else its
// number while it runs the node's default shell under that shell's name,
// which is the title its program set when follow says to show that.
func labelOf(tm *nodev1.Terminal, i int, shells []*nodev1.Shell, follow bool) string {
	number := fmt.Sprintf("终端 %d", i+1)
	label := named(tm, number, shells)
	if title := []rune(tm.GetProgramTitle()); follow && label == number && len(title) > 0 {
		if len(title) > titleRunes {
			return string(title[:titleRunes]) + "…"
		}
		return string(title)
	}
	return label
}

// named is a terminal's title, or number while it keeps its shell's name.
func named(tm *nodev1.Terminal, number string, shells []*nodev1.Shell) string {
	if tm.GetScript() != "" {
		return tm.GetTitle()
	}
	if at := slices.IndexFunc(shells, func(sh *nodev1.Shell) bool { return tm.GetShell() != "" && sh.GetId() == tm.GetShell() }); at >= 0 {
		sh := shells[at]
		def := slices.IndexFunc(shells, func(sh *nodev1.Shell) bool { return sh.GetIsDefault() })
		// A node of several shells keeps those but the default by name, as
		// "Git Bash" or "Ubuntu (WSL)".
		if tm.GetTitle() != sh.GetTitle() || len(shells) > 1 && def >= 0 && shells[def].GetId() != sh.GetId() {
			return tm.GetTitle()
		}
		return number
	}
	if tm.GetShell() != "" && tm.GetTitle() == tm.GetShell() || tm.GetShell() == "" && slices.Contains(legacyShells, tm.GetTitle()) {
		return number
	}
	return tm.GetTitle()
}

func fail(c *ui.Context, title string, err error) {
	toast.Show(c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
}

// cycle shows the terminal step places on from the one shown, round the ends.
func (t *paneState) cycle(step int) {
	list := t.terminals.Peek()
	if len(list) > 1 {
		t.show(list[(slices.Index(list, t.current.Peek())+step+len(list))%len(list)].Name)
	}
}

// show shows a terminal, which takes the keyboard.
func (t *paneState) show(name string) {
	t.ps.SetTerminal(t.key, name)
	t.picked.Set(true)
}

// create makes a docked terminal of the workspace, as one from was made
// when not nil, running command, in shell when not nil, else the shell
// chosen last; then shows it and calls then with it, or nil when it could
// not.
func (t *paneState) create(from *nodev1.Terminal, command string, shell *string, then func(*nodev1.Terminal)) {
	req := &nodev1.CreateTerminalRequest{Workspace: t.ws, Script: from.GetScript(), Command: command, Shell: t.preferred.Peek(), Docked: true}
	switch {
	case shell != nil:
		req.Shell = *shell
	case from != nil:
		req.Shell = from.GetShell()
	}
	if api := t.api.Peek(); api != nil {
		req.Size = api.Size()
	}
	var made *nodev1.Terminal
	t.scope.Do(func(ctx context.Context) error {
		res, err := t.p.Act.Node(t.p.Key.Node).Terminals.CreateTerminal(ctx, req)
		made = res.GetTerminal()
		return err
	}, func(err error) {
		if err != nil {
			fail(t.c, "无法新建终端", err)
		} else {
			t.show(made.GetName())
		}
		if then != nil {
			then(made)
		}
	})
}

// kill ends terminals, one after another, telling why one could not as
// title.
func (t *paneState) kill(list []*state.Terminal, title string, then func()) {
	if len(list) == 0 {
		then()
		return
	}
	t.scope.Do(func(ctx context.Context) error {
		_, err := t.p.Act.Node(t.p.Key.Node).Terminals.KillTerminal(ctx, &nodev1.KillTerminalRequest{Name: list[0].Name})
		return err
	}, func(err error) {
		if err != nil {
			fail(t.c, title, err)
			return
		}
		t.kill(list[1:], title, then)
	})
}

// close closes terminals, asking first when the settings say so and a
// shell of them runs.
func (t *paneState) close(list []*state.Terminal) {
	if !t.set.ConfirmTerminalClose.Peek() || !slices.ContainsFunc(list, running) {
		t.kill(list, "无法关闭终端", func() {})
		return
	}
	title := fmt.Sprintf("关闭 %d 个终端？", len(list))
	if len(list) == 1 {
		all := t.terminals.Peek()
		title = fmt.Sprintf("关闭终端「%s」？", labelOf(list[0].Info.Peek(), slices.Index(all, list[0]), t.shells.Peek(), t.set.TerminalFollowTitle.Peek()))
	}
	toast.Confirm(t.c, toast.Request{Title: title, Description: "其中运行的进程会被结束。", Action: "关闭", Destructive: true}, func(ok bool) {
		if ok {
			t.kill(list, "无法关闭终端", func() {})
		}
	})
}

// restart ends a terminal and makes another as it was in its place, under
// its title unless that was the shell's.
func (t *paneState) restart(tm *state.Terminal) {
	was := tm.Info.Peek()
	t.kill([]*state.Terminal{tm}, "无法重启终端", func() {
		t.create(was, "", nil, func(made *nodev1.Terminal) {
			if made == nil {
				return
			}
			place := maps.Clone(t.place.Peek())
			at, ok := place[tm.Name]
			if !ok {
				at = was.GetCreateTime().AsTime().UnixMilli()
			}
			place[made.GetName()] = at
			t.place.Set(place)
			if was.GetScript() == "" && was.GetTitle() != made.GetTitle() && !(was.GetShell() == "" && slices.Contains(legacyShells, was.GetTitle())) {
				t.rename(made.GetName(), was.GetTitle())
			}
		})
	})
}

// rename gives a terminal a title.
func (t *paneState) rename(name, title string) {
	t.scope.Do(func(ctx context.Context) error {
		_, err := t.p.Act.Node(t.p.Key.Node).Terminals.UpdateTerminal(ctx, &nodev1.UpdateTerminalRequest{Name: name, Title: title})
		return err
	}, func(err error) {
		if err != nil {
			fail(t.c, "无法重命名终端", err)
		}
	})
}

// openPath opens a path a line shows: the shell runs in the workspace, so
// a relative one is the workspace's; an absolute one opens wherever it
// lies.
func (t *paneState) openPath(path string, line int) {
	path = slashPath(path)
	if t.hooks.Draft || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~/") || driveRoot(path) {
		t.hooks.OpenFile(t.p, path, line)
		return
	}
	t.ps.OpenFile(t.p.Scope, t.key, strings.TrimPrefix(path, "./"), line)
}

// slashPath is a path as the node gives paths: C:\Users\me\a.go or
// c:/Users/me/a.go as C:/Users/me/a.go (lib/paths.ts).
func slashPath(path string) string {
	if len(path) < 3 || !isLetter(path[0]) || path[1] != ':' || path[2] != '/' && path[2] != '\\' {
		return path
	}
	return strings.ToUpper(path[:1]) + strings.ReplaceAll(path[1:], `\`, "/")
}

func driveRoot(path string) bool {
	return len(path) >= 3 && isLetter(path[0]) && path[1] == ':' && path[2] == '/'
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

// takeCommands runs or inserts the command a Markdown code block asks the
// workspace's terminal to take: in the shell shown, once it can, or in a
// terminal made for it.
func (t *paneState) takeCommands() {
	type ask struct {
		cmd     layout.PendingCommand
		pending bool
		cur     *state.Terminal
		running bool
		api     *Screen
		ready   bool
		loaded  bool
	}
	ui.Watch(func() ask {
		cmd, pending := t.ps.PendingCommand(t.key)
		cur, view := t.current.Get(), t.shownKey()
		api := t.api.Get()
		return ask{cmd, pending, cur, running(cur), api, api != nil && view != "" && t.ready.Get() == view, t.loaded.Get()}
	}, func(a, _ ask) {
		if !a.pending {
			return
		}
		if a.cmd.Mode == layout.CommandInsert {
			if a.running {
				if !a.ready {
					return
				}
				t.insertCreating = 0
				t.ps.ConsumeTerminalCommand(t.key)
				if reason := a.api.Insert(a.cmd.Command); reason != "" {
					toast.Show(t.c, toast.Toast{Title: "无法插入命令", Description: reason, Tone: toast.Error})
				}
				a.api.Focus()
				return
			}
			if a.loaded && !autoCreating[t.key] && t.insertCreating != a.cmd.Nonce {
				t.insertCreating = a.cmd.Nonce
				t.create(nil, "", nil, func(made *nodev1.Terminal) {
					if made == nil {
						t.insertCreating = 0
						t.ps.ConsumeTerminalCommand(t.key)
					}
				})
			}
			return
		}
		if a.running && a.api != nil {
			t.ps.ConsumeTerminalCommand(t.key)
			a.api.Send(a.cmd.Command + "\r")
			a.api.Focus()
			return
		}
		if !a.running && a.loaded && !autoCreating[t.key] {
			t.ps.ConsumeTerminalCommand(t.key)
			t.create(nil, a.cmd.Command, nil, nil)
		}
	})
}

// tabs are the terminals' tabs, or the shown one's name while it is
// renamed.
func (t *paneState) tabs() {
	ui.Show(func() bool { return t.renaming.Get() && t.current.Get() != nil }, func() {
		cur := t.current.Peek()
		rename(cur.Info.Peek().GetTitle(), func(title string) {
			t.renaming.Set(false)
			if title != "" && title != cur.Info.Peek().GetTitle() {
				t.rename(cur.Name, title)
			}
		})
	}, func() {
		panes.Tabs(func() []panes.Tab {
			shells, follow := t.shells.Get(), t.set.TerminalFollowTitle.Get()
			var out []panes.Tab
			for i, tm := range t.terminals.Get() {
				v := tm.Info.Get()
				tab := panes.Tab{ID: tm.Name, Label: labelOf(v, i, shells, follow)}
				if v.GetState() == nodev1.TerminalState_TERMINAL_STATE_EXITED {
					tab.Look = exited
				}
				out = append(out, tab)
			}
			return out
		}, func() string {
			if cur := t.current.Get(); cur != nil {
				return cur.Name
			}
			return ""
		}, "终端", t.show, func(name string) {
			all := t.terminals.Peek()
			t.close([]*state.Terminal{all[slices.IndexFunc(all, func(tm *state.Terminal) bool { return tm.Name == name })]})
		})
	})
}

// rename is a terminal's tab while it is renamed (RenameField): Enter keeps
// the name, Escape or leaving drops it.
func rename(title string, done func(title string)) {
	text := ui.NewSignal(title)
	var field *ui.TextInputElement
	field = ui.TextInput(text).OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEnter:
			done(strings.TrimSpace(text.Peek()))
		case ui.KeyEscape:
			done("")
		default:
			return false
		}
		return true
	})
	field.OnFocusLeave(func() { done("") }).OnFocus(func(in bool) {
		if in {
			field.SetTextSelection(0, len([]rune(text.Peek())))
		}
	}).Label("终端名称").Style(renameField).AutoFocus()
}

// actions are the pane's buttons: a new terminal, of a shell chosen when
// the node has several, the menu of the terminal shown, and a window of
// its own.
func (t *paneState) actions() {
	ui.Row().Style(actionsRow).Children(func() {
		label := func() string {
			if k := keys.KeysOf(keys.TerminalNew); k != "" {
				return "新终端 · " + keys.Label(k)
			}
			return "新终端"
		}
		panes.Button(icon.Plus, "").Label(label).Tooltip(label).OnClick(func() { t.create(nil, "", nil, nil) })
		ui.Show(func() bool { return len(t.shells.Get()) > 1 }, func() {
			ui.Button("").Label("选择终端 Shell").Tooltip("选择 Shell 新建终端").Style(shellTrigger).PopoverMenuButton(func(m *ui.Menu) {
				t.shellItems(m, func(id string) {
					t.ps.SetTerminalShell(t.p.Key.Node, id)
					t.create(nil, "", &id, nil)
				})
			}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).Children(func() { icon.Of(icon.ChevronDown, 14) })
		})
	})
	panes.Button(icon.Ellipsis, "更多终端操作").PopoverMenuButton(func(m *ui.Menu) {
		cur, api := t.current.Peek(), t.api.Peek()
		panes.MenuItem(m, icon.Pencil, "重命名终端", "").Disabled(cur == nil).OnClick(func() { t.renaming.Set(true) })
		panes.MenuItem(m, icon.Eraser, "清空终端", "").Disabled(api == nil).OnClick(func() { api.Clear() })
		panes.MenuItem(m, icon.RotateCcw, "重启终端", "").Disabled(cur == nil).OnClick(func() { t.restart(cur) })
		panes.MenuItem(m, icon.Search, "在终端中查找…", "").Trailing(keys.Label(keys.TerminalFindKeys())).Disabled(api == nil).OnClick(func() { t.finding.Set(true) })
		fontMenu(m, t.set)
		m.Separator()
		all := t.terminals.Peek()
		panes.MenuItem(m, icon.X, "关闭其他终端", "").Disabled(len(all) < 2).OnClick(func() {
			t.close(slices.DeleteFunc(slices.Clone(all), func(tm *state.Terminal) bool { return tm == cur }))
		})
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
	// A phone has no windows to pop a terminal out to.
	ui.Show(func() bool { return t.current.Get() != nil && !t.p.Place.Sheet }, func() {
		panes.Button(icon.PictureInPicture2, "在新窗口中打开").OnClick(func() {
			t.hooks.PopOut(t.p.Key.Node, strings.TrimPrefix(t.current.Peek().Name, "terminals/"))
		})
	})
}

// shellItems are the node's shells to start a terminal in, the one new
// terminals take checked.
func (t *paneState) shellItems(m *ui.Menu, pick func(id string)) {
	active := t.preferred.Peek()
	for _, sh := range t.shells.Peek() {
		if active == "" && sh.GetIsDefault() {
			active = sh.GetId()
		}
	}
	shellMenu(m, t.shells.Peek(), active, pick)
}

// shellMenu lists shells, active checked and the default marked.
func shellMenu(m *ui.Menu, shells []*nodev1.Shell, active string, pick func(id string)) {
	for _, sh := range shells {
		m.Item(sh.GetTitle()).Content(func(ui.MenuItemContent) {
			ui.Row().Style(menuRow).Children(func() {
				icon.Of(icon.Check, 16).Style(s.When(sh.GetId() != active, s.Opacity(0)))
				ui.Text(sh.GetTitle()).Style(menuLabel)
				if sh.GetIsDefault() {
					ui.Text("默认").Style(menuDefault)
				}
			})
		}).OnClick(func() { pick(sh.GetId()) })
	}
}

// fontMenu is the menu's sizes of the terminals' text.
func fontMenu(m *ui.Menu, set *settings.Settings) {
	m.Submenu("字号", func(sub *ui.Menu) {
		for _, size := range fontSizes {
			sub.Item(fmt.Sprint(size)).Radio(set.TerminalFontSize.Peek() == size).OnClick(func() { set.TerminalFontSize.Set(size) })
		}
	}).Content(func(ui.MenuItemContent) {
		ui.Row().Style(menuRow).Children(func() {
			icon.Of(icon.Type, 16)
			ui.Text("字号")
		})
	})
}

// toolbar is the find bar, while it is open.
func (t *paneState) toolbar() {
	ui.Show(func() bool { return t.finding.Get() && t.api.Get() != nil }, func() {
		findBar(t.api.Peek(), func() { t.finding.Set(false) })
	})
}

// body is the terminal shown, under the notice of its connection and over
// a phone's keys, or the way to make one.
func (t *paneState) body() {
	ui.Show(func() bool { return t.current.Get() != nil }, func() {
		ui.Column().Style(paneBody).Children(func() {
			ui.Column().Style(stack).Children(func() {
				ui.DynamicOn(t.shownKey, func(view string) {
					cur := t.current.Peek()
					asked := func() bool { return t.ps.View(t.p.Scope).Asked == layout.Terminal }
					screenView(t.p.Act, screenProps{
						node: t.p.Key.Node, name: cur.Name,
						autoFocus: ui.NewMemo(func() bool { return asked() || t.picked.Get() }),
						focused: func() {
							if asked() {
								t.ps.Focused(t.p.Scope)
							}
							t.picked.Set(false)
						},
						openPath: t.openPath,
						find:     func() { t.finding.Set(true) },
						status:   func(st term.Status) { t.status.Set(viewStatus{view, st}) },
						ready:    func() { t.ready.Set(view) },
						api:      t.api,
						settled: func() {
							editor.For(t.p.M).CommandEnded(t.p.Key.Node, t.p.Workspace.Peek().GetName(), t.p.WsKey())
						},
					})
				})
				connNotice(func() (term.Status, bool) {
					st := t.status.Get()
					return st.st, st.of == t.shownKey()
				}, func() { t.attachment.Set(t.attachment.Peek() + 1) })
			})
			phoneBar(t.api.Get)
		})
	}, func() {
		ui.Show(func() bool { return !t.starting.Get() }, func() {
			panes.Empty(nil, "这个工作区还没有终端。", "新建终端", func() { t.create(nil, "", nil, nil) })
		})
	})
}

// connNotice tells, over the screen, that its connection dropped and is
// coming back, or ended, with the way to attach again.
func connNotice(status func() (term.Status, bool), again func()) {
	kind := func() term.StatusKind {
		st, ok := status()
		if !ok {
			return term.Connecting
		}
		return st.Kind
	}
	ui.DynamicOn(kind, func(k term.StatusKind) {
		switch k {
		case term.Reconnecting:
			ui.Row().Style(notice).Role(ui.RoleStatus).Children(func() {
				icon.Spinner(12, "正在重新连接")
				ui.Text("连接已断开，正在重新连接…")
			})
		case term.Closed:
			ui.Row().Style(notice).Role(ui.RoleStatus).Children(func() {
				ui.Text(func() string { st, _ := status(); return "终端连接已结束：" + st.Reason }).Style(noticeText)
				ui.Button("").Label("重新连接").Style(theme.Outline, theme.ButtonXS).OnClick(again).Children(func() {
					icon.Of(icon.RefreshCw, 14)
					ui.Text("重新连接")
				})
			})
		}
	})
}

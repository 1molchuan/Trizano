// Package servicespane is the services pane (web/src/components/panes/
// services): the dev servers listening on the session's node, which its
// stream (PortService.WatchPorts) keeps current while the pane is open,
// each with a button to open it in the browser pane and one to stop it.
package servicespane

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the pane asks of packages still to come.
type Hooks struct {
	// OpenInBrowser shows a server in the session's browser pane
	// (openBrowserUrl): its address, its name for the tab, and the
	// workspace it belongs to. It calls done when the tab is open, or
	// failed to open.
	OpenInBrowser func(p panes.Props, workspace, url, title string, done func())
}

// Install registers the pane, with the hooks the shell makes.
func Install(h Hooks) {
	panes.Register(layout.Services, func(p panes.Props) { view(p, h) })
}

var (
	list = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(8))
	// The rows are rounded-lg px-2.5 py-2 gap-2, a rule between them
	// (divide-y).
	row    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Radius(theme.RadiusLG), s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.5))))
	rule   = s.Of(s.Height(1), s.NoShrink(true), s.Background(theme.Divider), s.Margin(0, 2))
	main   = s.Of(s.Grow(1), s.MinWidth(0))
	line   = s.Of(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(6))
	name   = s.Of(theme.TextSM, s.FontWeight(s.Medium), s.SingleLine(true))
	number = s.Of(theme.TextXS, theme.Mono, s.TextColor(s.Palette.TextMuted), s.NoShrink(true), s.FontFeatures("tnum"))
	// The badge is bg-primary/12 px-1.5 py-0.5 text-[10px] font-medium text-primary.
	mine   = s.Of(theme.Text3XS, s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent), s.Background(s.Palette.Accent.Alpha(0.12)), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.NoShrink(true))
	meta   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Margin(2, 0, 0, 0), theme.Text2XS, s.TextColor(s.Palette.TextMuted))
	proc   = s.Of(theme.Mono, s.SingleLine(true))
	second = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), s.SingleLine(true))
	// The buttons are size xs with a gap of 4; stop is destructive, ghost.
	buttons = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))
	open    = s.Of(theme.Outline, theme.ButtonXS, s.Disabled(s.Opacity(0.64), s.Cursor(s.CursorDefault)))
	stop    = s.Of(theme.Ghost, theme.ButtonXS, s.TextColor(s.Palette.Danger), s.Hover(s.Background(s.Palette.Danger.Alpha(0.1)), s.TextColor(s.Palette.Danger)),
		s.Disabled(s.Opacity(0.64), s.Cursor(s.CursorDefault)))
	centered = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
)

// sorted is the ports with those of the workspace first, then by number.
func sorted(ports []*nodev1.ListeningPort, workspace string) []*nodev1.ListeningPort {
	out := slices.Clone(ports)
	slices.SortFunc(out, func(a, b *nodev1.ListeningPort) int {
		if am, bm := a.GetWorkspace() == workspace, b.GetWorkspace() == workspace; am != bm {
			if am {
				return -1
			}
			return 1
		}
		return int(a.GetPort()) - int(b.GetPort())
	})
	return out
}

// secondary is the workspace's title a port is attributed to, or the last
// directory of its cwd.
func secondary(p *nodev1.ListeningPort, workspaces []*nodev1.Workspace) string {
	if i := slices.IndexFunc(workspaces, func(w *nodev1.Workspace) bool { return p.GetWorkspace() != "" && w.GetName() == p.GetWorkspace() }); i >= 0 {
		return workspaces[i].GetTitle()
	}
	cwd := strings.TrimRight(p.GetCwd(), "/")
	return cwd[strings.LastIndex(cwd, "/")+1:]
}

func key(p *nodev1.ListeningPort) string {
	return strconv.Itoa(int(p.GetPort())) + "-" + strconv.Itoa(int(p.GetPid()))
}

func view(p panes.Props, hooks Hooks) {
	rpc := p.Act.Scope()
	c := ui.Current()
	node := p.Key.Node
	ports := ui.NewSignalFunc[[]*nodev1.ListeningPort](nil, nil)
	loading, failure := ui.NewSignal(true), ui.NewSignal("")
	// busy is the button of a port that waits, "open:" or "kill:" its key.
	busy := ui.NewSignal("")
	workspace := p.Workspace.Peek().GetName()

	// A snapshot replaces the list; a port that is the same keeps its row.
	apply := func(res *nodev1.WatchPortsResponse) {
		old := ports.Peek()
		next := make([]*nodev1.ListeningPort, 0, len(res.GetPorts()))
		for _, np := range sorted(res.GetPorts(), workspace) {
			if i := slices.IndexFunc(old, func(o *nodev1.ListeningPort) bool { return proto.Equal(o, np) }); i >= 0 {
				np = old[i]
			}
			next = append(next, np)
		}
		if !slices.Equal(old, next) {
			ports.Set(next)
		}
		loading.Set(false)
		failure.Set("")
	}
	rpc.Do(func(ctx context.Context) error {
		stream, err := p.Act.Node(node).Ports.WatchPorts(ctx, &nodev1.WatchPortsRequest{})
		if err != nil {
			return err
		}
		defer stream.Close()
		for {
			res, err := stream.Receive()
			if err != nil {
				return err
			}
			rpc.Post(func() { apply(res) })
		}
	}, func(err error) {
		if err != nil && !errors.Is(err, io.EOF) {
			loading.Set(false)
			failure.Set(toast.Message(err))
		}
	})

	// what the pane shows: why it has no list, or the list.
	type shown struct {
		failure         string
		loading, nobody bool
	}
	panes.Frame(p, layout.Services, panes.FrameOptions{}, func() {
		ui.DynamicOn(func() shown { return shown{failure.Get(), loading.Get(), len(ports.Get()) == 0} }, func(sh shown) {
			switch {
			case sh.failure != "":
				panes.Empty(icon.Server, sh.failure, "", nil)
			case sh.loading:
				ui.Box().Style(centered).Children(func() { icon.Spinner(16, "加载中") })
			case sh.nobody:
				panes.Empty(icon.Server, "当前节点没有正在监听的开发服务器", "", nil)
			default:
				ui.List(ports, key, func(pt *nodev1.ListeningPort, r ui.ListRow) { serverRow(p, hooks, c, rpc, busy, workspace, pt, r) }).
					Label("开发服务器列表").Style(list)
			}
		})
	})
}

// serverRow is a server: its name, process and workspace, and the buttons
// that open and stop it.
func serverRow(p panes.Props, hooks Hooks, c *ui.Context, rpc state.Scope, busy *ui.Signal[string], workspace string, pt *nodev1.ListeningPort, r ui.ListRow) {
	node := p.M.Nodes.Peek()[slices.IndexFunc(p.M.Nodes.Peek(), func(n *state.Node) bool { return n.ID == p.Key.Node })]
	opening, killing := "open:"+key(pt), "kill:"+key(pt)
	waiting := func() bool { return busy.Get() == opening || busy.Get() == killing }
	label := ":" + strconv.Itoa(int(pt.GetPort()))
	if pt.GetName() != label {
		label = pt.GetName() + " (" + label + ")"
	}
	stopPort := func() {
		toast.Confirm(c, toast.Request{
			Title:       "停止 " + label + "？",
			Description: "将向进程 " + cmpOr(pt.GetProcess(), strconv.Itoa(int(pt.GetPid()))) + "（PID " + strconv.Itoa(int(pt.GetPid())) + "）发送停止信号。",
			Action:      "停止", Destructive: true,
		}, func(ok bool) {
			if !ok {
				return
			}
			busy.Set(killing)
			rpc.Do(func(ctx context.Context) error {
				_, err := p.Act.Node(p.Key.Node).Ports.KillPort(ctx, &nodev1.KillPortRequest{Pid: pt.GetPid()})
				return err
			}, func(err error) {
				busy.Set("")
				if err != nil {
					toast.Show(c, toast.Toast{Title: "无法停止服务", Description: toast.Message(err), Tone: toast.Error})
				}
			})
		})
	}
	openPort := func() {
		busy.Set(opening)
		ws := cmpOr(pt.GetWorkspace(), workspace)
		hooks.OpenInBrowser(p, ws, "http://127.0.0.1:"+strconv.Itoa(int(pt.GetPort()))+"/", pt.GetName(), func() { busy.Set("") })
	}
	ui.Box().Style(s.Width(s.Fill)).Children(func() {
		ui.Show(func() bool { return r.Index() > 0 }, func() { ui.Box().Style(rule) })
		ui.Row().Style(row).Children(func() {
			ui.Column().Style(main).Children(func() {
				ui.Row().Style(line).Children(func() {
					ui.Text(pt.GetName()).Style(name)
					if pt.GetName() != ":"+strconv.Itoa(int(pt.GetPort())) {
						ui.Text(":" + strconv.Itoa(int(pt.GetPort()))).Style(number)
					}
					if pt.GetWorkspace() == workspace {
						ui.Text("当前工作区").Style(mine)
					}
				})
				ui.Row().Style(meta).Children(func() {
					ui.Text(cmpOr(pt.GetProcess(), "PID "+strconv.Itoa(int(pt.GetPid())))).Style(proc)
					ui.Text(func() string { return secondary(pt, node.Workspaces.Get()) }).Style(second)
				})
			})
			ui.Row().Style(buttons).Children(func() {
				ui.Button("").Label("打开").Style(open).Disabled(waiting).OnClick(openPort).Children(func() {
					ui.Show(func() bool { return busy.Get() == opening }, func() { icon.Spinner(12, "正在打开") }, func() { icon.Of(icon.Globe, 12) })
					ui.Text("打开")
				})
				ui.Button("").Label("停止").Style(stop).Disabled(waiting).OnClick(stopPort).Children(func() {
					ui.Show(func() bool { return busy.Get() == killing }, func() { icon.Spinner(12, "正在停止") }, func() { icon.Of(icon.Square, 12) })
					ui.Text("停止")
				})
			})
		})
	})
}

// cmpOr is v, or fallback when v is empty.
func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

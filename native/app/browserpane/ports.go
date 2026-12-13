package browserpane

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Servers follows the dev servers listening on the session's node while the
// view being made lasts (useListeningPorts), as the launcher offers them:
// those of the session's workspace first, then by port (sortListeningPorts).
// Each opens in its own workspace, the session's for a server of none.
func Servers(m *state.App, act state.Actions, p panes.Props) func() []panes.Server {
	rpc := act.Scope()
	node := p.Key.Node
	workspace := p.Workspace.Peek().GetName()
	ports := ui.NewSignalFunc[[]*nodev1.ListeningPort](nil, nil)
	rpc.Do(func(ctx context.Context) error {
		stream, err := act.Node(node).Ports.WatchPorts(ctx, &nodev1.WatchPortsRequest{})
		if err != nil {
			return err
		}
		defer stream.Close()
		for {
			res, err := stream.Receive()
			if err != nil {
				return err
			}
			rpc.Post(func() { ports.Set(res.GetPorts()) })
		}
	}, func(err error) {
		if err != nil && !errors.Is(err, io.EOF) {
			m.Report(err)
		}
	})
	var n *state.Node
	for _, o := range m.Nodes.Peek() {
		if o.ID == node {
			n = o
		}
	}
	return func() []panes.Server {
		list := slices.Clone(ports.Get())
		slices.SortFunc(list, func(a, b *nodev1.ListeningPort) int {
			if am, bm := a.GetWorkspace() == workspace, b.GetWorkspace() == workspace; am != bm {
				if am {
					return -1
				}
				return 1
			}
			return int(a.GetPort()) - int(b.GetPort())
		})
		out := make([]panes.Server, len(list))
		for i, pt := range list {
			out[i] = panes.Server{Name: pt.GetName(), Port: int(pt.GetPort()), Secondary: secondary(pt, n.Workspaces.Get()),
				Workspace: cmpOr(pt.GetWorkspace(), workspace), URL: "http://127.0.0.1:" + strconv.Itoa(int(pt.GetPort())) + "/"}
		}
		return out
	}
}

// secondary is the words at a server's side: the title of the workspace it
// belongs to, else the last directory of its cwd (portSecondaryLabel).
func secondary(pt *nodev1.ListeningPort, workspaces []*nodev1.Workspace) string {
	if i := slices.IndexFunc(workspaces, func(w *nodev1.Workspace) bool { return pt.GetWorkspace() != "" && w.GetName() == pt.GetWorkspace() }); i >= 0 {
		return workspaces[i].GetTitle()
	}
	cwd := strings.TrimRight(pt.GetCwd(), "/")
	return cwd[strings.LastIndex(cwd, "/")+1:]
}

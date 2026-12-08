package workspace

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// nodeRequest is an open dialog that asks which machine to add a workspace on.
type nodeRequest struct {
	done func(node, workspace string)
}

// Add opens the dialog that adds a workspace on a machine: it asks which
// first when more than one is online, then opens Directory. done is called
// with the node's id and the workspace's resource name. With no machine
// online it says so in a toast and opens nothing. The web's
// AddWorkspaceDialog.
func Add(c *ui.Context, done func(node, workspace string)) {
	h := hosts[c]
	var online []*state.Node
	for _, n := range h.m.Nodes.Peek() {
		if n.Info.Peek().GetState() == hubv1.NodeState_NODE_STATE_ONLINE {
			online = append(online, n)
		}
	}
	switch len(online) {
	case 0:
		toast.Show(c, toast.Toast{Title: "没有在线的机器", Description: "请先在机器页面连接至少一台机器。", Tone: toast.Error})
	case 1:
		Directory(c, online[0].ID, func(workspace string) { done(online[0].ID, workspace) })
	default:
		h.node.Set(&nodeRequest{done})
	}
}

var (
	// A machine: flex w-full items-center gap-2 rounded-lg px-2.5 py-2
	// text-sm, at 45% while it is offline.
	machine = s.Of(theme.Ghost, s.Width(s.Fill), s.Height(36), s.Padding(0, 10), s.Justify(s.Start), s.Gap(8), s.Disabled(s.Opacity(0.45)))
	offline = s.Of(theme.TextXS, s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
)

// nodeDialog is the dialog of a request to choose a machine.
func nodeDialog(c *ui.Context, h *host, r *nodeRequest) {
	close := func() { h.node.Set(nil) }
	dialog.Frame(c, dialog.Options{Label: "选择机器", MaxWidth: 384, Close: close, SheetShare: 1}, func(wide func() bool) {
		dialog.Header(wide, nil, "选择机器", func() string { return "选择要添加工作区的机器。" })
		ui.ScrollView().Style(panelBox, s.Gap(4)).Children(func() {
			ui.For(h.m.Nodes, func(n *state.Node) *state.Node { return n }, func(n *state.Node) {
				online := func() bool { return n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE }
				ui.Button("").Label(func() string { return n.Info.Get().GetTitle() }).Style(machine).Disabled(func() bool { return !online() }).OnClick(func() {
					close()
					Directory(c, n.ID, func(workspace string) { r.done(n.ID, workspace) })
				}).Children(func() {
					icon.Of(icon.Server, 16).Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string { return n.Info.Get().GetTitle() }).Style(oneLine, s.Grow(1), s.TextAlign(s.Start))
					ui.Text("离线").Style(offline).Hidden(online)
				})
			})
		})
	})
}

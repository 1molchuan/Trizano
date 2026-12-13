package timeline

import (
	"cmp"
	"fmt"
	"path"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// Reassign is what the dock asks of the window to hand a quote on (改派).
type Reassign struct {
	// Show shows the session a quote was moved to the composer of: in the
	// IDE's agent panel when the dock is there, else on its page.
	Show func(state.SessionKey)
	// Side gives a quote to the side chat beside the dock's session
	// (sidechat.Take) and shows it; the IDE shows it on the Agents page.
	Side func(*annotations.Annotation)
}

// A selection belongs to its source file. A conversation excerpt belongs
// to a timeline and can only move to its own side chat.
func reassign(m *state.App, nodeID, project, from string, a *annotations.Annotation, n func() int, to Reassign) {
	mb := ui.MenuBase(ui.NewSignal(false))
	mb.Trigger.Disabled(func() bool { return composer.Sending(from) }).Style(annDrop).Label(func() string { return fmt.Sprintf("改派引用 #%d", n()) }).Tooltip("改派引用").
		Children(func() { icon.Of(icon.ArrowRightLeft, 12) })
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, 288)
		p.Style(s.MaxHeight(320))
		if to.Side != nil {
			menu.Item(mb, icon.MessageCircle, "侧栏对话").OnClick(func() {
				annotations.Remove(from, a.ID)
				to.Side(a)
			})
			menu.Separator(mb)
		}
		if a.Location == nil && !diffLine.MatchString(a.ItemID) {
			menu.Item(mb, nil, "对话里的引用只能改派到侧栏对话").Disabled(true)
			return
		}
		nodes := m.Nodes.Peek()
		node := nodes[slices.IndexFunc(nodes, func(nd *state.Node) bool { return nd.ID == nodeID })]
		root := ui.Untrack(func() string { return node.Workspace(project).GetPath() })
		list := model.WorkspaceSessions(node.Sessions.Peek(), project)
		list = slices.DeleteFunc(list, func(other *state.Session) bool { return scopeOf(other.Key) == from })
		if len(list) == 0 {
			menu.Item(mb, nil, "同一工作区没有其他会话").Disabled(true)
			return
		}
		for _, o := range list {
			info := o.Info.Peek()
			dir := cmp.Or(info.GetWorktreePath(), root)
			mb.Item().Style(menu.Row()).FocusRing(false).Label(info.GetTitle()).Tooltip("执行目录 " + dir).OnClick(func() {
				annotations.Remove(from, a.ID)
				dest := annotations.Of(scopeOf(o.Key))
				dest.Set(append(slices.Clip(dest.Peek()), a))
				to.Show(o.Key)
			}).Children(func() {
				icon.Agent(info.GetAgent(), 14)
				menu.Truncated(info.GetTitle())
				ui.Text(path.Base(dir)).Style(s.NoShrink(true), s.MaxWidth(96), oneLine, muted, theme.TextXS)
			})
		}
	}, ui.Placement{Align: s.Start})
}

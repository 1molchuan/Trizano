package timeline

import (
	"cmp"
	"fmt"
	"path"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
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

// reassign is a chip's 改派 menu: the side chat beside the session, and the
// other sessions of its node and workspace, each with the directory it runs
// in. A pick moves the quote, note and place included, to that composer and
// sends nothing; the menu closed without one leaves it where it is. A quote
// of the conversation names an item of this session's alone, so it goes to
// the side chat only.
func reassign(m *state.App, se *state.Session, a *annotations.Annotation, n func() int, to Reassign) {
	from := scopeOf(se.Key)
	mb := ui.MenuBase(ui.NewSignal(false))
	mb.Trigger.Style(annDrop).Label(func() string { return fmt.Sprintf("改派引用 #%d", n()) }).Tooltip("改派到侧栏对话或其他会话").
		Children(func() { icon.Of(icon.ArrowRightLeft, 12) })
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, 288)
		p.Style(s.MaxHeight(320))
		menu.Item(mb, icon.MessageCircle, "侧栏对话").OnClick(func() {
			annotations.Remove(from, a.ID)
			to.Side(a)
		})
		menu.Separator(mb)
		if a.Location == nil && !diffLine.MatchString(a.ItemID) {
			menu.Item(mb, nil, "对话里的引用只能改派到侧栏对话").Disabled(true)
			return
		}
		node := m.Nodes.Peek()[slices.IndexFunc(m.Nodes.Peek(), func(nd *state.Node) bool { return nd.ID == se.Key.Node })]
		ws := se.Info.Peek().GetWorkspace()
		var root string
		for _, w := range node.Workspaces.Peek() {
			if w.GetName() == ws {
				root = w.GetPath()
			}
		}
		list := others(node, se)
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

// others are the sessions of the node a quote of se's can go to: the listed
// ones of its workspace but itself, delegated children aside, the latest
// active first, as the IDE's agent panel lists them.
func others(node *state.Node, se *state.Session) []*state.Session {
	ws := se.Info.Peek().GetWorkspace()
	var infos []*nodev1.Session
	by := map[*nodev1.Session]*state.Session{}
	for _, o := range node.Sessions.Peek() {
		if i := o.Info.Peek(); o != se && model.Listed(i) && i.GetWorkspace() == ws && i.GetParent() == nil {
			infos = append(infos, i)
			by[i] = o
		}
	}
	var out []*state.Session
	for _, i := range model.SortSessions(infos, settings.SortActivity) {
		out = append(out, by[i])
	}
	return out
}

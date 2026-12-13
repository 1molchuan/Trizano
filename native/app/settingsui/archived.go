package settingsui

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// archivedRowHeight is a row's height before it is measured: a title and
// a line under it, with the row's padding.
const archivedRowHeight = 61

// ruleAbove is the line between the rows of a list in a group, as the
// group's own between its rows.
var ruleAbove = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.5)))

// archivedSession is a session archived, and its machine.
type archivedSession struct {
	n  *state.Node
	se *state.Session
}

// archived are the archived sessions of every machine, the last archived
// first, each brought back or deleted (ArchivedSettings); only the rows in
// view are made.
func archived(p *page) {
	list := ui.NewMemoFunc(func() []archivedSession {
		var out []archivedSession
		for _, n := range p.m.Nodes.Get() {
			for _, se := range n.Sessions.Get() {
				if se.Info.Get().GetArchiveTime() != nil {
					out = append(out, archivedSession{n, se})
				}
			}
		}
		slices.SortStableFunc(out, func(a, b archivedSession) int {
			return b.se.Info.Peek().GetArchiveTime().AsTime().Compare(a.se.Info.Peek().GetArchiveTime().AsTime())
		})
		return out
	}, slices.Equal)
	p.block("archived", func() string { return "归档的会话" }, "", nil, func() {
		ui.Show(func() bool { return len(list.Get()) == 0 }, func() { empty("没有归档的会话") }, func() {
			ui.List(list, func(a archivedSession) *state.Session { return a.se }, func(a archivedSession, r ui.ListRow) {
				p.archivedRow(a.n, a.se).Style(s.Dynamic(func() s.Attr {
					if r.Index() > 0 {
						return ruleAbove
					}
					return none
				}))
			}).MadeWhileShown(func(archivedSession) bool { return true }).EstimatedRowHeight(archivedRowHeight).Label("归档的会话")
		})
	})
}

// archivedRow is a session archived: its agent and title, where it is and
// when it was archived; 取回 and deleting it report their own failures, and
// the row goes once either succeeds (ArchivedRow).
func (p *page) archivedRow(n *state.Node, se *state.Session) ui.Element {
	info := se.Info.Get
	return p.line(line{
		id: "archived-" + n.ID + "-" + se.Key.Session,
		title: func() {
			ui.DynamicOn(func() string { return info().GetAgent() }, func(agent string) { icon.Agent(agent, 16) })
			ui.Text(func() string { return info().GetTitle() }).Style(oneLine)
		},
		desc: func() {
			ui.Text(func() string {
				// The workspace may have been removed while its sessions
				// stayed archived.
				where := "已移除的工作区"
				list := n.Workspaces.Get()
				if i := slices.IndexFunc(list, func(w *nodev1.Workspace) bool { return w.GetName() == info().GetWorkspace() }); i >= 0 {
					where = list[i].GetTitle()
				}
				return n.Info.Get().GetTitle() + " / " + where + " · 归档于 " + format.Clock(info().GetArchiveTime().AsTime(), p.c.Now(), p.set.TimeFormat.Get())
			})
		},
		control: func() {
			ui.Button("取回").Style(theme.Outline, p.xs()).OnClick(func() { session.SetArchived(p.c, se.Key, false) })
			ui.Button("").Label("删除会话").Tooltip("删除会话").Style(mutedIcon, p.iconXS()).OnClick(func() { session.Remove(p.c, se.Key, func() {}) }).
				Children(func() { p.xsIcon(icon.Trash2) })
		},
	})
}

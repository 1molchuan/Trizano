package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/knowledgepane"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// knowledgeHooks are what the knowledge asks of views still to come: a new
// session says so, and the hub's update is the settings' 关于.
func knowledgeHooks(c *ui.Context, n *nav.Nav) knowledgepane.Hooks {
	return knowledgepane.Hooks{
		NewSession: func(_, _, _, _ string, done func(*nodev1.Session)) {
			migrating(c)
			done(nil)
		},
		HubUpdate: func() {
			r := n.Current()
			r.Settings = "about"
			n.Go(r)
		},
	}
}

// openKnowledge shows a workspace's knowledge from its folder's menu, as the
// web's WorkspaceMenu: in the panes of the session shown when it is the
// folder's, else of the folder's first, which it goes to; for a folder
// without sessions, in a dialog.
func openKnowledge(m *state.App, n *nav.Nav, node string, ws *nodev1.Workspace) {
	shown := n.Current().Key()
	roots := folderRoots(m, n, node, ws.GetName())
	if len(roots) == 0 {
		knowledgepane.ShowDialog(node, ws)
		return
	}
	target := roots[0]
	for _, key := range roots {
		if key == shown {
			target = key
		}
	}
	panes.Use().Open(target.Node+"/sessions/"+target.Session, layout.Knowledge)
	if target != shown {
		n.Go(nav.SessionOf(target))
	}
}

// folderRoots are the sessions a workspace's folder lists at its top, in
// the sidebar's order.
func folderRoots(m *state.App, n *nav.Nav, node, workspace string) []state.SessionKey {
	set, sn := settings.Use(), seen.Use()
	body := model.Build(model.Input{
		Nodes: model.Snapshot(m.Nodes.Peek()), Sort: set.SessionSort.Peek(), Group: set.SidebarGroup.Peek(),
		HideChildren: set.HideChildSessions.Peek(), View: model.UseView().Peek(), Focused: n.Current().Key(),
		IsUnread: func(p model.Placed) bool { return sn.Unseen(p.S) }, Now: time.Now(),
	}).Body
	folders := body.Folders
	for _, mc := range body.Machines {
		folders = append(folders, mc.Folders...)
	}
	var out []state.SessionKey
	for _, f := range folders {
		if f.Node.ID == node && f.Workspace.GetName() == workspace {
			for _, r := range f.Roots {
				out = append(out, r.Placed.S.Key)
			}
		}
	}
	return out
}

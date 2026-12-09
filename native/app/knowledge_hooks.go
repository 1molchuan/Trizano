package app

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/knowledgepane"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// knowledgeHooks are what the knowledge asks of the window's other parts:
// a session of a todo or a plan starts with what the node's new sessions
// remember (createKnowledgeSession), and the hub's update is the settings'
// 关于.
func knowledgeHooks(c *ui.Context, m *state.App, act state.Actions, n *nav.Nav) knowledgepane.Hooks {
	set, scope := settings.Use(), act.Scope()
	return knowledgepane.Hooks{
		NewSession: func(node, workspace, text, branch string, done func(*nodev1.Session)) {
			nodes := m.Nodes.Peek()
			agents := nodes[slices.IndexFunc(nodes, func(n *state.Node) bool { return n.ID == node })].Agents.Peek()
			choice := settings.Resolve(set.Prefs(node).Peek(), agents)
			if choice == nil {
				toast.Show(c, toast.Toast{Title: "无法创建会话", Description: "这台机器上没有可用的智能体", Tone: toast.Error})
				done(nil)
				return
			}
			failure := "无法创建会话"
			if branch != "" {
				failure = "无法创建 worktree 会话"
			}
			var res *nodev1.CreateSessionResponse
			scope.Do(func(ctx context.Context) (err error) {
				res, err = act.Node(node).Sessions.CreateSession(ctx, &nodev1.CreateSessionRequest{
					Workspace: workspace, Agent: choice.Agent, Model: choice.Model, Mode: choice.Mode, Plan: choice.Plan, Options: choice.Options,
					Text: text, WorktreeBranch: branch,
				})
				return err
			}, func(err error) {
				if err != nil {
					toast.Show(c, toast.Toast{Title: failure, Description: toast.Message(err), Tone: toast.Error})
					done(nil)
					return
				}
				done(res.GetSession())
			})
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

// launcherKnowledge follows the knowledge of the workspace of the session the
// panes show, as the launcher's card counts it; the knowledge loads while the
// launcher lasts.
func launcherKnowledge(m *state.App, p panes.Props) func() panes.KnowledgeCounts {
	e := knowledge.For(m).Watch(p.Key.Node, p.Session.Info.Peek().GetWorkspace()).Knowledge
	return func() panes.KnowledgeCounts {
		k := e.Get()
		open := 0
		for _, t := range k.Todos {
			if !t.GetDone() {
				open++
			}
		}
		return panes.KnowledgeCounts{Loaded: k.Loaded, Notes: len(k.Notes), OpenTodos: open, Plans: len(k.Plans)}
	}
}

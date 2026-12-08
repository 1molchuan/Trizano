package ide

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
)

// Commands are the IDE's commands of the window being made, for the command
// palette: those of the project shown, or of the welcome page.
func Commands(c *ui.Context) func(nav.Route) []keys.IdeCommand {
	return func(nav.Route) []keys.IdeCommand {
		if w := windows[c]; w != nil && w.commands != nil {
			return w.commands()
		}
		return nil
	}
}

// OpenSettingsJSON opens the IDE's settings.json in the IDE (useOpenSettingsJson):
// in the project shown, else the one of the session shown, else the one worked
// in last.
func OpenSettingsJSON(c *ui.Context, m *state.App, n *nav.Nav) {
	ps := panes.Use()
	r := n.Current()
	open := func(node, workspace, session string) {
		ps.ShowFile(layout.WsKey(node, workspace), settings.IDEJSONPath, 0)
		n.Go(Link(node, workspace, session))
	}
	switch {
	case r.Page == nav.IDE && r.Workspace != "":
		ps.ShowFile(layout.WsKey(r.Node, "workspaces/"+r.Workspace), settings.IDEJSONPath, 0)
		// The settings over the page close.
		r.Settings, r.Row = "", ""
		n.Replace(r)
	case r.Page == nav.Session && m.Session(r.Key()) != nil:
		open(r.Node, m.Session(r.Key()).Info.Peek().GetWorkspace(), "sessions/"+r.Session)
	default:
		if p := projects(m).Peek(); len(p) > 0 {
			open(p[0].node.ID, p[0].ws.GetName(), "")
			return
		}
		toast.Show(c, toast.Toast{Title: "请先打开一个项目", Description: "添加至少一个工作区后，即可在 IDE 中编辑 settings.json。"})
	}
}

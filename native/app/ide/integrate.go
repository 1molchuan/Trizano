package ide

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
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
	openDocument(c, m, n, settings.IDEJSONPath, "settings.json")
}

// OpenUserSnippets opens the user's snippets in the IDE, where settings.json is.
func OpenUserSnippets(c *ui.Context, m *state.App, n *nav.Nav) {
	openDocument(c, m, n, settings.SnippetsPath, "代码片段")
}

// openDocument opens a document the device keeps in the IDE, called what by the
// message that asks for a project.
func openDocument(c *ui.Context, m *state.App, n *nav.Nav, doc, name string) {
	ps := panes.Use()
	r := n.Current()
	open := func(node, workspace, session string) {
		route := Link(node, workspace, session)
		route.File = doc
		n.Go(route)
	}
	switch {
	case r.Page == nav.IDE && r.Workspace != "":
		ws := ps.IDEWorkspace()
		if ws == "" {
			toast.Show(c, toast.Toast{Title: "请等待工作目录打开"})
			return
		}
		ps.ShowFile(layout.WsKey(r.Node, ws), doc, 0)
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
		toast.Show(c, toast.Toast{Title: "请先打开一个项目", Description: "添加至少一个工作区后，即可在 IDE 中编辑" + name + "。"})
	}
}

// EditMode opens a file of a workspace in the IDE window, at a line unless 0,
// with the mode shown in its bar (the discussion rooms' "edit this mode").
func EditMode(n *nav.Nav, node, workspace, file string, line int, mode string) {
	n.Go(LinkTo(node, workspace, file, line, mode))
}

// AuthorMode opens the IDE window with the prompt written in the new chat of
// the agent panel, its panel open, and file, "" for none, open
// (startWithAgent).
func AuthorMode(st *store.Store, n *nav.Nav, node, workspace, prompt, file string) {
	composer.UseDrafts().Update(newChatScope(layout.WsKey(node, workspace)), func(d composer.Draft) composer.Draft {
		d.Text = prompt
		return d
	})
	lay := layout.UseIDE(st, settings.Use().IDEAuxDefaultVisible.Peek(), settings.Use().IDEPanelDefaultVisible.Peek())
	lay.Aux.Set(true)
	n.Go(LinkTo(node, workspace, file, 0, ""))
}

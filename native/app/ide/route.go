package ide

import (
	"strings"

	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/state"
)

// Link is the route of the IDE window on a workspace (a workspace's resource
// name, "workspaces/…"), its agent panel showing session ("" for none) and
// the file, line and discussion mode it opens on entry (ideLink).
func Link(node, workspace, session string) nav.Route {
	return nav.Route{Page: nav.IDE, Node: node, Workspace: strings.TrimPrefix(workspace, "workspaces/"), Session: strings.TrimPrefix(session, "sessions/")}
}

// LinkTo is Link with a file to open, at a line unless 0, and a discussion
// mode to preselect in the mode bar.
func LinkTo(node, workspace, file string, line int, mode string) nav.Route {
	r := Link(node, workspace, "")
	r.File, r.Line, r.Mode = file, line, mode
	return r
}

// Place is the project the IDE window's route opens (idePlace): the node, the
// workspace's and the session's resource names, and what to open on entry.
type Place struct {
	Node, Workspace, Session, Worktree string
	File                               string
	Line                               int
	Mode                               string
}

// PlaceOf reads a route of the IDE page; ok is false for the welcome page.
func PlaceOf(r nav.Route) (p Place, ok bool) {
	if r.Workspace == "" {
		return Place{}, false
	}
	p = Place{Node: r.Node, Workspace: "workspaces/" + r.Workspace, Worktree: r.Worktree, File: r.File, Line: r.Line, Mode: r.Mode}
	if r.Session != "" {
		p.Session = "sessions/" + r.Session
	}
	return p, true
}

// Key is the session the agent panel shows, the zero key for none.
func (p Place) Key() state.SessionKey {
	if p.Session == "" {
		return state.SessionKey{}
	}
	return state.KeyOf(p.Node, p.Session)
}

// lastAgents is the page of the Agents window the IDE window was entered
// from, for this run only.
var lastAgents *nav.Route

// Remember keeps r as the page the IDE window leads back to, unless it is an
// IDE route (rememberAgentsPage).
func Remember(r nav.Route) {
	if r.Page != nav.IDE {
		lastAgents = &r
	}
}

// AgentsTarget is where "Agents 窗口" leads: the conversation the agent
// panel shows, else the page the IDE window was entered from, else home.
func AgentsTarget(p *Place) nav.Route {
	switch {
	case p != nil && p.Session != "":
		return nav.SessionOf(p.Key())
	case lastAgents != nil:
		return *lastAgents
	}
	return nav.Route{}
}

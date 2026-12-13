// Package nav is the window's pages and its history: the routes of the web
// client's web/src/main.tsx as values, and a ui.Router keeping where the
// window is, which a browser shows in the address bar as /native/#/s/<node>/<session>.
//
// Routes of the web page and their values here:
//
//	/?node=&workspace=&worktree=&kind=discussion&mode=   Route{Page: Home, Node, Workspace, Worktree, Kind, Mode}
//	/s/$node/$session                                    Route{Page: Session, Node, Session}
//	/t/$node/$terminal                                   Route{Page: Terminal, Node, Terminal}
//	/ide                                                 Route{Page: IDE}
//	/ide/$node/$workspace?session=&worktree=&file=&line=&mode=     Route{Page: IDE, Node, Workspace, Session, Worktree, File, Line, Mode}
//	/usage, /machines                                    Route{Page: Usage}, Route{Page: Machines}
//	/settings, /settings/$section                        Route{Page: Home, Settings: "general" or the section}
//	?settings= on any of them                            Route.Settings
//	#row with settings shown, as ?row=                   Route.Row
//	anything else                                        Route{Page: NotFound, Path}
//
// The router's pages do not hold the views: the whole window is one layout
// page around pages of nothing, so what the window shows stays as the route
// changes, as the web's pathless layout keeps SplitStage across / and
// /s/$node/$session, and views follow Current instead.
package nav

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/state"
)

// Page is which page a route shows.
type Page uint8

const (
	Home Page = iota
	Session
	Terminal
	IDE
	Usage
	Machines
	NotFound
)

// Route is a place in the window. The zero Route is Home with nothing chosen.
type Route struct {
	Page Page
	// Node is the node of a session, a terminal or an IDE project; on Home,
	// the node a new session starts on.
	Node string
	// Session is a session's id: the session page's, or the one the IDE's
	// agent panel shows.
	Session  string
	Terminal string
	// Workspace is the workspace's id on the IDE page, and its resource
	// name ("workspaces/…") on Home, as the web's links write them.
	Workspace string
	// Worktree, Kind ("discussion") and Mode are what Home starts a new
	// session with; Worktree and Mode also apply to a new IDE chat.
	Worktree, Kind, Mode string
	// File and Line are what the IDE opens; Line is 1-based, 0 for none.
	File string
	Line int
	// Settings is the section of the settings shown over the page, "" for none.
	Settings string
	// Row is the row of the settings section to bring into view, "" for
	// none. The web writes it as the URL's fragment, which MyGo's router
	// does not keep, so it is the query's row here.
	Row string
	// Path is what a NotFound route was asked for, whole.
	Path string
}

// SessionOf is the route of a session's page.
func SessionOf(key state.SessionKey) Route {
	return Route{Page: Session, Node: key.Node, Session: key.Session}
}

// Key is the session a session page shows, the zero key on other pages.
func (r Route) Key() state.SessionKey {
	if r.Page != Session {
		return state.SessionKey{}
	}
	return state.SessionKey{Node: r.Node, Session: r.Session}
}

// Parse reads a route from its path and query, as "/s/mac-mini/s1" or
// "/?node=vps&workspace=workspaces%2Fsite", for deep links and notifications.
// What no route takes is NotFound, and /settings goes to the settings over
// Home, as the web's redirects.
func Parse(s string) Route {
	u, err := url.Parse(s)
	if err != nil {
		return Route{Page: NotFound, Path: s}
	}
	var parts []string
	if p := strings.Trim(u.EscapedPath(), "/"); p != "" {
		parts = strings.Split(p, "/")
	}
	for i, p := range parts {
		if parts[i], err = url.PathUnescape(p); err != nil {
			return Route{Page: NotFound, Path: s}
		}
	}
	q := u.Query()
	r := Route{Settings: q.Get("settings"), Row: q.Get("row")}
	switch {
	case len(parts) == 0:
		r.Node, r.Workspace, r.Worktree, r.Mode = q.Get("node"), q.Get("workspace"), q.Get("worktree"), q.Get("mode")
		if q.Get("kind") == "discussion" {
			r.Kind = "discussion"
		}
	case len(parts) == 3 && parts[0] == "s":
		r.Page, r.Node, r.Session = Session, parts[1], parts[2]
	case len(parts) == 3 && parts[0] == "t":
		r.Page, r.Node, r.Terminal = Terminal, parts[1], parts[2]
	case len(parts) == 1 && parts[0] == "ide":
		r.Page = IDE
	case len(parts) == 3 && parts[0] == "ide":
		r.Page, r.Node, r.Workspace = IDE, parts[1], parts[2]
		r.Worktree = q.Get("worktree")
		r.Session, r.File, r.Mode = q.Get("session"), q.Get("file"), q.Get("mode")
		if n, err := strconv.Atoi(q.Get("line")); err == nil && n > 0 {
			r.Line = n
		}
	case len(parts) == 1 && parts[0] == "usage":
		r.Page = Usage
	case len(parts) == 1 && parts[0] == "machines":
		r.Page = Machines
	case len(parts) == 1 && parts[0] == "settings":
		return Route{Settings: "general"}
	case len(parts) == 2 && parts[0] == "settings":
		return Route{Settings: parts[1]}
	default:
		return Route{Page: NotFound, Path: s}
	}
	return r
}

// String writes the route as Parse reads it, the query's keys sorted.
func (r Route) String() string {
	q := url.Values{}
	put := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	var p string
	switch r.Page {
	case Home:
		p = "/"
		put("node", r.Node)
		put("workspace", r.Workspace)
		put("worktree", r.Worktree)
		put("kind", r.Kind)
		put("mode", r.Mode)
	case Session:
		p = "/s/" + url.PathEscape(r.Node) + "/" + url.PathEscape(r.Session)
	case Terminal:
		p = "/t/" + url.PathEscape(r.Node) + "/" + url.PathEscape(r.Terminal)
	case IDE:
		p = "/ide"
		if r.Node != "" {
			p += "/" + url.PathEscape(r.Node) + "/" + url.PathEscape(r.Workspace)
			put("session", r.Session)
			put("worktree", r.Worktree)
			put("file", r.File)
			if r.Line > 0 {
				put("line", strconv.Itoa(r.Line))
			}
			put("mode", r.Mode)
		}
	case Usage:
		p = "/usage"
	case Machines:
		p = "/machines"
	case NotFound:
		return r.Path
	}
	put("settings", r.Settings)
	put("row", r.Row)
	if len(q) == 0 {
		return p
	}
	return p + "?" + q.Encode()
}

// Nav is a window's history. Its methods may be called at any time, in
// bindings too.
type Nav struct{ r *ui.Router }

// routers are the windows' histories, by their contexts. A window's lasts
// as long as the window, through signing out and in again, so that it
// comes back where it was.
var routers = map[*ui.Context]*Nav{}

// Use returns the history of the window whose view is made or whose
// handler runs.
func Use() *Nav {
	c := ui.Current()
	n, ok := routers[c]
	if !ok {
		n = &Nav{ui.NewRouter("/")}
		// The web's pages come at once.
		n.r.Transition = ui.PageNone
		routers[c] = n
		screen.OnClose(c, func() { delete(routers, c) })
	}
	return n
}

// View shows the window's pages with content, made once, which follows
// Current. A route written otherwise than String writes it, as the
// browser's address bar may, is replaced by the way String writes it, so
// that /settings/general goes to the settings over Home.
func (n *Nav) View(content func()) ui.Element {
	ui.Watch(n.r.Location, func(loc, _ string) {
		if to := Parse(loc); to.Page != NotFound && to.String() != loc {
			n.r.Replace(to.String())
		}
	})
	return n.r.View(func(page *ui.Route) {
		// One layout for every path: its {rest...} keeps none of the path,
		// so every entry of the history shares its page.
		page.Match("/{rest...}")
		content()
		page.View(func(*ui.Route) {}).Hidden(true)
	})
}

// Current is the route the window shows. Read in a binding, it follows it.
func (n *Nav) Current() Route { return Parse(n.r.Location()) }

// Go shows route after the one shown, in a new entry of the history.
func (n *Nav) Go(to Route) { n.r.Push(to.String()) }

// Replace shows route in place of the one shown, which Back then skips.
func (n *Nav) Replace(to Route) { n.r.Replace(to.String()) }

// Back shows the route before, Forward the one Back left.
func (n *Nav) Back()    { n.r.Back() }
func (n *Nav) Forward() { n.r.Forward() }

// CanGoBack reports whether there is a route to go back to; read in a
// binding, it follows the history.
func (n *Nav) CanGoBack() bool { return n.r.CanGoBack() }

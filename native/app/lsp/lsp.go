// Package lsp is the window's side of the nodes' language services
// (LanguageService). The node runs the language servers and alone speaks
// LSP; the window holds a lease of each workspace the IDE shows, opens in it
// the files its editors hold, sends their text as it changes, and asks typed
// questions: what is wrong (diagnostics), what a word is (hover), where it is
// defined, how it goes on (completions). The desktop and the browser run the
// same code.
//
// A workspace's session (Space) lives as long as the window: the IDE takes
// its lease while it shows the workspace (Watch), and as the lease ends (the
// IDE left, the node went, the setting was turned off) the documents wait,
// to be opened again, with their whole text, under the next one. A node too
// old to have the service answers Unimplemented: the workspace then has no
// language service, which nothing shows and nothing asks again.
//
// Versions: the node numbers a document's texts; a document remembers which
// version of its buffer each of the node's versions was (Doc.Snapshot), so
// that diagnostics of a text the buffer has since moved on from are placed
// where they were and moved with the edits since (Doc.Place).
package lsp

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// Client is the language sessions of a window, by workspace.
type Client struct {
	m      *state.App
	act    state.Actions
	c      *ui.Context
	set    *settings.Settings
	spaces map[string]*Space
}

var (
	clientsMu sync.Mutex
	clients   = map[*state.App]*Client{}
)

// For returns the client of the window whose view is being made, made as it
// is first asked for, until the window closes.
func For(m *state.App, act state.Actions) *Client {
	clientsMu.Lock()
	defer clientsMu.Unlock()
	if cl, ok := clients[m]; ok {
		return cl
	}
	cl := &Client{m: m, act: act, c: ui.Current(), set: settings.Use(), spaces: map[string]*Space{}}
	clients[m] = cl
	stop := act.OnNodeReloaded(cl.reloaded)
	screen.OnClose(cl.c, func() {
		stop()
		clientsMu.Lock()
		defer clientsMu.Unlock()
		delete(clients, m)
	})
	return cl
}

// Space is the language session of a workspace: the lease while the IDE
// shows the workspace, its servers and their diagnostics, and the documents
// the window's editors opened in it.
type Space struct {
	cl              *Client
	node, workspace string
	// Lease is the lease held, "" while none is.
	Lease *ui.Signal[string]
	// Servers are the states of the workspace's servers, by name.
	Servers *ui.Signal[[]*nodev1.LanguageServerStatus]
	// rev counts the changes of diags, and docRev those of docs.
	rev, docRev *ui.Signal[int]
	// diags are the diagnostics of each path, one set per server.
	diags map[string][]*nodev1.DocumentDiagnostics
	docs  []*Doc
	// users are the views that hold the lease, the first one's scope running
	// the stream and the documents' calls.
	users []*user
	// absent says the node has no language service, and lacking the calls
	// of it the node answered Unimplemented (Quietly), until the next lease.
	absent  bool
	lacking *ui.Signal[[]string]
	// cancel ends the stream, nil while none runs; gen counts the streams, so
	// that what an ended one told is dropped.
	cancel func()
	gen    int
}

type user struct{ scope state.Scope }

// Of returns the session of a workspace, made as it is first asked for.
func (cl *Client) Of(node, workspace string) *Space {
	key := layout.WsKey(node, workspace)
	sp, ok := cl.spaces[key]
	if !ok {
		sp = &Space{cl: cl, node: node, workspace: workspace, Lease: ui.NewSignal(""),
			Servers: ui.NewSignalFunc[[]*nodev1.LanguageServerStatus](nil, nil), rev: ui.NewSignal(0), docRev: ui.NewSignal(0),
			diags: map[string][]*nodev1.DocumentDiagnostics{}, lacking: ui.NewSignalFunc[[]string](nil, nil)}
		cl.spaces[key] = sp
	}
	return sp
}

// Watch holds the workspace's lease while the view being made lasts: taken
// while the device's setting allows it and the node is online, and taken
// again as the node comes back.
func (cl *Client) Watch(node, workspace string) *Space {
	sp := cl.Of(node, workspace)
	u := &user{cl.act.Scope()}
	sp.users = append(sp.users, u)
	ui.OnCleanup(func() {
		first := sp.users[0] == u
		sp.users = slices.DeleteFunc(slices.Clone(sp.users), func(x *user) bool { return x == u })
		if first {
			sp.stop()
			sp.connect()
		}
	})
	ui.Watch(sp.reachable, func(on, _ bool) {
		if on {
			sp.connect()
		} else {
			sp.stop()
		}
	})
	return sp
}

// reachable says a lease is to be held: the setting is on, and the hub and
// the node are there.
func (sp *Space) reachable() bool {
	if !sp.cl.set.EditorLanguageServices.Get() || sp.cl.m.Stream.Get() != state.Live {
		return false
	}
	for _, n := range sp.cl.m.Nodes.Get() {
		if n.ID == sp.node {
			return n.Info.Get().GetState() == hubv1.NodeState_NODE_STATE_ONLINE
		}
	}
	return false
}

// reloaded takes the lease again of the node's workspaces whose stream
// ended, as the node restarted.
func (cl *Client) reloaded(node string, gone bool) {
	for _, sp := range cl.spaces {
		if sp.node == node && !gone {
			sp.connect()
		}
	}
}

// Client is the node's LanguageService.
func (sp *Space) Client() nodev1connect.LanguageServiceClient {
	return sp.cl.act.Node(sp.node).Language
}

// connect opens the stream that holds the lease, unless one runs or none is
// to be held.
func (sp *Space) connect() {
	if sp.cancel != nil || sp.absent || len(sp.users) == 0 || !ui.Untrack(sp.reachable) {
		return
	}
	sp.gen++
	gen, scope := sp.gen, sp.users[0].scope
	cancel := scope.Do(func(ctx context.Context) error {
		stream, err := sp.Client().WatchLanguage(ctx, &nodev1.WatchLanguageRequest{Workspace: sp.workspace, Encoding: nodev1.PositionEncoding_POSITION_ENCODING_UTF8})
		if err != nil {
			return err
		}
		defer stream.Close()
		for {
			res, err := stream.Receive()
			if err != nil {
				return err
			}
			scope.Post(func() {
				if sp.gen == gen {
					sp.take(res)
				}
			})
		}
	}, func(err error) {
		if sp.gen == gen {
			sp.ended(err)
		}
	})
	// A stream that ended at once, as a call made on the main thread does,
	// has nothing to cancel.
	if sp.gen == gen {
		sp.cancel = cancel
	}
}

// stop ends the stream on purpose.
func (sp *Space) stop() {
	if sp.cancel == nil {
		return
	}
	sp.cancel()
	sp.cancel = nil
	sp.gen++
	sp.drop()
}

// ended takes the stream's end: a node without the service has none, and
// the node going is no failure.
func (sp *Space) ended(err error) {
	sp.gen++
	sp.cancel = nil
	sp.drop()
	switch connect.CodeOf(err) {
	case connect.CodeUnimplemented:
		sp.absent = true
	case connect.CodeUnavailable, connect.CodeCanceled:
	default:
		if err != nil && !errors.Is(err, io.EOF) {
			sp.cl.m.Report(err)
		}
	}
}

// drop lets the lease go: the node closed what it opened, and the documents
// wait for the next one.
func (sp *Space) drop() {
	sp.Lease.Set("")
	for _, d := range sp.docs {
		d.lease, d.busy = "", false
		d.Server.Set("")
	}
}

// take is what the stream tells.
func (sp *Space) take(res *nodev1.WatchLanguageResponse) {
	switch ev := res.GetEvent().(type) {
	case *nodev1.WatchLanguageResponse_Lease:
		// The node tells all it knows again, and may be a newer one.
		sp.Servers.Set(nil)
		sp.lacking.Set(nil)
		sp.diags = map[string][]*nodev1.DocumentDiagnostics{}
		sp.rev.Set(sp.rev.Peek() + 1)
		sp.Lease.Set(ev.Lease)
		for _, d := range sp.docs {
			d.open()
		}
	case *nodev1.WatchLanguageResponse_Status:
		list := slices.DeleteFunc(slices.Clone(sp.Servers.Peek()), func(s *nodev1.LanguageServerStatus) bool { return s.GetName() == ev.Status.GetName() })
		list = append(list, ev.Status)
		slices.SortFunc(list, func(a, b *nodev1.LanguageServerStatus) int { return strings.Compare(a.GetName(), b.GetName()) })
		sp.Servers.Set(list)
	case *nodev1.WatchLanguageResponse_Diagnostics:
		d := ev.Diagnostics
		sets := slices.DeleteFunc(slices.Clone(sp.diags[d.GetPath()]), func(o *nodev1.DocumentDiagnostics) bool { return o.GetServer() == d.GetServer() })
		if len(d.GetItems()) > 0 {
			sets = append(sets, d)
		}
		if len(sets) == 0 {
			delete(sp.diags, d.GetPath())
		} else {
			sp.diags[d.GetPath()] = sets
		}
		sp.rev.Set(sp.rev.Peek() + 1)
	case *nodev1.WatchLanguageResponse_Message:
		tone := toast.Warning
		if ev.Message.GetError() {
			tone = toast.Error
		}
		toast.Show(sp.cl.c, toast.Toast{Title: "语言服务器 " + ev.Message.GetServer(), Description: ev.Message.GetText(), Tone: tone})
	}
}

// do makes a call of the documents' in the scope of the stream.
func (sp *Space) do(fn func(context.Context) error, done func(error)) {
	sp.users[0].scope.Do(fn, done)
}

// fail takes a failure of a document's call: one of a lease that ended, or
// of a node that went, waits for the next lease.
func (sp *Space) fail(err error) {
	switch connect.CodeOf(err) {
	case connect.CodeFailedPrecondition, connect.CodeUnavailable, connect.CodeCanceled:
	default:
		sp.cl.m.Report(err)
	}
}

// Status is the state of a server of the workspace, nil while the node told
// none; a binding calling it follows it.
func (sp *Space) Status(server string) *nodev1.LanguageServerStatus {
	for _, s := range sp.Servers.Get() {
		if s.GetName() == server {
			return s
		}
	}
	return nil
}

// ServerOf is the server of an open file, "" for none; a binding calling it
// follows it.
func (sp *Space) ServerOf(path string) string {
	sp.docRev.Get()
	for _, d := range sp.docs {
		if d.path == path {
			return d.Server.Get()
		}
	}
	return ""
}

// DiagnosticsOf are what the servers say of a path, one set per server; a
// binding calling it follows them.
func (sp *Space) DiagnosticsOf(path string) []*nodev1.DocumentDiagnostics {
	sp.rev.Get()
	return sp.diags[path]
}

// Problem is a diagnostic of a path.
type Problem struct {
	Path, Server string
	*nodev1.Diagnostic
}

// Problems are the diagnostics of the workspace, by path and then by place;
// a binding calling it follows them.
func (sp *Space) Problems() []Problem {
	sp.rev.Get()
	var out []Problem
	for path, sets := range sp.diags {
		for _, set := range sets {
			for _, d := range set.GetItems() {
				out = append(out, Problem{path, set.GetServer(), d})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Problem) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		pa, pb := a.GetRange().GetStart(), b.GetRange().GetStart()
		if c := int(pa.GetLine() - pb.GetLine()); c != 0 {
			return c
		}
		return int(pa.GetCharacter() - pb.GetCharacter())
	})
	return out
}

// IsError says a diagnostic shows as an error: one the server gave no
// severity shows as one.
func IsError(d *nodev1.Diagnostic) bool {
	s := d.GetSeverity()
	return s == nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_ERROR || s == nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_UNSPECIFIED
}

// Counts are how many errors and warnings the workspace has.
func (sp *Space) Counts() (errs, warnings int) {
	for _, p := range sp.Problems() {
		switch {
		case IsError(p.Diagnostic):
			errs++
		case p.GetSeverity() == nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_WARNING:
			warnings++
		}
	}
	return errs, warnings
}

// Restart starts a server of the workspace anew, as after it crashed;
// done gets the outcome.
func (sp *Space) Restart(scope state.Scope, server string, done func(error)) {
	lease := sp.Lease.Peek()
	scope.Do(func(ctx context.Context) error {
		_, err := sp.Client().RestartLanguageServer(ctx, &nodev1.RestartLanguageServerRequest{Lease: lease, Server: server})
		return err
	}, done)
}

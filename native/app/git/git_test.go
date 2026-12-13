package git

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// harness stands in for the hub: the git service of node "n" answers at once,
// but what a call answered reaches its view only as flush says, as it does when
// the call goes off the main thread.
type harness struct {
	state.Actions
	m        *state.App
	answers  []func()
	branch   string
	statuses []*nodev1.GetGitStatusRequest
	switches []*nodev1.SwitchBranchRequest
	switched *nodev1.GitStatus
	refused  error
	// hosted is what the node tells of its remotes, nil for a node that has
	// not the call; hostings are the calls.
	hosted   *nodev1.GetGitHostingResponse
	hostings []*nodev1.GetGitHostingRequest
	event    func(node string, ev *nodev1.Event)
}

type scope struct {
	h     *harness
	ended bool
}

func (s *scope) Do(fn func(context.Context) error, done func(error)) func() {
	err := fn(context.Background())
	s.h.answers = append(s.h.answers, func() {
		// done does not run once the component went.
		if !s.ended {
			done(err)
		}
	})
	return func() {}
}

func (s *scope) Post(fn func()) { fn() }

func (h *harness) Scope() state.Scope {
	s := &scope{h: h}
	ui.OnCleanup(func() { s.ended = true })
	return s
}

func (h *harness) Node(id string) *state.NodeClients { return &state.NodeClients{Git: gitClient{h: h}} }

func (h *harness) OnNodeEvent(fn func(string, *nodev1.Event)) func() {
	h.event = fn
	return func() { h.event = nil }
}

func (h *harness) OnNodeReloaded(fn func(string, bool)) func() { return func() {} }

// flush delivers the answers of the calls made so far, and of those they make.
func (h *harness) flush() {
	for len(h.answers) > 0 {
		a := h.answers[0]
		h.answers = h.answers[1:]
		a()
	}
}

// gitClient answers what the tests ask of the service; the rest of it is not asked.
type gitClient struct {
	nodev1connect.GitServiceClient
	h *harness
}

func (g gitClient) GetGitStatus(_ context.Context, req *nodev1.GetGitStatusRequest) (*nodev1.GetGitStatusResponse, error) {
	g.h.statuses = append(g.h.statuses, req)
	return &nodev1.GetGitStatusResponse{Status: &nodev1.GitStatus{Repository: true, Branch: g.h.branch}}, nil
}

func (g gitClient) SwitchBranch(_ context.Context, req *nodev1.SwitchBranchRequest) (*nodev1.SwitchBranchResponse, error) {
	g.h.switches = append(g.h.switches, req)
	return &nodev1.SwitchBranchResponse{Status: g.h.switched}, g.h.refused
}

func (g gitClient) GetGitHosting(_ context.Context, req *nodev1.GetGitHostingRequest) (*nodev1.GetGitHostingResponse, error) {
	g.h.hostings = append(g.h.hostings, req)
	if g.h.hosted == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, "unknown method GetGitHosting")
	}
	return g.h.hosted, nil
}

// ReadGitFile answers as a node of an earlier version, which has not the call.
func (g gitClient) ReadGitFile(context.Context, *nodev1.ReadGitFileRequest) (*nodev1.ReadGitFileResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "unknown method ReadGitFile")
}

// rig is a window with views watching work trees.
type rig struct {
	*harness
	tt    *ui.Tester
	git   *Git
	shown []*ui.Signal[bool]
	trees []*Tree
}

var tree = Key{Node: "n", Workspace: "workspaces/w"}

// newRig makes a window whose views watch the work tree, each polling as polls says.
func newRig(polls ...bool) *rig {
	r := &rig{harness: &harness{branch: "main"}, trees: make([]*Tree, len(polls))}
	r.tt = ui.NewTester(func() {
		r.m = state.New()
		node := state.NewNode("n", nil)
		node.PutSession(session(nodev1.SessionState_SESSION_STATE_IDLE, 1, "workspaces/w"))
		r.m.Nodes.Set([]*state.Node{node})
		r.git = For(r.m, r.harness)
		for i, poll := range polls {
			shown := ui.NewSignal(true)
			r.shown = append(r.shown, shown)
			ui.Show(shown, func() { r.trees[i] = r.git.Watch(tree, poll) })
		}
	}, 100, 100)
	return r
}

func session(st nodev1.SessionState, rev uint64, workspace string) *nodev1.Session {
	return &nodev1.Session{Name: "sessions/s", Workspace: workspace, State: st, Rev: rev}
}

// tell is the node saying that a session changed.
func (r *rig) tell(s *nodev1.Session) {
	r.event("n", &nodev1.Event{Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{Session: s}}})
}

func (r *rig) remove(i int) {
	r.shown[i].Set(false)
	r.tt.Frame()
}

func (r *rig) requests() int { return len(r.statuses) }

func TestWatch(t *testing.T) {
	idle, running := nodev1.SessionState_SESSION_STATE_IDLE, nodev1.SessionState_SESSION_STATE_RUNNING

	t.Run("fetches for the first watcher only, and again when the window comes back", func(t *testing.T) {
		r := newRig(false, false)
		same(t, r.requests(), 1)
		same(t, r.statuses[0].GetWorkspace()+"|"+r.statuses[0].GetWorktree(), "workspaces/w|")
		r.flush()
		r.tt.SetWindowActive(false)
		r.tt.SetWindowActive(true)
		same(t, r.requests(), 2)
		r.flush()
		r.remove(0)
		r.remove(1)
		r.tt.SetWindowActive(false)
		r.tt.SetWindowActive(true)
		same(t, r.requests(), 2)
	})

	t.Run("fetches when a session of the workspace ends its turn, and after its edits settle during one", func(t *testing.T) {
		r := newRig(false)
		r.flush()
		r.tell(session(running, 2, "workspaces/w"))
		r.tell(session(running, 3, "workspaces/w"))
		same(t, r.requests(), 1)
		r.tt.Advance(1500 * time.Millisecond)
		same(t, r.requests(), 2)
		r.flush()
		r.tell(session(idle, 4, "workspaces/w"))
		same(t, r.requests(), 3)
		r.flush()
		r.tell(session(running, 5, "workspaces/other"))
		r.tell(session(idle, 6, "workspaces/other"))
		r.tt.Advance(1500 * time.Millisecond)
		same(t, r.requests(), 3)
	})

	t.Run("fetches once more when asked during a fetch", func(t *testing.T) {
		r := newRig(false)
		r.tell(session(running, 2, "workspaces/w"))
		r.tell(session(idle, 3, "workspaces/w"))
		r.tell(session(running, 4, "workspaces/w"))
		r.tell(session(idle, 5, "workspaces/w"))
		same(t, r.requests(), 1)
		r.flush()
		same(t, r.requests(), 2)
	})
}

func TestComingBackToTheWindow(t *testing.T) {
	t.Run("fetches once though both being active and being shown say so", func(t *testing.T) {
		r := newRig(false)
		r.flush()
		r.tt.SetWindowHidden(true)
		r.tt.SetWindowActive(false)
		r.tt.SetWindowActive(true)
		r.tt.SetWindowHidden(false)
		same(t, r.requests(), 2)
		r.flush()
		same(t, r.requests(), 2)
	})
}

func TestSwitchBranch(t *testing.T) {
	t.Run("returns the node's new status, or reports why it refused", func(t *testing.T) {
		r := newRig(false)
		scope := r.Scope()
		r.switched = &nodev1.GitStatus{Repository: true, Branch: "feature"}
		var got *nodev1.GitStatus
		r.git.SwitchBranch(scope, tree, "feature", false, func(res Result) { got = res.Status })
		r.flush()
		same(t, got.GetBranch(), "feature")
		same(t, r.git.Cached(tree).Status.Peek().GetBranch(), "feature")
		same(t, r.switches[0].GetWorkspace()+"|"+r.switches[0].GetWorktree()+"|"+r.switches[0].GetBranch(), "workspaces/w||feature")
		same(t, r.switches[0].GetCreate(), false)

		r.refused = connect.NewError(connect.CodeFailedPrecondition, "busy")
		got = nil
		r.git.SwitchBranch(scope, tree, "x", true, func(res Result) { got = res.Status })
		r.flush()
		same(t, got, (*nodev1.GitStatus)(nil))
		same(t, errors.Is(r.m.Failure.Peek(), r.refused), true)
		same(t, connect.CodeOf(r.m.Failure.Peek()), connect.CodeFailedPrecondition)
	})
}

// A node of an earlier version knows neither the index's text nor blame: a
// file is then as one git does not track, and nothing is reported, as every
// file an editor shows asks.
func TestLoadFileOfAnEarlierNode(t *testing.T) {
	r := newRig(false)
	var got *FileState
	r.git.LoadFile(r.Scope(), tree, "main.go", true, func(fs FileState) { got = &fs })
	r.flush()
	if got == nil || got.Tracked || got.Blame != nil {
		t.Fatalf("the file of an earlier node: %+v", got)
	}
	same(t, r.m.Failure.Peek(), error(nil))
}

func TestSharedWatching(t *testing.T) {
	t.Run("two views of one work tree send one request", func(t *testing.T) {
		r := newRig(false, false)
		same(t, r.requests(), 1)
		if r.trees[0] != r.trees[1] {
			t.Fatal("the views have a status each")
		}
		r.flush()
		same(t, r.trees[0].Fetched.Peek(), 1)
		same(t, r.trees[1].Status.Peek().GetBranch(), "main")
	})

	t.Run("polls every 10 s while a view that polls shows, and stops with the last view", func(t *testing.T) {
		r := newRig(true, false)
		r.flush()
		r.tt.Advance(10 * time.Second)
		same(t, r.requests(), 2)
		r.flush()
		r.tt.SetWindowHidden(true)
		r.tt.Advance(30 * time.Second)
		same(t, r.requests(), 2)
		r.tt.SetWindowHidden(false)
		// Coming back fetches once, and the next poll is 10 s on.
		same(t, r.requests(), 3)
		r.flush()
		r.tt.Advance(10 * time.Second)
		same(t, r.requests(), 4)
		r.flush()
		r.remove(1)
		r.tt.Advance(10 * time.Second)
		same(t, r.requests(), 5)
		r.flush()
		r.remove(0)
		r.tt.Advance(30 * time.Second)
		same(t, r.requests(), 5)
	})

	t.Run("drops what was fetched before the model was reset", func(t *testing.T) {
		r := newRig(false)
		r.flush()
		old := r.trees[0]
		same(t, old.Status.Peek().GetBranch(), "main")
		r.m.Reset()
		r.tt.Frame()
		same(t, old.Status.Peek(), (*nodev1.GitStatus)(nil))
		same(t, old.Fetched.Peek(), 0)
		if r.git.Cached(tree) == old {
			t.Fatal("the work tree kept its entry")
		}
		same(t, r.git.Cached(tree).Status.Peek(), (*nodev1.GitStatus)(nil))
		// What the old views ask goes nowhere.
		old.Refresh()
		same(t, r.requests(), 1)
	})
}

func TestHosting(t *testing.T) {
	github := &nodev1.GetGitHostingResponse{
		HeadSha: "0123456789012345678901234567890123456789", Remotes: []*nodev1.GitRemote{{Name: "origin", Url: "git@github.com:acme/app.git", DefaultBranch: "main"}},
	}

	t.Run("is asked for when the work tree stands elsewhere, not as it is fetched again", func(t *testing.T) {
		r := newRig(false)
		r.hosted = github
		r.flush()
		tree := r.trees[0]
		same(t, len(r.hostings), 1)
		same(t, r.hostings[0].GetWorkspace(), "workspaces/w")
		if link, ok := tree.FileLink("a.go", 2, 3); !ok || link.URL != "https://github.com/acme/app/blob/main/a.go#L2-L3" {
			t.Fatalf("link %+v %v", link, ok)
		}
		tree.Refresh()
		r.flush()
		same(t, len(r.hostings), 1)
		r.branch = "topic"
		tree.Refresh()
		r.flush()
		same(t, len(r.hostings), 2)
		if link, ok := tree.FileLink("a.go", 0, 0); !ok || link.URL != "https://github.com/acme/app/blob/topic/a.go" {
			t.Fatalf("link %+v %v", link, ok)
		}
	})

	t.Run("a node that has not the call is not asked again, and nothing is said", func(t *testing.T) {
		r := newRig(false)
		r.flush()
		tree := r.trees[0]
		same(t, len(r.hostings), 1)
		if tree.Hosting.Peek() != nil || r.m.Failure.Peek() != nil {
			t.Fatalf("hosting %v, failure %v", tree.Hosting.Peek(), r.m.Failure.Peek())
		}
		if _, ok := tree.FileLink("a.go", 0, 0); ok {
			t.Error("a link without remotes")
		}
		r.branch = "topic"
		tree.Refresh()
		r.flush()
		same(t, len(r.hostings), 1)
	})
}

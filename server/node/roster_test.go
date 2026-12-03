package node

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/roster"
)

// The owner socket sets the root; the node takes in what it lacks, answers
// with what the caller lacks, and tells of a change only when it took
// something in.
func TestSyncRoster(t *testing.T) {
	n := openNode(t, t.TempDir(), newAgentLog())
	t.Cleanup(func() { n.Close() })
	owner := systemClient(t, n, true)
	sub := n.events.Subscribe(0, n.events.Boot())
	defer sub.Close()
	rootKey, root := newNodeKey(t)
	epoch := mustSign(t)(roster.NewEpoch(rootKey, 1, []*rosterv1.Member{member(t, rosterv1.Role_ROLE_ENTRY, "home")}, time.Now()))
	addA := mustSign(t)(roster.NewAdd(rootKey, 1, member(t, rosterv1.Role_ROLE_DEVICE, "a"), time.Now()))
	addB := mustSign(t)(roster.NewAdd(rootKey, 1, member(t, rosterv1.Role_ROLE_DEVICE, "b"), time.Now()))

	if got, want := syncRoster(t, owner, root, epoch, addA), bodies(epoch, addA); !slices.Equal(got, want) {
		t.Fatalf("first sync answered %d statements, want the 2 sent", len(got))
	}
	if got, want := syncRoster(t, owner, root, epoch, addB), bodies(epoch, addA, addB); !slices.Equal(got, want) {
		t.Fatalf("second sync answered %d statements, want all 3", len(got))
	}
	syncRoster(t, owner, root, epoch)

	changed := 0
	for len(sub.C()) > 0 {
		if (<-sub.C()).GetRoster() != nil {
			changed++
		}
	}
	if changed != 2 {
		t.Errorf("RosterChanged %d times, want 2", changed)
	}
}

// A reverse connection sets no root but the hub key hub.json pins, and
// once the node has a root, no caller names another.
func TestSyncRosterRoot(t *testing.T) {
	layout := Layout{Root: t.TempDir()}
	_, pin := newNodeKey(t)
	if err := SaveHubConfig(layout.HubConfig(), HubConfig{Origin: "https://hub.example", HubPublicKey: pin, NodeID: "box"}); err != nil {
		t.Fatal(err)
	}
	n := openNode(t, layout.Root, newAgentLog())
	t.Cleanup(func() { n.Close() })
	owner, reverse := systemClient(t, n, true), systemClient(t, n, false)
	_, other := newNodeKey(t)

	if _, err := reverse.SyncRoster(t.Context(), &nodev1.SyncRosterRequest{Root: other}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("reverse sync with an unpinned root: %v, want PermissionDenied", err)
	}
	syncRoster(t, reverse, pin)
	if _, err := owner.SyncRoster(t.Context(), &nodev1.SyncRosterRequest{Root: other}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("owner sync with another root: %v, want PermissionDenied", err)
	}
}

// systemClient serves n over HTTP/2 as its owner socket does, or a reverse
// connection when owner is false.
func systemClient(t *testing.T, n *Node, owner bool) nodev1connect.SystemServiceClient {
	t.Helper()
	h := n.Handler()
	if owner {
		inner := h
		h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inner.ServeHTTP(w, r.WithContext(withOwner(r.Context())))
		})
	}
	srv := httptest.NewUnstartedServer(h)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return nodev1connect.NewSystemServiceClient(connect.NewClient(connecthttp.NewTransport(srv.Client(), srv.URL)))
}

// syncRoster syncs statements under root and returns the bodies of what the
// node answered, sorted.
func syncRoster(t *testing.T, sys nodev1connect.SystemServiceClient, root []byte, statements ...*rosterv1.Signed) []string {
	t.Helper()
	res, err := sys.SyncRoster(t.Context(), &nodev1.SyncRosterRequest{Root: root, Statements: statements})
	if err != nil {
		t.Fatal(err)
	}
	return bodies(res.Statements...)
}

func bodies(ss ...*rosterv1.Signed) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = string(s.Body)
	}
	slices.Sort(out)
	return out
}

// member is a member with role and id under a fresh key.
func member(t *testing.T, role rosterv1.Role, id string) *rosterv1.Member {
	_, spki := newNodeKey(t)
	return &rosterv1.Member{Role: role, Id: id, PublicKey: spki}
}

func mustSign(t *testing.T) func(*rosterv1.Signed, error) *rosterv1.Signed {
	return func(s *rosterv1.Signed, err error) *rosterv1.Signed {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
}

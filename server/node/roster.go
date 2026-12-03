package node

import (
	"bytes"
	"log/slog"
	"sync"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/roster"
	"github.com/1molchuan/1molchuan-code/server/node/store"
)

// rosterRootKey is the meta key the roster's root is stored under.
const rosterRootKey = "roster_root"

// nodeRoster is the node's copy of the roster (decentralization-spec S8.6).
type nodeRoster struct {
	store   *store.Store
	publish func(*nodev1.Event)
	// pin is the hub key hub.json pins, the only root a reverse connection
	// may set; nil without hub.json.
	pin []byte

	mu   sync.Mutex
	root []byte
	set  *roster.Set
}

// openRoster loads the roster st holds.
func openRoster(st *store.Store, publish func(*nodev1.Event), pin []byte) (*nodeRoster, error) {
	root, err := st.Meta(rosterRootKey)
	if err != nil {
		return nil, err
	}
	stored, err := st.RosterStatements()
	if err != nil {
		return nil, err
	}
	set := roster.NewSet()
	for _, s := range stored {
		v, err := roster.Verify(s)
		if err != nil {
			return nil, err
		}
		set.Add(v)
	}
	return &nodeRoster{store: st, publish: publish, pin: pin, root: root, set: set}, nil
}

// sync merges the statements of req into the node's and returns all the
// node holds. The first root the owner socket names, or that a reverse
// connection names and hub.json pins, becomes the node's for good.
func (r *nodeRoster) sync(owner bool, req *nodev1.SyncRosterRequest) ([]*rosterv1.Signed, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	adopt := r.root == nil
	switch {
	case adopt && !owner && !bytes.Equal(req.Root, r.pin):
		return nil, connect.NewError(connect.CodePermissionDenied, "名册的根不是本节点钉住的 Hub 公钥")
	case !adopt && !bytes.Equal(req.Root, r.root):
		return nil, connect.NewError(connect.CodePermissionDenied, "名册的根与本节点保存的不同")
	}
	added, rejected, err := r.set.Merge(req.Statements)
	if err != nil {
		return nil, err
	}
	for _, err := range rejected {
		slog.Warn("roster statement rejected", "err", err)
	}
	if adopt {
		if err := r.store.SetMeta(rosterRootKey, req.Root); err != nil {
			return nil, err
		}
		r.root = req.Root
	}
	for _, v := range added {
		if err := r.store.AddRosterStatement(v.ID[:], v.Signed); err != nil {
			return nil, err
		}
	}
	if len(added) > 0 {
		r.publish(&nodev1.Event{Kind: &nodev1.Event_Roster{Roster: &nodev1.RosterChanged{}}})
	}
	all := r.set.All()
	out := make([]*rosterv1.Signed, len(all))
	for i, v := range all {
		out[i] = v.Signed
	}
	return out, nil
}

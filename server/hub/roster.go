package hub

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/x509"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/roster"
)

// rosterRootKey is the meta key of the roster's root, SPKI DER.
const rosterRootKey = "roster_root"

// entryRoster is the entry's copy of the roster (decentralization-spec S8):
// the statements it holds, their root and the members they evaluate to. It
// owns them: statements come in only through Admit, Remove and merge, which
// store them, evaluate the roster again, cut off whom it no longer lists,
// tell clients and push the statements to the online nodes.
type entryRoster struct {
	h *Hub
	// key signs the entry's statements.
	key  *ecdsa.PrivateKey
	root []byte

	mu  sync.Mutex
	set *roster.Set
	// cur is what set evaluates to. It is replaced under mu and read
	// without it.
	cur atomic.Pointer[roster.Roster]
}

// newEntryRoster loads the roster from the store, migrating the devices and
// nodes tables onto it on the first start after the upgrade.
func newEntryRoster(h *Hub, key *ecdsa.PrivateKey) (*entryRoster, error) {
	r := &entryRoster{h: h, key: key, set: roster.NewSet()}
	root, err := h.store.Meta(rosterRootKey)
	if err != nil {
		return nil, err
	}
	if root == nil {
		if root, err = r.migrate(); err != nil {
			return nil, err
		}
	}
	r.root = root
	stored, err := h.store.RosterStatements()
	if err != nil {
		return nil, err
	}
	for _, s := range stored {
		v, err := roster.Verify(s)
		if err != nil {
			return nil, err
		}
		r.set.Add(v)
	}
	r.cur.Store(roster.Evaluate(root, r.set))
	return r, nil
}

// migrate starts the roster from the devices and nodes tables
// (decentralization-spec S8.7): the entry's key becomes the root and signs
// epoch 1, listing the entry itself, every device and every node with a
// key. The root is stored last, so a start that stopped halfway migrates
// again.
func (r *entryRoster) migrate() ([]byte, error) {
	root, err := x509.MarshalPKIXPublicKey(&r.key.PublicKey)
	if err != nil {
		return nil, err
	}
	hostname, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	members := []*rosterv1.Member{{
		Role:       rosterv1.Role_ROLE_ENTRY,
		Id:         cmp.Or(slug(hostname), "entry"),
		Title:      hostname,
		PublicKey:  root,
		Origin:     r.h.cfg.Origin,
		CreateTime: timestamppb.New(now),
	}}
	devices, err := r.h.store.Devices()
	if err != nil {
		return nil, err
	}
	for _, d := range devices {
		members = append(members, &rosterv1.Member{
			Role:       rosterv1.Role_ROLE_DEVICE,
			Id:         d.ID,
			Title:      d.Title,
			PublicKey:  d.PublicKey,
			Passkey:    string(d.Credential),
			CreateTime: timestamppb.New(d.Created),
		})
		if err := r.h.store.SetDeviceSeen(d.ID, d.LastSeen); err != nil {
			return nil, err
		}
	}
	saved, err := r.h.store.Nodes()
	if err != nil {
		return nil, err
	}
	for _, n := range saved {
		if n.PublicKey != nil {
			members = append(members, &rosterv1.Member{Role: rosterv1.Role_ROLE_NODE, Id: n.ID, Title: n.Title, PublicKey: n.PublicKey})
		}
	}
	epoch, err := roster.NewEpoch(r.key, 1, members, now)
	if err != nil {
		return nil, err
	}
	v, err := roster.Verify(epoch)
	if err != nil {
		return nil, err
	}
	if err := r.h.store.AddRosterStatement(v.ID[:], epoch); err != nil {
		return nil, err
	}
	return root, r.h.store.SetMeta(rosterRootKey, root)
}

// slug turns a name into an id, e.g. "Mac-mini.local" → "mac-mini-local".
func slug(name string) string {
	return strings.Trim(slugUnsafe.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// Current returns the members in effect.
func (r *entryRoster) Current() *roster.Roster { return r.cur.Load() }

// Admit signs a statement adding m and takes it in.
func (r *entryRoster) Admit(m *rosterv1.Member) error {
	return r.change(func(cur *roster.Roster) ([]*rosterv1.Signed, error) {
		add, err := roster.NewAdd(r.key, cur.Epoch, m, time.Now())
		return []*rosterv1.Signed{add}, err
	})
}

// Remove signs the statements taking out the member with role and id, and
// re-adding whom only it admitted, and takes them in.
func (r *entryRoster) Remove(role rosterv1.Role, id string) error {
	return r.change(func(cur *roster.Roster) ([]*rosterv1.Signed, error) {
		m := cur.FindID(role, id)
		if m == nil {
			return nil, connect.Errorf(connect.CodeNotFound, "名册里没有 %s", id)
		}
		return cur.Remove(r.key, time.Now(), m)
	})
}

// merge takes in statements a node holds.
func (r *entryRoster) merge(batch []*rosterv1.Signed) error {
	return r.change(func(*roster.Roster) ([]*rosterv1.Signed, error) { return batch, nil })
}

// change takes in the statements f returns, given the roster in effect.
// When the set grew, the roster is evaluated again, whom it no longer lists
// is cut off, clients are told and the online nodes get the statements.
func (r *entryRoster) change(f func(*roster.Roster) ([]*rosterv1.Signed, error)) error {
	prev, next, err := r.takeIn(f)
	if err != nil || next == nil {
		return err
	}
	err = r.cutOff(prev, next)
	r.h.publish(&hubv1.Event{Kind: &hubv1.Event_Roster{Roster: &hubv1.RosterChanged{}}})
	return err
}

// takeIn stores the new statements of f's batch and returns the roster
// before and after them, or a nil next when there were none.
func (r *entryRoster) takeIn(f func(*roster.Roster) ([]*rosterv1.Signed, error)) (prev, next *roster.Roster, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	prev = r.cur.Load()
	batch, err := f(prev)
	if err != nil {
		return nil, nil, err
	}
	added, rejected, err := r.set.Merge(batch)
	for _, err := range rejected {
		slog.Warn("roster statement rejected", "err", err)
	}
	if err != nil || len(added) == 0 {
		return nil, nil, err
	}
	for _, v := range added {
		if err := r.h.store.AddRosterStatement(v.ID[:], v.Signed); err != nil {
			return nil, nil, err
		}
	}
	next = roster.Evaluate(r.root, r.set)
	r.cur.Store(next)
	return prev, next, nil
}

// cutOff applies what next no longer lists (decentralization-spec S8.6): a
// device's running requests end and its tokens go; a node leaves the
// registry and its transport settings go.
func (r *entryRoster) cutOff(prev, next *roster.Roster) error {
	for _, m := range prev.Members(rosterv1.Role_ROLE_DEVICE) {
		if next.FindID(rosterv1.Role_ROLE_DEVICE, m.ID) == nil {
			if err := r.h.auth.Cut(m.ID); err != nil {
				return err
			}
		}
	}
	for _, m := range prev.Members(rosterv1.Role_ROLE_NODE) {
		// The local node of an entry started with --no-local-node is
		// listed but not registered.
		if next.FindID(rosterv1.Role_ROLE_NODE, m.ID) == nil && r.h.nodes.Has(m.ID) {
			if err := r.h.dropNode(m.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

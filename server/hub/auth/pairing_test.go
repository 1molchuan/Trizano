package auth

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	rosterv1 "github.com/1molchuan/trizano/server/gen/trizano/roster/v1"
	"github.com/1molchuan/trizano/server/hub/store"
	"github.com/1molchuan/trizano/server/internal/roster"
)

// Re-admitting a key can change its canonical device ID. The entry publishes
// the new roster and synchronously cuts off the old ID before Admit returns.
type replacingRoster struct {
	emptyRoster
	auth *Auth
	cur  *roster.Roster
}

func (r *replacingRoster) Current() *roster.Roster { return r.cur }

func (r *replacingRoster) Admit(m *rosterv1.Member) error {
	prev := r.cur.FindKey(m.Role, m.PublicKey)
	epoch, err := roster.NewEpoch(r.auth.key, 1, []*rosterv1.Member{m}, time.Now())
	if err != nil {
		return err
	}
	set := roster.NewSet()
	if _, rejected, err := set.Merge([]*rosterv1.Signed{epoch}); err != nil {
		return err
	} else if len(rejected) != 0 {
		return rejected[0]
	}
	r.cur = roster.Evaluate(r.auth.spki, set)
	if prev != nil {
		return r.auth.Cut(prev.ID)
	}
	return nil
}

func TestAwaitPairingCutsOffPreviousDevice(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, err := New(filepath.Join(dir, "identity.pem"), st, nil, func(*hubv1.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	r := &replacingRoster{auth: a, cur: &roster.Roster{}}
	a.SetRoster(r)
	old := &rosterv1.Member{Role: rosterv1.Role_ROLE_DEVICE, Id: "old", PublicKey: a.spki}
	if err := r.Admit(old); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := &activeRequest{cancel: cancel}
	if !a.track(old.Id, req) {
		t.Fatal("could not start request on old device")
	}
	p := &pairing{id: "pair", kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY, spki: old.PublicKey, decided: make(chan struct{})}
	if err := a.approveLocked(p, time.Now()); err != nil {
		t.Fatal(err)
	}
	a.pairings[p.id] = p
	done := make(chan error, 1)
	go func() {
		res, err := a.AwaitPairing(nil, p.id)
		if err == nil && res.GetSignIn().GetDevice().GetName() != "devices/"+p.member.Id {
			t.Errorf("unexpected sign-in device %q", res.GetSignIn().GetDevice().GetName())
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("pairing blocked while cutting off the previous device")
	}
	if ctx.Err() == nil || a.track(old.Id, req) {
		t.Fatal("old device still has access")
	}
}

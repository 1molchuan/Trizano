package hub

import (
	"bytes"
	"io"
	"net/http/httptest"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
)

// TestEntryJoin has entry B join entry A's roster: once A approves, B starts
// on A's root and roster, and A lists both entries with their origins.
func TestEntryJoin(t *testing.T) {
	a := rosterHub(t, Config{DataDir: t.TempDir(), NoLocalNode: true, Origin: "https://a.example"})
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	bDir := t.TempDir()
	joined := make(chan error, 1)
	go func() { joined <- JoinEntry(a.ctx, bDir, srv.URL, "https://b.example", io.Discard) }()

	var code string
	for deadline := time.Now().Add(10 * time.Second); code == ""; time.Sleep(20 * time.Millisecond) {
		for _, e := range a.enrollment.List(true) {
			if e.Role == hubv1.EnrollmentRole_ENROLLMENT_ROLE_ENTRY {
				code = e.Code
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("no entry waits for approval")
		}
	}
	if _, err := a.enrollment.Decide(code, code, true); err != nil {
		t.Fatal(err)
	}
	if err := <-joined; err != nil {
		t.Fatal(err)
	}

	b := rosterHub(t, Config{DataDir: bDir, NoLocalNode: true})
	if !bytes.Equal(b.roster.root, a.auth.PublicKeySPKI()) {
		t.Error("B started a roster of its own")
	}
	if !b.roster.Current().IsEntry(b.auth.PublicKeySPKI()) {
		t.Error("B is no entry of its roster")
	}

	res, err := a.auth.DeviceService().ListEntries(a.ctx, &hubv1.ListEntriesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{string(a.auth.PublicKeySPKI()): "https://a.example", string(b.auth.PublicKeySPKI()): "https://b.example"}
	if len(res.Entries) != len(want) {
		t.Fatalf("entries %v", res.Entries)
	}
	for _, e := range res.Entries {
		if want[string(e.PublicKey)] != e.Origin {
			t.Errorf("entry %v", e)
		}
	}
}

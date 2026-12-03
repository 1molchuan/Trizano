package hub

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/hub/store"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
)

// TestRosterMigration starts the entry on a database from before the roster,
// with two devices, a reverse node and an ssh node: devices and nodes list as
// they did, and the roster lists the entry, the devices and the reverse node.
func TestRosterMigration(t *testing.T) {
	dataDir := t.TempDir()
	path := filepath.Join(dataDir, "hub.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, revKey := newTestKey(t)
	if err := st.AddNode(store.Node{ID: "rev", Title: "Reverse Box", Kind: store.NodeKindReverse, PublicKey: revKey, KeyFingerprint: nodeauth.KeyFingerprint(revKey)}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddNode(store.Node{ID: "vps", Title: "VPS", Kind: store.NodeKindSSH, SSHHost: "vps.invalid"}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	// Before the roster, pairing wrote the devices table.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, phoneKey := newTestKey(t)
	_, laptopKey := newTestKey(t)
	for _, d := range []struct {
		id, title     string
		key           []byte
		created, seen int64
	}{{"phone", "Phone", phoneKey, 1_700_000_000_000, 1_700_000_500_000}, {"laptop", "Laptop", laptopKey, 1_700_000_100_000, 1_700_000_400_000}} {
		if _, err := db.Exec(`INSERT INTO devices (id, title, kind, public_key, created, last_seen) VALUES (?, ?, ?, ?, ?, ?)`,
			d.id, d.title, hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY, d.key, d.created, d.seen); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	h := rosterHub(t, Config{DataDir: dataDir, NoLocalNode: true, Origin: "https://code.example.com"})
	ctx := h.ctx

	devices, err := h.auth.DeviceService().ListDevices(ctx, &hubv1.ListDevicesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	wantDevices := []*hubv1.Device{
		{Name: "devices/phone", Title: "Phone", Kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY, CreateTime: timestamppb.New(time.UnixMilli(1_700_000_000_000)), LastSeenTime: timestamppb.New(time.UnixMilli(1_700_000_500_000))},
		{Name: "devices/laptop", Title: "Laptop", Kind: hubv1.DeviceKind_DEVICE_KIND_DEVICE_KEY, CreateTime: timestamppb.New(time.UnixMilli(1_700_000_100_000)), LastSeenTime: timestamppb.New(time.UnixMilli(1_700_000_400_000))},
	}
	if len(devices.Devices) != len(wantDevices) {
		t.Fatalf("devices %v, want %v", devices.Devices, wantDevices)
	}
	for i, d := range devices.Devices {
		if !proto.Equal(d, wantDevices[i]) {
			t.Errorf("device %v, want %v", d, wantDevices[i])
		}
	}

	nodes, err := nodeService{h: h}.ListNodes(ctx, &hubv1.ListNodesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	wantNodes := []*hubv1.Node{
		{Name: "nodes/rev", Title: "Reverse Box", Kind: hubv1.NodeKind_NODE_KIND_REVERSE, KeyFingerprint: nodeauth.KeyFingerprint(revKey)},
		{Name: "nodes/vps", Title: "VPS", Kind: hubv1.NodeKind_NODE_KIND_SSH, SshHost: "vps.invalid"},
	}
	if len(nodes.Nodes) != len(wantNodes) {
		t.Fatalf("nodes %v, want %v", nodes.Nodes, wantNodes)
	}
	for i, n := range nodes.Nodes {
		w := wantNodes[i]
		if n.Name != w.Name || n.Title != w.Title || n.Kind != w.Kind || n.KeyFingerprint != w.KeyFingerprint || n.SshHost != w.SshHost {
			t.Errorf("node %v, want %v", n, w)
		}
	}

	r := h.roster.Current()
	if entries := r.Members(rosterv1.Role_ROLE_ENTRY); len(entries) != 1 || !bytes.Equal(entries[0].Proto.PublicKey, h.auth.PublicKeySPKI()) || entries[0].Proto.Origin != "https://code.example.com" {
		t.Errorf("entries %v", entries)
	}
	if m := r.FindKey(rosterv1.Role_ROLE_NODE, revKey); m == nil || m.ID != "rev" {
		t.Errorf("reverse node member %v", m)
	}
	if m := r.FindID(rosterv1.Role_ROLE_NODE, "vps"); m != nil {
		t.Errorf("the ssh node, which has no key yet, is on the roster: %v", m)
	}
}

// rosterHub runs a hub on cfg until the test ends.
func rosterHub(t *testing.T, cfg Config) *Hub {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	h, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	return h
}

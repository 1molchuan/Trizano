package hub_test

import (
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
)

// TestEntrySyncPushesNewDeviceWithoutNodes runs two entries with no nodes
// (decentralization-spec S16): pairing a device on A triggers a direct
// SyncRoster push so B lists it without waiting for the periodic tick.
func TestEntrySyncPushesNewDeviceWithoutNodes(t *testing.T) {
	a := runHub(t, hub.Config{DataDir: t.TempDir(), Origin: freeOrigin(t), NoLocalNode: true})
	_, owner := pairDevice(t, a, "owner")
	a.token = owner.Token

	bDir, bOrigin := t.TempDir(), freeOrigin(t)
	codes := make(approveCode, 1)
	joined := make(chan error, 1)
	go func() { joined <- hub.JoinEntry(a.ctx, bDir, a.url, bOrigin, codes) }()
	var code string
	select {
	case code = <-codes:
	case err := <-joined:
		t.Fatalf("entry join ended before its code: %v", err)
	}
	if _, err := hubv1connect.NewNodeServiceClient(a.client("")).DecideNodeEnrollment(a.ctx, &hubv1.DecideNodeEnrollmentRequest{Enrollment: code, Code: code, Approve: true}); err != nil {
		t.Fatal(err)
	}
	if err := <-joined; err != nil {
		t.Fatal(err)
	}
	b := runHub(t, hub.Config{DataDir: bDir, Origin: bOrigin, NoLocalNode: true})
	b.token = a.token

	_, phone := pairDevice(t, a, "phone")
	bDevices := hubv1connect.NewDeviceServiceClient(b.client(""))
	eventually(t, "B to list the device paired on A", func() bool {
		res, err := bDevices.ListDevices(b.ctx, &hubv1.ListDevicesRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(res.Devices, func(d *hubv1.Device) bool { return d.Name == phone.Device.Name })
	})
}

// TestEntrySyncRejectsUnlistedEntry checks that SyncRoster refuses a valid
// signature from an identity key the roster does not list (S16).
func TestEntrySyncRejectsUnlistedEntry(t *testing.T) {
	b := runHub(t, hub.Config{DataDir: t.TempDir(), NoLocalNode: true})
	_, bSPKI, err := nodeauth.LoadKey(filepath.Join(b.dataDir, "identity.pem"))
	if err != nil {
		t.Fatal(err)
	}
	stranger := newKey(t)
	strangerSPKI, err := x509.MarshalPKIXPublicKey(&stranger.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	ts := time.Now().UnixMilli()
	sum := sha256.Sum256(bSPKI)
	sig, err := nodeauth.Sign(stranger, fmt.Sprintf("molchuan-entry-sync-v1\n%s\n%d", nodeauth.B64(sum[:]), ts))
	if err != nil {
		t.Fatal(err)
	}
	_, err = hubv1connect.NewEntryServiceClient(client(b.url, "")).SyncRoster(b.ctx, &hubv1.SyncRosterRequest{
		EntryKey:  strangerSPKI,
		Timestamp: ts,
		Signature: sig,
	})
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("unlisted entry SyncRoster = %v, want PermissionDenied", err)
	}
}

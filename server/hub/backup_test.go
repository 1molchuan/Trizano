package hub_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
)

func startHubOnly(t *testing.T, dataDir string) (*testHub, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	h, err := hub.New(ctx, hub.Config{
		DataDir:     dataDir,
		NoLocalNode: true,
	})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	srv := httptest.NewServer(h.Handler())
	adminLn, err := h.ListenAdmin()
	if err != nil {
		srv.Close()
		h.Close()
		cancel()
		t.Fatal(err)
	}
	adminSrv := &http.Server{Handler: h.AdminHandler()}
	go adminSrv.Serve(adminLn)

	stopAll := func() {
		cancel()
		adminSrv.Close()
		srv.Close()
		h.Close()
	}
	th := &testHub{
		url:     srv.URL,
		dataDir: dataDir,
		admin:   adminClient(hub.AdminSocket(dataDir)),
		ctx:     ctx,
	}
	return th, stopAll
}

func TestBackupRestoreRoundTripAndGuards(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "hub-data")
	th, stopHub := startHubOnly(t, dataDir)
	defer func() {
		if stopHub != nil {
			stopHub()
		}
	}()

	_, signIn := pairDevice(t, th, "backup test phone")
	th.token = signIn.Token

	origDevs, err := hubv1connect.NewDeviceServiceClient(th.client("")).ListDevices(th.ctx, &hubv1.ListDevicesRequest{})
	if err != nil || len(origDevs.Devices) != 1 {
		t.Fatalf("orig ListDevices: %v (err=%v)", origDevs, err)
	}

	// Create an extra ordinary file (should be backed up) and a temp/log file (should be excluded).
	if err := os.WriteFile(filepath.Join(dataDir, "extra.json"), []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "debug.log"), []byte("ignore me"), 0o600); err != nil {
		t.Fatal(err)
	}

	origIdentity, err := os.ReadFile(filepath.Join(dataDir, "identity.pem"))
	if err != nil {
		t.Fatal(err)
	}

	// 1. Online backup succeeds while hub is running.
	archive := filepath.Join(t.TempDir(), "hub.age")
	const passphrase = "correct-horse-battery-staple"
	if err := hub.Backup(dataDir, archive, passphrase); err != nil {
		t.Fatalf("Backup while hub running: %v", err)
	}

	rawArchive, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(rawArchive, []byte("molchuan-backup-v1\n")) {
		t.Fatalf("archive missing molchuan-backup-v1 header: %q", rawArchive[:min(len(rawArchive), 32)])
	}

	// 2. Restore while hub is running must be rejected.
	if err := hub.Restore(dataDir, archive, passphrase, true); err == nil || !strings.Contains(err.Error(), "正在运行") {
		t.Fatalf("Restore while running: err = %v, want running rejection", err)
	}

	// Stop hub before offline restore tests.
	stopHub()
	stopHub = nil

	// 3. Restore to non-empty dir without --force must be rejected.
	if err := hub.Restore(dataDir, archive, passphrase, false); err == nil || !strings.Contains(err.Error(), "非空") {
		t.Fatalf("Restore without --force on non-empty dir: err = %v", err)
	}

	// 4. Wrong passphrase must fail and leave dataDir untouched (even with --force).
	sentinel := filepath.Join(dataDir, "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := hub.Restore(dataDir, archive, "wrong-passphrase", true); err == nil {
		t.Fatal("Restore with wrong passphrase succeeded")
	}
	gotSentinel, err := os.ReadFile(sentinel)
	if err != nil || string(gotSentinel) != "untouched" {
		t.Fatalf("dataDir modified on failed restore: err=%v content=%q", err, gotSentinel)
	}

	// 5. Clear dataDir and restore cleanly.
	if err := os.RemoveAll(dataDir); err != nil {
		t.Fatal(err)
	}
	if err := hub.Restore(dataDir, archive, passphrase, false); err != nil {
		t.Fatalf("Restore into clean dir: %v", err)
	}

	restoredIdentity, err := os.ReadFile(filepath.Join(dataDir, "identity.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restoredIdentity, origIdentity) {
		t.Fatal("restored identity.pem bytes differ from original")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "extra.json")); err != nil {
		t.Errorf("extra.json not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "debug.log")); !os.IsNotExist(err) {
		t.Errorf("debug.log should have been excluded from backup, stat err=%v", err)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(dataDir); err != nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("restored dataDir perm = %o (err=%v), want 0700", fi.Mode().Perm(), err)
		}
		if fi, err := os.Stat(filepath.Join(dataDir, "identity.pem")); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("restored identity.pem perm = %o (err=%v), want 0600", fi.Mode().Perm(), err)
		}
	}

	// Restart hub on restored dataDir: paired device list matches AND old token still works!
	th2, stopHub2 := startHubOnly(t, dataDir)
	defer stopHub2()
	th2.token = signIn.Token

	devs, err := hubv1connect.NewDeviceServiceClient(th2.client("")).ListDevices(th2.ctx, &hubv1.ListDevicesRequest{})
	if err != nil {
		t.Fatalf("ListDevices with old token after restore: %v", err)
	}
	if len(devs.Devices) != 1 || devs.Devices[0].Name != origDevs.Devices[0].Name || devs.Devices[0].Title != origDevs.Devices[0].Title {
		t.Fatalf("restored devices = %+v, want %+v", devs.Devices, origDevs.Devices)
	}

	// 6. Stop hub and verify --force moves existing non-empty dir aside to <DIR>.bak-<timestamp>.
	stopHub2()
	if err := hub.Restore(dataDir, archive, passphrase, true); err != nil {
		t.Fatalf("Restore --force: %v", err)
	}
	matches, err := filepath.Glob(dataDir + ".bak-*")
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected 1 backup dir matching %s.bak-*, got %v (err=%v)", dataDir, matches, err)
	}
}

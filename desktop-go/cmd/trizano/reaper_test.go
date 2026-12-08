package main

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/1molchuan/trizano/desktop-go/internal/desktop"
	"github.com/1molchuan/trizano/desktop-go/internal/forward"
	"github.com/1molchuan/trizano/desktop-go/internal/proxy"
	"github.com/1molchuan/trizano/desktop-go/internal/store"
)

type dirtyTestNative struct {
	reaper *windowReaper
}

func (dirtyTestNative) OpenExternal(string) error                 { return nil }
func (dirtyTestNative) OpenPath(string) error                     { return nil }
func (dirtyTestNative) ShowItemInFolder(string)                   {}
func (dirtyTestNative) OpenWith(string) error                     { return nil }
func (dirtyTestNative) SetBadge(uint32, uint32)                   {}
func (dirtyTestNative) Notify(string, string, string, bool) error { return nil }
func (dirtyTestNative) DismissNotification(string)                {}
func (dirtyTestNative) NotificationPermission() (desktop.NotificationPermission, error) {
	return desktop.PermissionGranted, nil
}
func (dirtyTestNative) RequestNotificationPermission() (desktop.NotificationPermission, error) {
	return desktop.PermissionGranted, nil
}
func (dirtyTestNative) FocusWindow()                 {}
func (d dirtyTestNative) SetDirty(dirty bool)        { d.reaper.SetDirty(dirty) }
func (dirtyTestNative) SetWindowButtonsTheme(string) {}
func (dirtyTestNative) SyncTrayWebURL(string)        {}

type dirtyTestStandalone struct{}

func (dirtyTestStandalone) Status(cfg store.StandaloneConfig) store.StandaloneStatus {
	return store.StandaloneStatus{Port: cfg.Port}
}
func (dirtyTestStandalone) Start(_ context.Context, port uint16, _ bool) (uint16, error) {
	return port, nil
}
func (dirtyTestStandalone) Stop()                                     {}
func (dirtyTestStandalone) StopNode(context.Context) error            { return nil }
func (dirtyTestStandalone) AutoApprove(context.Context, string) error { return nil }
func (dirtyTestStandalone) RunningTurns(context.Context) int          { return 0 }

func TestDirtyDelaysWindowDestroyUntilClean(t *testing.T) {
	origDelay := hideDestroyDelay
	hideDestroyDelay = 40 * time.Millisecond
	t.Cleanup(func() { hideDestroyDelay = origDelay })

	dir := t.TempDir()
	key, err := store.LoadOrCreateDeviceKey(filepath.Join(dir, "device_key.pem"))
	if err != nil {
		t.Fatalf("device key: %v", err)
	}
	hubs, err := store.LoadHubStore(filepath.Join(dir, "hubs.json"))
	if err != nil {
		t.Fatalf("hub store: %v", err)
	}

	destroyedCh := make(chan struct{}, 1)
	var destroyedCount atomic.Int32
	reaper := newWindowReaper(func() {
		destroyedCount.Add(1)
		destroyedCh <- struct{}{}
	})
	t.Cleanup(reaper.Stop)

	const secret = "dirty-test-secret"
	srv, err := proxy.Start(desktop.Runtime{
		Hubs:       hubs,
		DeviceKey:  key,
		Standalone: dirtyTestStandalone{},
		Forwards:   forward.New(),
		Secret:     secret,
		Native:     dirtyTestNative{reaper: reaper},
	})
	if err != nil {
		t.Fatalf("proxy.Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	postDirty := func(dirty bool) {
		t.Helper()
		payload := `{"dirty":false}`
		if dirty {
			payload = `{"dirty":true}`
		}
		req, err := http.NewRequest(http.MethodPost, srv.Origin()+"/_desktop/dirty", bytes.NewBufferString(payload))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(desktop.SecretHeader, secret)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST /_desktop/dirty: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST /_desktop/dirty status = %d, want 200", resp.StatusCode)
		}
	}

	// Report unsaved editor changes, then hide the window: must not destroy past hideDestroyDelay.
	postDirty(true)
	reaper.OnHidden()
	time.Sleep(hideDestroyDelay * 3)
	if n := destroyedCount.Load(); n != 0 {
		t.Fatalf("window destroyed %d time(s) while dirty", n)
	}

	// Clear dirty state: window must be destroyed once hideDestroyDelay elapses.
	postDirty(false)
	select {
	case <-destroyedCh:
	case <-time.After(time.Second):
		t.Fatal("window was not destroyed after dirty cleared")
	}
	if n := destroyedCount.Load(); n != 1 {
		t.Fatalf("destroyedCount = %d, want 1", n)
	}
}

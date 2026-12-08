package store

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

const vaultHubsJSON = `{
  "mode": "remote",
  "standalone": {"port": 47910, "listenAll": false},
  "activeId": "hub-1",
  "hubs": [{
    "id": "hub-1",
    "title": "Mac mini",
    "url": "https://entry-a.example.com",
    "deviceName": "devices/d1",
    "token": "tt1.remote",
    "key": "a2V5LWE=",
    "entries": [{"id": "e2", "title": "VPS", "origin": "https://entry-b.example.com", "key": "a2V5LWI="}],
    "current": 1
  }]
}`

func vaultAt(t *testing.T, hubsJSON, hubID string) (*Vault, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "hubs.json")
	if err := os.WriteFile(path, []byte(hubsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	hubs, err := LoadHubStore(path)
	if err != nil {
		t.Fatal(err)
	}
	key, err := LoadOrCreateDeviceKey(filepath.Join(dir, "device_key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	return NewVault(hubs, key, hubID), path
}

// TestVaultReadsHubsJSON reads a hub of hubs.json as the native client needs
// it: the group, its keys, the current entry, the ticket and the device.
func TestVaultReadsHubsJSON(t *testing.T) {
	v, _ := vaultAt(t, vaultHubsJSON, "hub-1")
	url, key, others, current, remote, err := v.Group()
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://entry-a.example.com" || key != "a2V5LWE=" || current != 1 || !remote {
		t.Fatalf("group %q %q %d %v", url, key, current, remote)
	}
	if len(others) != 1 || others[0].Origin != "https://entry-b.example.com" || string(others[0].PublicKey) != "key-b" {
		t.Fatalf("others %v", others)
	}
	if ticket, device, err := v.Ticket(); err != nil || ticket != "tt1.remote" || device != "devices/d1" {
		t.Fatalf("ticket %q for %q, %v", ticket, device, err)
	}

	standalone, _ := vaultAt(t, `{"mode":"standalone","standalone":{"port":47912,"deviceName":"devices/d0","token":"tt1.local"},"hubs":[]}`, StandaloneHubID)
	url, key, others, current, remote, err = standalone.Group()
	if err != nil {
		t.Fatal(err)
	}
	if url != "http://127.0.0.1:47912" || key != "" || len(others) != 0 || current != 0 || remote {
		t.Fatalf("standalone group %q %q %v %d %v", url, key, others, current, remote)
	}
	if ticket, device, _ := standalone.Ticket(); ticket != "tt1.local" || device != "devices/d0" {
		t.Fatalf("standalone ticket %q for %q", ticket, device)
	}
}

// TestVaultWritesHubsJSON has what the client writes back land in hubs.json,
// in the fields the file already had.
func TestVaultWritesHubsJSON(t *testing.T) {
	v, path := vaultAt(t, vaultHubsJSON, "hub-1")
	roster := []*hubv1.Entry{
		{Name: "entries/e2", Title: "VPS", Origin: "https://entry-b.example.com", PublicKey: []byte("key-b")},
		{Name: "entries/e3", Title: "Cloud", Origin: "https://entry-c.example.com", PublicKey: []byte("key-c")},
	}
	for _, err := range []error{
		v.SetTicket("tt1.renewed"),
		v.SetEntries(roster),
		v.SetCurrent("https://entry-c.example.com"),
		v.PinKey("https://entry-a.example.com", "a2V5LVo="),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got persistedConfig
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	hub := got.Hubs[0]
	if hub.Token != "tt1.renewed" || hub.DeviceName != "devices/d1" || hub.Key != "a2V5LVo=" || hub.Current != 2 {
		t.Fatalf("hub %+v", hub)
	}
	want := []EntryRef{
		{ID: "e2", Title: "VPS", Origin: "https://entry-b.example.com", Key: base64.StdEncoding.EncodeToString([]byte("key-b"))},
		{ID: "e3", Title: "Cloud", Origin: "https://entry-c.example.com", Key: base64.StdEncoding.EncodeToString([]byte("key-c"))},
	}
	if len(hub.Entries) != 2 || hub.Entries[0] != want[0] || hub.Entries[1] != want[1] {
		t.Fatalf("entries %+v", hub.Entries)
	}

	if err := v.SavePairing("https://entry-a.example.com", "a2V5LVk=", "tt1.paired", "devices/d9"); err != nil {
		t.Fatal(err)
	}
	if raw, err = os.ReadFile(path); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if hub = got.Hubs[0]; hub.Key != "a2V5LVk=" || hub.Token != "tt1.paired" || hub.DeviceName != "devices/d9" {
		t.Fatalf("paired hub %+v", hub)
	}
}

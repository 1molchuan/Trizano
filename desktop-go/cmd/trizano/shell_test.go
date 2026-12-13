package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1molchuan/trizano/desktop-go/internal/store"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/state"
)

func hubsOf(t *testing.T, json string) *store.HubStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hubs.json")
	if json != "" {
		if err := os.WriteFile(path, []byte(json), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hubs, err := store.LoadHubStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return hubs
}

// TestPlanOf: on launch the app enters the local endpoint when it was last in
// that mode, the remote hub it was last signed in to, and otherwise has the
// person pair with one; an upgrade from before modes, with a ticket, stays on
// its hub.
func TestPlanOf(t *testing.T) {
	remote := func(mode, token string) string {
		return `{"mode":"` + mode + `","activeId":"h1","hubs":[{"id":"h1","title":"h","url":"https://hub.example.com","token":"` + token + `","entries":[]}]}`
	}
	for _, c := range []struct {
		name string
		json string
		want startPlan
	}{
		{"new install", "", startPlan{kind: connectPage}},
		{"local", `{"mode":"standalone","standalone":{"port":47910}}`, startPlan{kind: localMode}},
		{"remote signed in", remote("remote", "tt1.x"), startPlan{kind: remoteMode, hubID: "h1"}},
		{"remote without a ticket", remote("remote", ""), startPlan{kind: connectPage}},
		{"before modes, with a ticket", remote("unset", "tt1.x"), startPlan{kind: remoteMode, hubID: "h1"}},
	} {
		if got := planOf(hubsOf(t, c.json)); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestSignedOutForgetsTicket: a hub that refuses this device is not entered
// again on launch.
func TestSignedOutForgetsTicket(t *testing.T) {
	hubs := hubsOf(t, `{"mode":"remote","activeId":"h1","hubs":[{"id":"h1","title":"h","url":"https://hub.example.com","token":"tt1.x","entries":[]}]}`)
	s := &shell{hubs: hubs}
	s.signedOut()
	if got := planOf(hubs); got.kind != connectPage {
		t.Errorf("after signing out: %+v", got)
	}
	if ticket, _, _ := hubs.HubAuth("h1"); ticket != "" {
		t.Errorf("the ticket stays: %q", ticket)
	}
}

type driven struct {
	opened []state.SessionKey
	left   int
}

func (d *driven) SetHub(h *client.Hub) {
	if h == nil {
		d.left++
	}
}
func (*driven) Status(string)                      {}
func (d *driven) OpenSession(key state.SessionKey) { d.opened = append(d.opened, key) }
func (*driven) OpenTerminal(string, string)        {}
func (*driven) Away(bool)                          {}

// TestNotificationClick: clicking a notification brings the window to the
// session its id names, also one that launched the app before the window had
// its view; an id that names none does nothing.
func TestNotificationClick(t *testing.T) {
	shown := 0
	s := &shell{show: func() { shown++ }}
	s3 := state.SessionKey{Node: "mac-mini", Session: "s3"}
	s9 := state.SessionKey{Node: "vps", Session: "s9"}

	s.onNotificationClick("mac-mini/sessions/s3")
	d := new(driven)
	s.attach(d)
	if shown != 1 || len(d.opened) != 1 || d.opened[0] != s3 {
		t.Fatalf("launched by the click: shown %d, opened %v", shown, d.opened)
	}
	s.onNotificationClick("vps/sessions/s9")
	s.onNotificationClick("trizano-test")
	if shown != 2 || len(d.opened) != 2 || d.opened[1] != s9 {
		t.Errorf("running: shown %d, opened %v", shown, d.opened)
	}
}

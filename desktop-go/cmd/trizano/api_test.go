package main

// What the client's screens ask of the shell, a test each:
//
//  1. Going from the local endpoint to a hub stops the endpoint only once the
//     hub answered; one that does not leaves the endpoint the app's mode; one
//     that does not know the device stops it too, and says so.
//  2. Hubs are saved by their address (a new name renames), forgotten one at a
//     time, and the last one stays.
//  3. Why the window was left for the connect screen is told to it once.
//  4. Signing out of the local endpoint forgets its ticket and leaves the
//     person at the connect screen, not signed in again at once.
//  5. A restart onto an update waits for the tasks, goes at once, or is
//     given up, as asked; with no update downloaded it says so.

import (
	"context"
	"errors"
	"testing"

	"github.com/1molchuan/trizano/desktop-go/internal/store"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/client"
)

const twoHubs = `{"mode":"standalone","standalone":{"port":47910,"token":"tt1.local"},"activeId":"h1","hubs":[
  {"id":"h1","title":"one","url":"https://one.example.com","entries":[]},
  {"id":"h2","title":"two","url":"https://two.example.com","entries":[]}]}`

// switcher is a shell whose hubs answer as connect says, counting the stops of
// the endpoint.
func switcher(t *testing.T, connect func(id string) (*client.Hub, error)) (*shell, *int) {
	stops := new(int)
	return &shell{
		hubs:      hubsOf(t, twoHubs),
		connect:   func(_ context.Context, id string) (*client.Hub, error) { return connect(id) },
		stopLocal: func() { *stops++ },
	}, stops
}

func TestSwitchFromLocalStopsItOnlyOnceTheHubAnswers(t *testing.T) {
	hub := &client.Hub{BaseURL: "https://two.example.com"}
	s, stops := switcher(t, func(id string) (*client.Hub, error) { return hub, nil })
	got, err := s.SwitchFromLocal(context.Background(), appshell.Target{ID: "h2"})
	if got != hub || err != nil || *stops != 1 {
		t.Errorf("answered: hub %v, err %v, stops %d", got, err, *stops)
	}

	s, stops = switcher(t, func(id string) (*client.Hub, error) {
		// The mode is the hub's while it is tried, as a hub that answers is entered.
		if err := s.hubs.SetMode(store.ModeRemote); err != nil {
			t.Fatal(err)
		}
		return nil, errors.New("connection refused")
	})
	got, err = s.SwitchFromLocal(context.Background(), appshell.Target{ID: "h2"})
	if got != nil || err == nil || *stops != 0 || s.hubs.Mode() != store.ModeStandalone {
		t.Errorf("refused: hub %v, err %v, stops %d, mode %q", got, err, *stops, s.hubs.Mode())
	}

	s, stops = switcher(t, func(id string) (*client.Hub, error) { return nil, appshell.ErrNotPaired })
	got, err = s.SwitchFromLocal(context.Background(), appshell.Target{ID: "h2"})
	if got != nil || !errors.Is(err, appshell.ErrNotPaired) || *stops != 1 {
		t.Errorf("not paired: hub %v, err %v, stops %d", got, err, *stops)
	}
}

func TestSwitchFromLocalToANewAddressKeepsTheHub(t *testing.T) {
	var entered string
	s, stops := switcher(t, func(id string) (*client.Hub, error) { entered = id; return &client.Hub{}, nil })
	if _, err := s.SwitchFromLocal(context.Background(), appshell.Target{Title: "three", URL: "https://three.example.com"}); err != nil {
		t.Fatal(err)
	}
	route, _ := s.hubs.ActiveRoute()
	if entered != route.HubID || entered == "h1" || entered == "h2" || *stops != 1 || route.Entries[0].Origin != "https://three.example.com" {
		t.Errorf("entered %q, active %+v, stops %d", entered, route, *stops)
	}
}

func TestHubsAreSavedByAddressAndOneStays(t *testing.T) {
	s := &shell{hubs: hubsOf(t, twoHubs)}
	same, err := s.Save("renamed", "https://one.example.com")
	if err != nil || same != "h1" {
		t.Fatalf("saved %q, %v", same, err)
	}
	snap := s.hubs.Snapshot(store.StandaloneStatus{}, "", "", "")
	if len(snap.Hubs) != 2 || snap.Hubs[0].Title != "renamed" || snap.Mode != store.ModeRemote || snap.ActiveID != "h1" {
		t.Errorf("after renaming: %+v", snap)
	}
	if err := s.Remove("h2"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("h1"); err == nil {
		t.Error("the last hub was forgotten")
	}
	if snap := s.hubs.Snapshot(store.StandaloneStatus{}, "", "", ""); len(snap.Hubs) != 1 {
		t.Errorf("hubs left: %+v", snap.Hubs)
	}
}

func TestWhyTheWindowWasLeftIsToldOnce(t *testing.T) {
	d := new(driven)
	s := &shell{window: d}
	s.Leave(appshell.ErrNotPaired)
	notice, failure := s.TakeReason()
	if notice != appshell.ErrNotPaired.Error() || failure != "" {
		t.Errorf("notice %q, failure %q", notice, failure)
	}
	s.Leave(errors.New("connection refused"))
	notice, failure = s.TakeReason()
	if notice != "" || failure != "connection refused" {
		t.Errorf("notice %q, failure %q", notice, failure)
	}
	if notice, failure = s.TakeReason(); notice != "" || failure != "" {
		t.Errorf("told twice: %q %q", notice, failure)
	}
	if d.left != 2 {
		t.Errorf("the window was left %d times", d.left)
	}
}

func TestSigningOutOfTheLocalEndpointLeavesTheConnectScreen(t *testing.T) {
	s := &shell{hubs: hubsOf(t, twoHubs)}
	// With no window, signing the endpoint in again would fail at once.
	s.signedOut()
	if ticket, _, _ := s.hubs.HubAuth(store.StandaloneHubID); ticket != "" {
		t.Errorf("the ticket stays: %q", ticket)
	}
}

func TestRestartOntoAnUpdate(t *testing.T) {
	var tasks pendingTasks
	tasks.n.Store(2)
	u, relaunched, _ := newTestUpdater(&tasks)
	if err := u.restart(appshell.RestartNow); err == nil {
		t.Error("restarted with no update downloaded")
	}
	u.installed = true
	if err := u.restart(appshell.RestartWhenIdle); err != nil || !u.pending() || u.waitingFor() != 2 || len(relaunched) != 0 {
		t.Errorf("waiting: %v, pending %v, tasks %d", err, u.pending(), u.waitingFor())
	}
	u.restart(appshell.RestartCancel)
	if u.pending() {
		t.Error("still waiting")
	}
	if err := u.restart(appshell.RestartNow); err != nil || len(relaunched) != 1 {
		t.Errorf("now: %v, %d restarts", err, len(relaunched))
	}
}

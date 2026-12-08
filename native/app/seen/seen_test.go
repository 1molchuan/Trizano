package seen

import (
	"testing"

	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestUnseenAfterNewActivityUntilOpened(t *testing.T) {
	st := store.NewMemory()
	key := state.SessionKey{Node: "n1", Session: "s1"}
	info := func(st nodev1.SessionState, rev uint64) *nodev1.Session { return &nodev1.Session{State: st, Rev: rev} }
	se := state.NewSession(key, info(nodev1.SessionState_SESSION_STATE_IDLE, 9))
	s := New(st)
	if s.Unseen(se) {
		t.Fatal("a session this device never opened is unseen")
	}
	s.Mark(key, 3)
	if !s.Unseen(se) {
		t.Fatal("a session finished after it was shown is seen")
	}
	if got, _ := st.Local.Get("trizano:seen:n1/s1"); got != "3" {
		t.Fatalf("stored %q", got)
	}
	if !New(st).Unseen(se) {
		t.Fatal("a restart forgot that the session is unseen")
	}
	se.Info.Set(info(nodev1.SessionState_SESSION_STATE_RUNNING, 9))
	if s.Unseen(se) {
		t.Fatal("a running session is unseen")
	}
	se.Info.Set(info(nodev1.SessionState_SESSION_STATE_IDLE, 9))
	s.Mark(key, 9)
	if s.Unseen(se) || New(st).Unseen(se) {
		t.Fatal("a session shown at its revision is unseen")
	}
	se.Info.Set(info(nodev1.SessionState_SESSION_STATE_IDLE, 10))
	if !s.Unseen(se) {
		t.Fatal("new activity left the session seen")
	}
}

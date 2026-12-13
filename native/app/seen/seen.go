// Package seen tells finished work nobody has looked at yet: lib/seen.ts.
//
// For each session this device opened it keeps the revision it last showed,
// under the localStorage key "trizano:seen:<node id>/<session id>" as the
// decimal text the web page writes, so both clients agree on what is read. A
// session that finished a turn since is unseen. A session this device never
// opened counts as seen, so old history is not flagged. Like the page's, the
// record has no limit and nothing is evicted: a session's key goes only when
// the store is cleared.
package seen

import (
	"strconv"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// mark is the revision a session was last shown at; ok is false before it was.
type mark struct {
	rev uint64
	ok  bool
}

// Seen is what this device has shown of its sessions.
type Seen struct {
	st    *store.Store
	marks map[state.SessionKey]*ui.Signal[mark]
}

// New makes the record on top of st.
func New(st *store.Store) *Seen {
	return &Seen{st: st, marks: map[state.SessionKey]*ui.Signal[mark]{}}
}

var (
	windowsMu sync.Mutex
	windows   = map[*ui.Context]*Seen{}
)

// Use returns the record of the window whose view is being made, dropped as
// the window closes.
func Use() *Seen {
	windowsMu.Lock()
	defer windowsMu.Unlock()
	c := ui.Current()
	if _, ok := windows[c]; !ok {
		windows[c] = New(store.Use())
		screen.OnClose(c, func() { windowsMu.Lock(); delete(windows, c); windowsMu.Unlock() })
	}
	return windows[c]
}

func storeKey(key state.SessionKey) string { return "trizano:seen:" + key.Node + "/" + key.Session }

// signal is the mark of a session, read from the store when first asked for.
func (s *Seen) signal(key state.SessionKey) *ui.Signal[mark] {
	sig, ok := s.marks[key]
	if !ok {
		var m mark
		if raw, found := s.st.Local.Get(storeKey(key)); found {
			// The store is input from outside: anything but a number is no mark.
			var err error
			m.rev, err = strconv.ParseUint(raw, 10, 64)
			m.ok = err == nil
		}
		sig = ui.NewSignal(m)
		s.marks[key] = sig
	}
	return sig
}

// Unseen reports whether the session finished a turn after this device last
// showed it. It binds to the session and to its mark alone.
func (s *Seen) Unseen(se *state.Session) bool {
	info, m := se.Info.Get(), s.signal(se.Key).Get()
	return info.GetState() == nodev1.SessionState_SESSION_STATE_IDLE && m.ok && info.GetRev() > m.rev
}

// Mark records that the session was shown at rev.
func (s *Seen) Mark(key state.SessionKey, rev uint64) {
	sig := s.signal(key)
	if m := sig.Peek(); m.ok && m.rev == rev {
		return
	}
	s.st.Local.Set(storeKey(key), strconv.FormatUint(rev, 10))
	sig.Set(mark{rev, true})
}

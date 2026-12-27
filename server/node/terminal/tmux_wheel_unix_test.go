//go:build !windows

package terminal

import (
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/store"
)

// memStore keeps terminal metadata as the node's database does.
type memStore struct {
	mu   sync.Mutex
	recs map[string]store.StoredTerminal
}

func (s *memStore) PutTerminal(rec store.StoredTerminal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs[rec.ID] = rec
	return nil
}

func (s *memStore) DeleteTerminal(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.recs, id)
	return nil
}

func (s *memStore) Terminals() ([]store.StoredTerminal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.StoredTerminal
	for _, rec := range s.recs {
		out = append(out, rec)
	}
	return out, nil
}

// tmuxTerminal is a shell in a real tmux, driven by what the web client sends.
type tmuxTerminal struct {
	t    *testing.T
	m    *Manager
	st   *memStore
	name string
	term *Terminal
}

func newTmuxManager(t *testing.T) (*Manager, *memStore) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	m, _ := newManager(t)
	st := &memStore{recs: make(map[string]store.StoredTerminal)}
	m.EnablePersistence(st, filepath.Join(t.TempDir(), "tmux.sock"))
	t.Cleanup(func() { _ = m.tmuxCmd("kill-server").Run() })
	return m, st
}

func newTmuxTerminal(t *testing.T) *tmuxTerminal {
	m, st := newTmuxManager(t)
	created, err := m.Create(Spec{Workspace: "workspaces/w", Dir: t.TempDir(), Size: &nodev1.TerminalSize{Cols: 80, Rows: 24}})
	if err != nil {
		t.Fatal(err)
	}
	if !created.Persistent || !created.WheelKeys {
		t.Fatalf("not a tmux terminal with the wheel's keys: %v", created)
	}
	tt := &tmuxTerminal{t: t, m: m, st: st, name: created.Name}
	tt.term, _ = m.Get(created.Name)
	return tt
}

func (tt *tmuxTerminal) send(input string) {
	tt.t.Helper()
	if err := tt.term.Write([]byte(input)); err != nil {
		tt.t.Fatal(err)
	}
}

func (tt *tmuxTerminal) tmux(args ...string) string {
	tt.t.Helper()
	out, err := tt.m.tmuxCmd(args...).Output()
	if err != nil {
		tt.t.Fatalf("tmux %q: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// scrolled is how many lines up in its history tmux shows, or "" at the prompt.
func (tt *tmuxTerminal) scrolled() string {
	tt.t.Helper()
	return tt.tmux("display-message", "-p", "-t", tt.term.tmuxSession, "#{scroll_position}")
}

func (tt *tmuxTerminal) screen() string {
	tt.t.Helper()
	return tt.tmux("capture-pane", "-p", "-t", tt.term.tmuxSession)
}

func (tt *tmuxTerminal) wait(what string, ok func() bool) {
	tt.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			tt.t.Fatalf("not %s: scrolled %q, screen:\n%s", what, tt.scrolled(), tt.screen())
		}
	}
}

func (tt *tmuxTerminal) waitScrolled(want string) {
	tt.t.Helper()
	tt.wait("scrolled to "+want, func() bool { return tt.scrolled() == want })
}

func (tt *tmuxTerminal) waitScreen(want string) {
	tt.t.Helper()
	tt.wait("showing "+want, func() bool { return strings.Contains(tt.screen(), want) })
}

func TestTmuxWheelScrollsHistory(t *testing.T) {
	tt := newTmuxTerminal(t)
	tt.send("seq 1 200; echo filled-$((6*7))\r")
	tt.waitScreen("filled-42")

	tt.send(strings.Repeat(wheelUpKey, 5))
	tt.waitScrolled("5")
	tt.send(strings.Repeat(wheelDownKey, 2))
	tt.waitScrolled("3")
	// Past the bottom it leaves the history, and stays at the prompt.
	tt.send(strings.Repeat(wheelDownKey, 6))
	tt.waitScrolled("")

	// Typing while scrolled up reaches the shell whole.
	tt.send(strings.Repeat(wheelUpKey, 5))
	tt.waitScrolled("5")
	tt.send(wheelEndKey + "echo typed-$((6*7))\r")
	tt.waitScreen("typed-42")
	if got := tt.scrolled(); got != "" {
		t.Errorf("still scrolled to %s after typing", got)
	}

	// At the prompt neither key shows up in the shell.
	tt.send(wheelDownKey + wheelEndKey + "echo clean-$((6*7))\r")
	tt.waitScreen("clean-42")
	if s := tt.screen(); strings.Contains(s, "900") || strings.Contains(s, "~") {
		t.Errorf("the wheel's keys reached the shell:\n%s", s)
	}
}

func TestTmuxWheelInFullScreenProgram(t *testing.T) {
	tt := newTmuxTerminal(t)
	// A stand-in for vim: on the alternate screen, showing the keys it gets.
	tt.send(`printf '\033[?1049h'; stty -icanon -echo; echo ready-$((6*7)); cat -v` + "\r")
	tt.waitScreen("ready-42")
	tt.send(wheelUpKey + wheelDownKey + wheelEndKey + "|")
	tt.waitScreen("^[[A^[[B|")
	if got := tt.scrolled(); got != "" {
		t.Errorf("tmux scrolled to %s instead", got)
	}
}

// TestTmuxMouseIsLeftToPrograms checks that tmux asks for no mouse of its
// own, which would keep the client from selecting text.
func TestTmuxMouseIsLeftToPrograms(t *testing.T) {
	tt := newTmuxTerminal(t)
	if got := tt.tmux("show-options", "-gv", "mouse"); got != "off" {
		t.Errorf("mouse %s", got)
	}
}

// TestTmuxWheelAfterRestart reattaches to a tmux an older build left without
// the bindings and with the mouse on.
func TestTmuxWheelAfterRestart(t *testing.T) {
	tt := newTmuxTerminal(t)
	tt.send("seq 1 200; echo filled-$((6*7))\r")
	tt.waitScreen("filled-42")
	tt.tmux("set-option", "-g", "mouse", "on", ";", "unbind-key", "-n", "User0", ";", "set-option", "-s", "-u", "user-keys")

	next := NewManager((&events{}).publish)
	t.Cleanup(next.Close)
	next.EnablePersistence(tt.st, tt.m.tmuxSocket)
	term, err := next.Get(tt.name)
	if err != nil {
		t.Fatal(err)
	}
	if !term.proto().WheelKeys {
		t.Fatal("no wheel keys after the restart")
	}
	tt.m, tt.term = next, term
	if got := tt.tmux("show-options", "-gv", "mouse"); got != "off" {
		t.Errorf("mouse %s after the restart", got)
	}
	tt.send(strings.Repeat(wheelUpKey, 3))
	tt.waitScrolled("3")
}

// TestNoWheelKeysWhenTmuxRefuses stands in for a tmux before 3.0.
func TestNoWheelKeysWhenTmuxRefuses(t *testing.T) {
	m, _ := newManager(t)
	m.tmuxBin = "false"
	if m.bindTmuxWheel() {
		t.Error("reported as bound")
	}
}

package main

// Quitting with edits that are not saved, a test each:
//
//  1. A quit with edits not saved asks first: a refusal keeps the app, shows
//     the window and takes back the tray's "quit"; a yes goes on.
//  2. A quit with nothing unsaved asks nothing.
//  3. Closing the main window hides it and asks nothing, edits or not, with a
//     tray or without one; while the app quits it closes.
//  4. A restart that waits for the tasks does not go while edits are not
//     saved; it stays waiting.

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// quitter is a shell that asks whether to discard edits, which the person
// answers as yes says, and counts how often it was asked and the window shown.
func quitter(yes bool) (s *shell, asked, shown *int) {
	asked, shown = new(int), new(int)
	s = &shell{
		show:    func() { *shown++ },
		discard: func() bool { *asked++; return yes },
	}
	s.unsaved.Store(true)
	return s, asked, shown
}

func TestQuitWithEditsAsksFirst(t *testing.T) {
	s, asked, shown := quitter(false)
	s.explicitQuit.Store(true)
	e := new(mygo.QuitEvent)
	s.beforeQuit(e)
	if *asked != 1 || !e.DefaultPrevented() || s.quitting || *shown != 1 || s.explicitQuit.Load() {
		t.Errorf("refused: asked %d, prevented %v, quitting %v, shown %d, explicit %v",
			*asked, e.DefaultPrevented(), s.quitting, *shown, s.explicitQuit.Load())
	}

	s, asked, shown = quitter(true)
	e = new(mygo.QuitEvent)
	s.beforeQuit(e)
	if *asked != 1 || e.DefaultPrevented() || !s.quitting || *shown != 0 {
		t.Errorf("agreed: asked %d, prevented %v, quitting %v, shown %d", *asked, e.DefaultPrevented(), s.quitting, *shown)
	}
}

func TestQuitWithNothingUnsavedAsksNothing(t *testing.T) {
	s, asked, _ := quitter(false)
	s.unsaved.Store(false)
	e := new(mygo.QuitEvent)
	s.beforeQuit(e)
	if *asked != 0 || e.DefaultPrevented() || !s.quitting {
		t.Errorf("asked %d, prevented %v, quitting %v", *asked, e.DefaultPrevented(), s.quitting)
	}
}

func TestClosingTheWindowHidesItWithOrWithoutATray(t *testing.T) {
	for _, tray := range []*mygo.Tray{new(mygo.Tray), nil} {
		s, asked, _ := quitter(false)
		s.tray = tray
		hidden := 0
		e := new(mygo.CloseEvent)
		s.closeMain(e, func() { hidden++ })
		if *asked != 0 || !e.DefaultPrevented() || hidden != 1 {
			t.Errorf("tray %v: asked %d, prevented %v, hidden %d", tray != nil, *asked, e.DefaultPrevented(), hidden)
		}
	}
	s, _, _ := quitter(false)
	s.quitting = true
	e := new(mygo.CloseEvent)
	s.closeMain(e, func() { t.Error("hidden while quitting") })
	if e.DefaultPrevented() {
		t.Error("the window was kept while the app quits")
	}
}

func TestRestartThatWaitsKeepsEditsNotSaved(t *testing.T) {
	var tasks pendingTasks
	tasks.n.Store(1)
	tasks.unsaved.Store(true)
	u, relaunched, _ := newTestUpdater(&tasks)
	u.startWaitRestart(1)
	tasks.n.Store(0)
	select {
	case <-relaunched:
		t.Fatal("restarted over edits that are not saved")
	case <-time.After(30 * time.Millisecond):
	}
	if !u.pending() {
		t.Error("gave up waiting")
	}
}

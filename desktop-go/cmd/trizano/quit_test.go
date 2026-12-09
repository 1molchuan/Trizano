package main

// Quitting with edits that are not saved, a test each:
//
//  1. A quit with edits not saved asks first: a refusal keeps the app, shows
//     the window and takes back the tray's "quit"; quitting without saving
//     goes on (TestQuitWithEditsAsksFirst).
//  2. "Save all, then quit" has the window save them, and quits once they
//     are saved (TestQuitSavingFirstQuitsOnceEverythingIsSaved); with a file
//     that could not be saved the app stays, shows the window and names the
//     file (TestQuitSavingFirstStaysWhereAFileCannotBeSaved).
//  3. A quit with nothing unsaved asks nothing.
//  4. Closing the main window hides it and asks nothing, edits or not, with a
//     tray or without one; while the app quits it closes.
//  5. A restart that waits for the tasks does not go while edits are not
//     saved; it stays waiting.

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// quitter is a shell that asks what to do with edits, which the person answers
// as answer says, and counts how often it was asked and the window shown. The
// window saves with save, which says the files it could not save; quit and
// the list of files that failed are recorded.
type quitter struct {
	*shell
	asked, shown, quits int
	failed              []string
}

func newQuitter(answer quitAnswer, save func() []string) *quitter {
	q := &quitter{}
	q.shell = &shell{
		show:       func() { q.shown++ },
		ask:        func() quitAnswer { q.asked++; return answer },
		saveAll:    func(done func([]string)) { done(save()) },
		saveFailed: func(unsaved []string) { q.failed = unsaved },
		quit:       func() { q.quits++ },
	}
	q.unsaved.Store(true)
	return q
}

func TestQuitWithEditsAsksFirst(t *testing.T) {
	q := newQuitter(quitCancel, nil)
	q.explicitQuit.Store(true)
	e := new(mygo.QuitEvent)
	q.beforeQuit(e)
	if q.asked != 1 || !e.DefaultPrevented() || q.quitting || q.shown != 1 || q.explicitQuit.Load() {
		t.Errorf("refused: asked %d, prevented %v, quitting %v, shown %d, explicit %v",
			q.asked, e.DefaultPrevented(), q.quitting, q.shown, q.explicitQuit.Load())
	}

	q = newQuitter(quitDiscard, nil)
	e = new(mygo.QuitEvent)
	q.beforeQuit(e)
	if q.asked != 1 || e.DefaultPrevented() || !q.quitting || q.shown != 0 {
		t.Errorf("discarded: asked %d, prevented %v, quitting %v, shown %d", q.asked, e.DefaultPrevented(), q.quitting, q.shown)
	}
}

func TestQuitSavingFirstQuitsOnceEverythingIsSaved(t *testing.T) {
	q := newQuitter(quitSave, func() []string { return nil })
	q.explicitQuit.Store(true)
	e := new(mygo.QuitEvent)
	q.beforeQuit(e)
	if !e.DefaultPrevented() || q.quits != 1 || len(q.failed) != 0 || !q.explicitQuit.Load() {
		t.Errorf("saved: prevented %v, quits %d, failed %v, explicit %v", e.DefaultPrevented(), q.quits, q.failed, q.explicitQuit.Load())
	}
}

func TestQuitSavingFirstStaysWhereAFileCannotBeSaved(t *testing.T) {
	q := newQuitter(quitSave, func() []string { return []string{"src/a.go", "b.md"} })
	q.explicitQuit.Store(true)
	e := new(mygo.QuitEvent)
	q.beforeQuit(e)
	if !e.DefaultPrevented() || q.quits != 0 || q.quitting || q.explicitQuit.Load() || q.shown != 1 || !slices.Equal(q.failed, []string{"src/a.go", "b.md"}) {
		t.Errorf("unsaved: prevented %v, quits %d, quitting %v, explicit %v, shown %d, failed %v",
			e.DefaultPrevented(), q.quits, q.quitting, q.explicitQuit.Load(), q.shown, q.failed)
	}
}

func TestQuitWithNothingUnsavedAsksNothing(t *testing.T) {
	q := newQuitter(quitCancel, nil)
	q.unsaved.Store(false)
	e := new(mygo.QuitEvent)
	q.beforeQuit(e)
	if q.asked != 0 || e.DefaultPrevented() || !q.quitting {
		t.Errorf("asked %d, prevented %v, quitting %v", q.asked, e.DefaultPrevented(), q.quitting)
	}
}

func TestClosingTheWindowHidesItWithOrWithoutATray(t *testing.T) {
	for _, tray := range []*mygo.Tray{new(mygo.Tray), nil} {
		q := newQuitter(quitCancel, nil)
		q.tray = tray
		hidden := 0
		e := new(mygo.CloseEvent)
		q.closeMain(e, func() { hidden++ })
		if q.asked != 0 || !e.DefaultPrevented() || hidden != 1 {
			t.Errorf("tray %v: asked %d, prevented %v, hidden %d", tray != nil, q.asked, e.DefaultPrevented(), hidden)
		}
	}
	q := newQuitter(quitCancel, nil)
	q.quitting = true
	e := new(mygo.CloseEvent)
	q.closeMain(e, func() { t.Error("hidden while quitting") })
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

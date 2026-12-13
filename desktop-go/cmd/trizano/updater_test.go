package main

import (
	"sync/atomic"
	"testing"
	"time"
)

// pendingTasks is the tasks the local endpoint has, which the test ends.
type pendingTasks struct {
	n atomic.Int32
	// unsaved says an editor has edits that are not saved.
	unsaved atomic.Bool
}

func newTestUpdater(tasks *pendingTasks) (u *shellUpdater, relaunched chan struct{}, changes *atomic.Int32) {
	relaunched, changes = make(chan struct{}, 4), new(atomic.Int32)
	return &shellUpdater{
		local:    func() bool { return true },
		turns:    func() int { return int(tasks.n.Load()) },
		unsaved:  tasks.unsaved.Load,
		poll:     time.Millisecond,
		relaunch: func() { relaunched <- struct{}{} },
		changed:  func() { changes.Add(1) },
	}, relaunched, changes
}

// TestRestartWaitsForTasks: a restart that waits for the tasks goes as the last
// one ends, and tells the menus how many are left meanwhile.
func TestRestartWaitsForTasks(t *testing.T) {
	var tasks pendingTasks
	tasks.n.Store(2)
	u, relaunched, changes := newTestUpdater(&tasks)
	u.startWaitRestart(2)
	if !u.pending() {
		t.Fatal("not waiting")
	}
	tasks.n.Store(1)
	select {
	case <-relaunched:
		t.Fatal("restarted with a task left")
	case <-time.After(30 * time.Millisecond):
	}
	if u.waitingFor() != 1 || changes.Load() < 2 {
		t.Errorf("the menus were told %d times, %d tasks left", changes.Load(), u.waitingFor())
	}
	tasks.n.Store(0)
	select {
	case <-relaunched:
	case <-time.After(time.Second):
		t.Fatal("did not restart as the tasks ended")
	}
	if u.pending() {
		t.Error("still waiting after the restart")
	}
}

// TestCancelledRestartDoesNotHappen: cancelling the wait leaves the tasks to end
// without a restart.
func TestCancelledRestartDoesNotHappen(t *testing.T) {
	var tasks pendingTasks
	tasks.n.Store(1)
	u, relaunched, _ := newTestUpdater(&tasks)
	u.startWaitRestart(1)
	u.cancelPendingRestart()
	tasks.n.Store(0)
	select {
	case <-relaunched:
		t.Fatal("restarted after the wait was cancelled")
	case <-time.After(30 * time.Millisecond):
	}
	if u.pending() {
		t.Error("still waiting")
	}
}

// TestRestartNowTakesTheWaitAway: restarting at once, as the dialog's first
// choice does, ends a wait that was on.
func TestRestartNowTakesTheWaitAway(t *testing.T) {
	var tasks pendingTasks
	tasks.n.Store(3)
	u, relaunched, _ := newTestUpdater(&tasks)
	u.startWaitRestart(3)
	u.forceRelaunch()
	<-relaunched
	if u.pending() || !u.relaunchConfirmed {
		t.Errorf("waiting %v, confirmed %v", u.pending(), u.relaunchConfirmed)
	}
}

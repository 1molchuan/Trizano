package main

import (
	"sync"
	"time"
)

// hideDestroyDelay waits 3 minutes in tray before destroying the WebView (~330 MB)
// so quick hide/reopen cycles avoid reload overhead while idle tray stays lightweight.
var hideDestroyDelay = 3 * time.Minute

// windowReaper destroys a hidden window once it stays hidden for hideDestroyDelay
// without any unsaved editor changes reported via /_desktop/dirty.
type windowReaper struct {
	destroy func()

	mu     sync.Mutex
	hidden bool
	dirty  bool
	gen    uint64
	timer  *time.Timer
}

func newWindowReaper(destroy func()) *windowReaper {
	return &windowReaper{destroy: destroy}
}

func (r *windowReaper) OnHidden() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hidden = true
	r.rescheduleLocked()
}

func (r *windowReaper) OnShown() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hidden = false
	r.stopTimerLocked()
}

func (r *windowReaper) SetDirty(dirty bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dirty == dirty {
		return
	}
	r.dirty = dirty
	r.rescheduleLocked()
}

func (r *windowReaper) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hidden = false
	r.stopTimerLocked()
}

func (r *windowReaper) rescheduleLocked() {
	r.stopTimerLocked()
	if !r.hidden || r.dirty {
		return
	}
	gen := r.gen
	r.timer = time.AfterFunc(hideDestroyDelay, func() {
		r.mu.Lock()
		if r.gen != gen || !r.hidden || r.dirty {
			r.mu.Unlock()
			return
		}
		r.hidden = false
		r.dirty = false
		r.timer = nil
		r.mu.Unlock()
		r.destroy()
	})
}

func (r *windowReaper) stopTimerLocked() {
	r.gen++
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
}

package lsp

import (
	"sync"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// outbox holds the events of a lease until its stream sends them. An event
// with a key replaces the one waiting with the same key, so a slow client
// gets the latest status of each server and diagnostics of each path
// rather than all of them.
type outbox struct {
	mu    sync.Mutex
	queue []*nodev1.WatchLanguageResponse
	keys  map[string]int
	ready chan struct{}
}

func newOutbox() *outbox {
	return &outbox{keys: make(map[string]int), ready: make(chan struct{}, 1)}
}

func (o *outbox) push(ev *nodev1.WatchLanguageResponse, key string) {
	o.mu.Lock()
	if i, ok := o.keys[key]; ok && key != "" {
		o.queue[i] = ev
	} else {
		if key != "" {
			o.keys[key] = len(o.queue)
		}
		o.queue = append(o.queue, ev)
	}
	o.mu.Unlock()
	select {
	case o.ready <- struct{}{}:
	default:
	}
}

func (o *outbox) take() []*nodev1.WatchLanguageResponse {
	o.mu.Lock()
	defer o.mu.Unlock()
	q := o.queue
	o.queue = nil
	clear(o.keys)
	return q
}

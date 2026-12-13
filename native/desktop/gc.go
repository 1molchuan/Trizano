//go:build !js

package desktop

import (
	"runtime"
	"runtime/debug"
	"runtime/metrics"
)

const (
	// minHeadroom is the least the heap may grow past the live data before a
	// collection: a small heap collects often, at a cost that no one sees,
	// for it is cheap, but not every few milliseconds.
	minHeadroom = 8 << 20
	// maxPercent is Go's own default, for a heap too small to need less.
	maxPercent = 100
	// minPercent lets the heap of a large model grow by half before it is
	// collected: a window with a lot of data gets no smaller a share of its
	// memory back, only a share that does not grow with the data the way the
	// default's whole copy does.
	minPercent = 50
	// limitPad is what the soft limit allows beyond twice the live data: the
	// stacks, the runtime's tables and a burst of garbage, which a collection
	// comes sooner for rather than let the process grow.
	limitPad = 64 << 20
)

// gcParams are the collector's settings for a heap of live bytes of data:
// the growth that triggers a collection, as a percent of it, the larger the
// less data there is (at least minHeadroom whole), and the soft limit that
// makes it collect and give memory back before the process passes it.
func gcParams(live uint64) (percent int, limit int64) {
	headroom := max(live/2, minHeadroom)
	percent = int(min(max(headroom*100/max(live, 1), minPercent), maxPercent))
	return percent, int64(2*live + limitPad)
}

// tuneGC sets the collector's settings from the live data, and sets them
// again after every collection, which a finalizer on an object of no use
// learns of; the settings follow the model as it grows and shrinks.
func tuneGC() {
	retune()
	armTuner()
	go releaseWhenQuiet()
}

// tuner holds a pointer: the allocator packs small objects without one, whose finalizers may never run.
type tuner struct{ p *int }

func armTuner() {
	runtime.SetFinalizer(new(tuner), func(*tuner) {
		retune()
		armTuner()
	})
}

func retune() {
	live := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
	metrics.Read(live)
	percent, limit := gcParams(live[0].Value.Uint64())
	debug.SetGCPercent(percent)
	debug.SetMemoryLimit(limit)
}

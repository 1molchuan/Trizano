//go:build !js

package desktop

import (
	"runtime/debug"
	"runtime/metrics"
	"time"
)

const (
	// quietTick is how often the program looks whether it is quiet.
	quietTick = 15 * time.Second
	// quietAlloc is the most it allocates in a tick and is still quiet: about
	// a megabyte a second; a window showing a session at work allocates a
	// tenth of that, a window being scrolled or typed in many times over.
	quietAlloc = 16 << 20
	// freeFloor is the heap that is worth giving back: what the collector
	// keeps for the next cycle's allocations (its headroom, minHeadroom) is
	// faulted in again by the next burst in a millisecond or two, which is
	// worth the megabytes that sit there while the program does nothing.
	freeFloor = 4 << 20
)

// releaseWhenQuiet gives the heap the program no longer uses back to the
// system whenever it has been quiet for a tick: the collector's own return
// is slow, and a window that was busy (a long timeline, a file opened and
// closed) is then still holding what it needed at its busiest.
func releaseWhenQuiet() {
	samples := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}}
	var last uint64
	for range time.Tick(quietTick) {
		metrics.Read(samples)
		allocated := samples[0].Value.Uint64()
		if allocated-last < quietAlloc {
			if reclaimable() > freeFloor {
				debug.FreeOSMemory()
			}
			trimNative()
		}
		last = allocated
	}
}

// reclaimable is what a collection would give the system back: the heap's
// free pages, and what was allocated since the last collection, all of it
// dead at most. Free pages alone wait for a collection, which a quiet
// program does not run but every two minutes: after a burst the heap holds
// its garbage, and the room the collector keeps for more, till then.
func reclaimable() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/heap/free:bytes"}, {Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"}}
	metrics.Read(s)
	free, objects, live := s[0].Value.Uint64(), s[1].Value.Uint64(), s[2].Value.Uint64()
	return free + objects - min(live, objects)
}

// release gives back to the system what the heaps, Go's and the C
// libraries', do not use.
func release() {
	debug.FreeOSMemory()
	trimNative()
}

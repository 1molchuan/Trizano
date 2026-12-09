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
	// a megabyte a second, which a window that only blinks a caret or turns
	// a spinner allocates, a window being scrolled or typed in many times over.
	quietAlloc = 16 << 20
	// freeFloor is the free heap that is worth giving back: what the collector
	// keeps for the next cycle's allocations (its headroom, minHeadroom) is
	// faulted in again by the next burst in a millisecond or two, which is
	// worth the megabytes that sit there while the program does nothing.
	freeFloor = 4 << 20
)

// releaseWhenQuiet gives the free heap back to the system whenever the
// program has been quiet for a tick: the collector's own return is slow,
// and a window that was busy (a long timeline, a file opened and closed) is
// then still holding what it needed at its busiest.
func releaseWhenQuiet() {
	samples := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}, {Name: "/memory/classes/heap/free:bytes"}}
	var last uint64
	for range time.Tick(quietTick) {
		metrics.Read(samples)
		allocated, free := samples[0].Value.Uint64(), samples[1].Value.Uint64()
		if allocated-last < quietAlloc {
			if free > freeFloor {
				debug.FreeOSMemory()
			}
			trimNative()
		}
		last = allocated
	}
}

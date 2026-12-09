//go:build !js

package desktop

import "testing"

func TestGCParamsFollowTheLiveHeap(t *testing.T) {
	const mib = 1 << 20
	for _, c := range []struct {
		live    uint64
		percent int
		limit   int64
	}{
		// Little data: the default's growth, which is under minHeadroom.
		{2 * mib, 100, 68 * mib},
		// Where half of it is minHeadroom, and past it, half of it.
		{16 * mib, 50, 96 * mib},
		{300 * mib, 50, 664 * mib},
	} {
		if p, l := gcParams(c.live); p != c.percent || l != c.limit {
			t.Errorf("gcParams(%d MiB) = %d, %d MiB; want %d, %d MiB", c.live/mib, p, l/mib, c.percent, c.limit/mib)
		}
	}
}

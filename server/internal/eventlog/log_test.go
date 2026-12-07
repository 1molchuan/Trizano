package eventlog

import (
	"testing"
	"time"
)

type ev struct{ seq uint64 }

// one counts every event as a byte, so the byte limit counts events.
func one(ev) int { return 1 }

func appendN(l *Log[ev], n int) []uint64 {
	var seqs []uint64
	for range n {
		seqs = append(seqs, l.Append(func(seq uint64) ev { return ev{seq} }).seq)
	}
	return seqs
}

func TestResumeReplaysBacklog(t *testing.T) {
	l := New[ev](100, time.Hour, one)
	seqs := appendN(l, 5)

	sub := l.Subscribe(seqs[1], l.Boot())
	defer sub.Close()
	if !sub.Resumed || len(sub.Backlog) != 3 || sub.Backlog[0].seq != seqs[2] || sub.Head != seqs[4] {
		t.Fatalf("sub %+v", sub)
	}
	next := appendN(l, 1)[0]
	if got := <-sub.C(); got.seq != next {
		t.Fatalf("live event seq %d, want %d", got.seq, next)
	}
}

func TestOtherBootIsNotResumed(t *testing.T) {
	l := New[ev](100, time.Hour, one)
	seqs := appendN(l, 3)
	// The seq lies within the window, but was issued by another process start.
	sub := l.Subscribe(seqs[1], New[ev](100, time.Hour, one).Boot())
	defer sub.Close()
	if sub.Resumed || len(sub.Backlog) != 0 {
		t.Fatalf("sub %+v", sub)
	}
}

func TestResumeAtHeadHasEmptyBacklog(t *testing.T) {
	l := New[ev](100, time.Hour, one)
	appendN(l, 3)
	sub := l.Subscribe(l.Head(), l.Boot())
	defer sub.Close()
	if !sub.Resumed || len(sub.Backlog) != 0 {
		t.Fatalf("sub %+v", sub)
	}
}

func TestPrunedSinceIsNotResumed(t *testing.T) {
	l := New[ev](2, time.Hour, one)
	seqs := appendN(l, 5)
	sub := l.Subscribe(seqs[0], l.Boot())
	defer sub.Close()
	if sub.Resumed {
		t.Fatal("resumed past pruned events")
	}
	sub2 := l.Subscribe(seqs[2], l.Boot())
	defer sub2.Close()
	if !sub2.Resumed {
		t.Fatal("not resumed although the next event is kept")
	}
}

func TestKeepsEventsWithinBytes(t *testing.T) {
	l := New[ev](10, time.Hour, func(e ev) int { return 4 })
	seqs := appendN(l, 4)
	if sub := l.Subscribe(seqs[1], l.Boot()); !sub.Resumed || len(sub.Backlog) != 2 {
		t.Fatalf("after %d: %+v", seqs[1], sub)
	}
	if sub := l.Subscribe(seqs[0], l.Boot()); sub.Resumed {
		t.Fatal("resumed past an event over the limit")
	}
}

func TestOldEventsArePruned(t *testing.T) {
	l := New[ev](100, 0, one)
	seqs := appendN(l, 3)
	if sub := l.Subscribe(seqs[1], l.Boot()); sub.Resumed {
		t.Fatal("resumed past events older than the age limit")
	}
}

func TestZeroAndForeignSinceAreNotResumed(t *testing.T) {
	l := New[ev](100, time.Hour, one)
	appendN(l, 2)
	for _, since := range []uint64{0, l.Head() + 10} {
		sub := l.Subscribe(since, l.Boot())
		sub.Close()
		if sub.Resumed {
			t.Fatalf("since %d resumed", since)
		}
	}
}

func TestSlowSubscriberOverflows(t *testing.T) {
	l := New[ev](10, time.Hour, one)
	sub := l.Subscribe(0, l.Boot())
	appendN(l, subscriberBuffer+1)
	select {
	case <-sub.Done():
	default:
		t.Fatal("subscription still open")
	}
	if sub.Err() != ErrOverflow {
		t.Fatalf("err %v", sub.Err())
	}
}

func TestPruneClearsDroppedSlots(t *testing.T) {
	type ptrEv struct {
		seq uint64
		p   *int
	}
	l := New[ptrEv](10, time.Hour, func(ptrEv) int { return 1 })
	for i := range 3 {
		v := i + 1
		l.Append(func(seq uint64) ptrEv { return ptrEv{seq: seq, p: &v} })
	}
	l.mu.Lock()
	backing := l.buf
	l.buf[0].at = time.Now().Add(-2 * time.Hour)
	l.mu.Unlock()

	sub := l.Subscribe(0, l.Boot())
	sub.Close()

	if backing[0] != (entry[ptrEv]{}) {
		t.Fatalf("dropped slot not cleared: %+v", backing[0])
	}
	if backing[1].data.p == nil || backing[2].data.p == nil {
		t.Fatalf("retained slots unexpectedly cleared: %+v", backing[1:])
	}
}

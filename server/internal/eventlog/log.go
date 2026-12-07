// Package eventlog keeps the recent events of a stream so watchers that
// reconnect can resume from the last seq they applied.
package eventlog

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"
)

// ErrOverflow ends a subscription whose watcher fell too far behind. The
// watcher reconnects with the last seq it applied and is replayed from there.
var ErrOverflow = errors.New("eventlog: watcher fell behind")

const subscriberBuffer = 1024

type entry[E any] struct {
	seq  uint64
	at   time.Time
	size int
	data E
}

// Log assigns strictly increasing seqs to events, keeps the most recent ones
// and fans every new event out to its subscribers.
type Log[E any] struct {
	maxBytes int
	maxAge   time.Duration
	size     func(E) int
	boot     string

	mu    sync.Mutex
	next  uint64
	buf   []entry[E]
	bytes int
	subs  map[*Sub[E]]struct{}
}

// New returns a log that keeps the most recent events up to maxBytes in all,
// as size measures them, and none older than maxAge. Seqs start at the
// current time in microseconds, so a restarted process always issues seqs
// above those of its previous run, and the log gets a random boot.
func New[E any](maxBytes int, maxAge time.Duration, size func(E) int) *Log[E] {
	return &Log[E]{
		maxBytes: maxBytes,
		maxAge:   maxAge,
		size:     size,
		boot:     rand.Text(),
		next:     uint64(time.Now().UnixMicro()),
		subs:     make(map[*Sub[E]]struct{}),
	}
}

// Append stores the event that build returns for the next seq and delivers it
// to every subscriber.
func (l *Log[E]) Append(build func(seq uint64) E) E {
	l.mu.Lock()
	defer l.mu.Unlock()
	seq := l.next
	l.next++
	data := build(seq)
	now := time.Now()
	size := l.size(data)
	l.buf = append(l.buf, entry[E]{seq: seq, at: now, size: size, data: data})
	l.bytes += size
	l.prune(now)
	for sub := range l.subs {
		select {
		case sub.c <- data:
		default:
			sub.end(ErrOverflow)
			delete(l.subs, sub)
		}
	}
	return data
}

// Boot tells this log from those of other process starts: a seq resumes only
// within its boot.
func (l *Log[E]) Boot() string { return l.boot }

// Head is the seq of the last event appended.
func (l *Log[E]) Head() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.next - 1
}

// Subscribe starts a subscription to every event appended from now on.
// When since is of this log's boot and the events after it are still kept,
// the subscription is Resumed and its Backlog holds them; otherwise, or when
// since is 0, the caller starts over from Head.
func (l *Log[E]) Subscribe(since uint64, boot string) *Sub[E] {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(time.Now())
	sub := &Sub[E]{log: l, c: make(chan E, subscriberBuffer), done: make(chan struct{}), Head: l.next - 1}
	switch {
	case boot != l.boot || since == 0 || since > sub.Head:
	case len(l.buf) == 0:
		sub.Resumed = since == sub.Head
	default:
		sub.Resumed = since+1 >= l.buf[0].seq
	}
	if sub.Resumed {
		for _, e := range l.buf {
			if e.seq > since {
				sub.Backlog = append(sub.Backlog, e.data)
			}
		}
	}
	l.subs[sub] = struct{}{}
	return sub
}

func (l *Log[E]) prune(now time.Time) {
	drop := 0
	for drop < len(l.buf) && (l.bytes > l.maxBytes || now.Sub(l.buf[drop].at) > l.maxAge) {
		l.bytes -= l.buf[drop].size
		drop++
	}
	if drop == 0 {
		return
	}
	clear(l.buf[:drop])
	l.buf = l.buf[drop:]
}

// Sub receives the events appended after it was created.
type Sub[E any] struct {
	// Head is the seq of the last event appended before the subscription.
	Head uint64
	// Resumed tells whether Backlog holds every event after the requested seq.
	Resumed bool
	Backlog []E

	log  *Log[E]
	c    chan E
	done chan struct{}
	once sync.Once
	err  error
}

// C delivers events in seq order.
func (s *Sub[E]) C() <-chan E { return s.c }

// Done is closed when the subscription ends; Err tells why.
func (s *Sub[E]) Done() <-chan struct{} { return s.done }

func (s *Sub[E]) Err() error { return s.err }

// Close ends the subscription.
func (s *Sub[E]) Close() {
	s.log.mu.Lock()
	delete(s.log.subs, s)
	s.log.mu.Unlock()
	s.end(nil)
}

func (s *Sub[E]) end(err error) {
	s.once.Do(func() {
		s.err = err
		close(s.done)
	})
}

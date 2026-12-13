package model

import (
	"testing"
	"testing/synctest"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func archived(title string) *nodev1.Session {
	return &nodev1.Session{Name: "sessions/" + title, Title: title}
}

func newUndo() *Undo { return NewUndo(func(f func()) { f() }) }

func title(u *Undo) string {
	if p := u.Pending.Peek(); p != nil {
		return p.Session.Title
	}
	return ""
}

func TestUndoOffersTheUndoForUndoDuration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUndo()
		u.Offer("local", archived("a"))
		if p := u.Pending.Peek(); p == nil || p.Node != "local" || p.Session.Title != "a" {
			t.Fatalf("pending %v", p)
		}
		time.Sleep(UndoDuration - time.Millisecond)
		synctest.Wait()
		if u.Pending.Peek() == nil {
			t.Fatal("offer ended early")
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		if u.Pending.Peek() != nil {
			t.Fatal("offer outlasted UndoDuration")
		}
	})
}

func TestUndoReplacesAnOlderOfferWhoseTimerThenLeavesTheNewerOneBe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUndo()
		u.Offer("local", archived("a"))
		time.Sleep(UndoDuration - 500*time.Millisecond)
		u.Offer("local", archived("b"))
		time.Sleep(500 * time.Millisecond)
		synctest.Wait()
		if title(u) != "b" {
			t.Fatalf("pending %q", title(u))
		}
		time.Sleep(UndoDuration - 500*time.Millisecond)
		synctest.Wait()
		if u.Pending.Peek() != nil {
			t.Fatal("newer offer outlasted its time")
		}
	})
}

func TestUndoIsTakenOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUndo()
		u.Offer("local", archived("a"))
		if got := u.Take(); got == nil || got.Session.Title != "a" {
			t.Fatalf("took %v", got)
		}
		if u.Pending.Peek() != nil || u.Take() != nil {
			t.Fatal("offer taken twice")
		}
	})
}

func TestUndoSaysWhetherAFooterIsOnScreenToShowIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUndo()
		if u.Offer("local", archived("a")) {
			t.Fatal("offer shown with no footer")
		}
		hide := u.Show()
		if !u.Offer("local", archived("b")) {
			t.Fatal("offer not shown with a footer")
		}
		hide()
		if u.Offer("local", archived("c")) {
			t.Fatal("offer shown after the footer went")
		}
		u.Take()
	})
}

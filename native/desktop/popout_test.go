//go:build !js

package desktop

// A terminal's window, a test each:
//
//  1. Showing a terminal that has a window brings that window to the front,
//     and makes no other; one whose window was closed gets a new one.
//  2. Closing the windows, as the window signs out or turns to another hub,
//     closes every terminal's.

import "testing"

// fakePopup is a window that counts how it was raised and closed.
type fakePopup struct {
	raised int
	closed bool
	// gone tells the popouts that the window is gone.
	gone func()
}

func (w *fakePopup) Raise() { w.raised++ }
func (w *fakePopup) Close() { w.closed = true; w.gone() }

func fakePopouts() (*popouts, *[]*fakePopup) {
	made := new([]*fakePopup)
	return &popouts{
		wins: map[[2]string]popup{},
		open: func(_, _ string, closed func()) popup {
			w := &fakePopup{gone: closed}
			*made = append(*made, w)
			return w
		},
	}, made
}

func TestShowingATerminalTwiceRaisesItsWindow(t *testing.T) {
	p, made := fakePopouts()
	p.Show("mac-mini", "t1")
	p.Show("mac-mini", "t1")
	if len(*made) != 1 || (*made)[0].raised != 1 {
		t.Fatalf("%d windows, raised %d times", len(*made), (*made)[0].raised)
	}
	p.Show("vps", "t1")
	if len(*made) != 2 {
		t.Errorf("%d windows for two terminals", len(*made))
	}
	(*made)[0].gone()
	p.Show("mac-mini", "t1")
	if len(*made) != 3 {
		t.Errorf("%d windows after one was closed", len(*made))
	}
}

func TestClosingTheWindowsClosesEveryTerminalsOwn(t *testing.T) {
	p, made := fakePopouts()
	p.Show("mac-mini", "t1")
	p.Show("vps", "t2")
	p.CloseAll()
	for i, w := range *made {
		if !w.closed {
			t.Errorf("window %d stays", i)
		}
	}
	p.Show("mac-mini", "t1")
	if len(*made) != 3 {
		t.Errorf("%d windows: the closed one was raised", len(*made))
	}
}

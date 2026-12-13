package model

import (
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// UndoDuration is how long the newest archive can be undone, as the page's
// UNDO_MS.
const UndoDuration = 3 * time.Second

// Offer is an archive the sidebar offers to undo.
type Offer struct {
	Node    string
	Session *nodev1.Session
	Batch   []Placed
	// ID tells offers apart, so an older one's timer leaves a newer one be.
	ID int
}

// Undo holds the archive the sidebar offers to undo: the newest one, for
// UndoDuration, in the footer's bar or by the shortcut. It only holds the
// offer; undoing it is the session actions' unarchive. All of it is for the
// main thread.
type Undo struct {
	// Pending is the offer, nil for none.
	Pending *ui.Signal[*Offer]
	// post runs a function on the main thread, for the timer.
	post     func(func())
	seq      int
	timer    *time.Timer
	surfaces int
}

// NewUndo makes an Undo whose timers expire offers through post.
func NewUndo(post func(func())) *Undo {
	return &Undo{Pending: ui.NewSignal[*Offer](nil), post: post}
}

var (
	undosMu sync.Mutex
	undos   = map[*ui.Context]*Undo{}
)

// UseUndo returns the Undo of the window whose view is being made, dropped
// as the window closes.
func UseUndo() *Undo {
	undosMu.Lock()
	defer undosMu.Unlock()
	c := ui.Current()
	if _, ok := undos[c]; !ok {
		undos[c] = NewUndo(c.Post)
		screen.OnClose(c, func() { undosMu.Lock(); delete(undos, c); undosMu.Unlock() })
	}
	return undos[c]
}

// Offer offers to undo archiving the session, in place of any older offer. It
// reports false when no footer is on screen to show it.
func (u *Undo) Offer(node string, session *nodev1.Session) bool {
	return u.OfferBatch([]Placed{{S: state.NewSession(state.KeyOf(node, session.GetName()), session), Info: session}})
}

func (o *Offer) Label() string {
	if len(o.Batch) == 1 {
		return "已归档“" + o.Session.GetTitle() + "”"
	}
	return fmt.Sprintf("已归档 %d 个会话", len(o.Batch))
}

// OfferBatch exposes one undo for the successful writes of an archive.
func (u *Undo) OfferBatch(batch []Placed) bool {
	root := batch[len(batch)-1]
	o := &Offer{Node: root.S.Key.Node, Session: root.Info, Batch: batch}
	if u.timer != nil {
		u.timer.Stop()
	}
	u.seq++
	id := u.seq
	o.ID = id
	u.Pending.Set(o)
	u.timer = time.AfterFunc(UndoDuration, func() { u.post(func() { u.expire(id) }) })
	return u.surfaces > 0
}

func (u *Undo) expire(id int) {
	if p := u.Pending.Peek(); p != nil && p.ID == id {
		u.Pending.Set(nil)
	}
}

// Take takes the pending offer away, so it is undone once; nil for none.
func (u *Undo) Take() *Offer {
	if u.timer != nil {
		u.timer.Stop()
	}
	p := u.Pending.Peek()
	u.Pending.Set(nil)
	return p
}

// Show says a footer on screen shows the offers until the returned function
// is called.
func (u *Undo) Show() (hide func()) {
	u.surfaces++
	return func() { u.surfaces-- }
}

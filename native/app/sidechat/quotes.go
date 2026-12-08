package sidechat

import (
	"slices"
	"strconv"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
)

// Quote is an excerpt of the conversation picked to ask about in the side
// chat, which waits there for the question.
type Quote struct {
	ID string
	// ItemID is the item of the conversation it was said in, which the
	// excerpt leads back to.
	ItemID, Text string
}

// Quotes are the excerpts waiting in each session's side chat, by scope
// (annotationsStore, under "sidechat:" its scope).
type Quotes struct {
	sigs map[string]*ui.Signal[[]Quote]
	next int
}

var (
	quotesMu sync.Mutex
	quotes   = map[*ui.Context]*Quotes{}
)

// UseQuotes returns the excerpts of the window whose view is being made.
// Windows are few and last as long as the program, so none is dropped.
func UseQuotes() *Quotes {
	quotesMu.Lock()
	defer quotesMu.Unlock()
	c := ui.Current()
	if quotes[c] == nil {
		quotes[c] = &Quotes{sigs: map[string]*ui.Signal[[]Quote]{}}
	}
	return quotes[c]
}

// Signal is the excerpts of scope.
func (q *Quotes) Signal(scope string) *ui.Signal[[]Quote] {
	if q.sigs[scope] == nil {
		q.sigs[scope] = ui.NewSignalFunc[[]Quote](nil, nil)
	}
	return q.sigs[scope]
}

// Of is the excerpts of scope, read where nothing follows them.
func (q *Quotes) Of(scope string) []Quote { return q.Signal(scope).Peek() }

// Remove takes an excerpt away, and Clear all of a scope's.
func (q *Quotes) Remove(scope, id string) {
	var kept []Quote
	for _, x := range q.Of(scope) {
		if x.ID != id {
			kept = append(kept, x)
		}
	}
	q.Signal(scope).Set(kept)
}

func (q *Quotes) Clear(scope string) { q.Signal(scope).Set(nil) }

// Ask opens the side chat of scope with a quote from the conversation
// attached to its next question (askInSideChat).
func (q *Quotes) Ask(ps *layout.Panes, scope, itemID, text string) {
	q.next++
	q.Signal(scope).Set(append(slices.Clip(q.Of(scope)), Quote{ID: strconv.Itoa(q.next), ItemID: itemID, Text: text}))
	ps.Open(scope, layout.Sidechat)
}

func itoa(n int) string { return strconv.Itoa(n) }

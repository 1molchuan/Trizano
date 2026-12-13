package browserpane

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// askTimeout is how long a click or a drag waits for the page to say what
// it took, as the web's.
const askTimeout = 4 * time.Second

// ForwardBridge is what the forward page calls in the program
// (Forward.Message), bound by the desktop program before its window. Each
// forwarded tab's surface listens for its own tab's messages.
type ForwardBridge struct{}

var pages sync.Map // tab id → func(message string)

// Message is what the bridge script of a forwarded page told, as the
// forward page passes it: the page's address and history, or the answer to a
// call. It runs on a goroutine of its own.
func (ForwardBridge) Message(tab, message string) {
	if fn, ok := pages.Load(tab); ok {
		fn.(func(string))(message)
	}
}

// Listen has the messages the forward page passes for id go to fn, until stop
// is called: for an embedded page of another pane (the files pane's Word
// page, whose button tells the program what to do), which shares the
// binding. fn runs on a goroutine of its own.
func Listen(id string, fn func(message string)) (stop func()) {
	pages.Store(id, fn)
	return func() { pages.Delete(id) }
}

// reply is what the bridge script of the page tells (preview_bridge.js).
type reply struct {
	Type         string          `json:"type"`
	URL          string          `json:"url"`
	Title        string          `json:"title"`
	CanGoBack    bool            `json:"canGoBack"`
	CanGoForward bool            `json:"canGoForward"`
	ID           *int            `json:"id"`
	Result       json.RawMessage `json:"result"`
}

// errNoAnswer is what a call the page did not answer in time fails with.
var errNoAnswer = errors.New("页面未响应批注请求")

// bridge is the surface's way to the bridge script of its page: posts to it
// and calls with answers, each call told once. Use it on the main thread.
type bridge struct {
	c       *ui.Context
	run     func(js string)
	seq     int
	pending map[int]func(json.RawMessage, error)
}

func newBridge(c *ui.Context, run func(js string)) *bridge {
	return &bridge{c: c, run: run, pending: map[int]func(json.RawMessage, error){}}
}

// post sends the page a message of its protocol.
func (b *bridge) post(msg map[string]any) {
	msg["trizano"] = 1
	data, err := json.Marshal(msg)
	if err != nil {
		panic(err)
	}
	b.run("toPage(" + string(data) + ")")
}

// op asks the page for a plain operation: back, forward, reload, location.
func (b *bridge) op(name string) { b.post(map[string]any{"op": name}) }

// call asks the page something and gets its answer, or errNoAnswer after
// timeout (none waits for good).
func (b *bridge) call(msg map[string]any, timeout time.Duration, done func(json.RawMessage, error)) {
	b.seq++
	id := b.seq
	var stop func()
	b.pending[id] = func(res json.RawMessage, err error) {
		if stop != nil {
			stop()
		}
		done(res, err)
	}
	if timeout > 0 {
		stop = b.c.After(timeout, func() {
			if fn, ok := b.pending[id]; ok {
				delete(b.pending, id)
				fn(nil, errNoAnswer)
			}
		})
	}
	msg["id"] = id
	b.post(msg)
}

// take reads what the page told: an answer reaches its call, and an address
// is returned. The page is the node's server, whose own script can say
// anything: what is not of the protocol is let go.
func (b *bridge) take(raw string) (loc *reply) {
	var r reply
	if json.Unmarshal([]byte(raw), &r) != nil {
		return nil
	}
	if r.Type == "location" {
		return &r
	}
	if r.ID != nil {
		if fn, ok := b.pending[*r.ID]; ok {
			delete(b.pending, *r.ID)
			fn(r.Result, nil)
		}
	}
	return nil
}

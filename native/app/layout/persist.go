package layout

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/egoist/mygo/ui"
)

// saveWait is how long a change waits for more before it is stored: a drag
// changes the state dozens of times, and the page waits as long.
const saveWait = 300 * time.Millisecond

// After runs fn on the main thread once d has passed, unless the returned
// cancel is called first. A window's is made by afterOf; tests pass their own.
type After func(d time.Duration, fn func()) (cancel func())

// afterOf is the After of the window whose view is being made.
func afterOf() After {
	c := ui.Current()
	return func(d time.Duration, fn func()) func() {
		t := time.AfterFunc(d, func() { c.Post(fn) })
		return func() { t.Stop() }
	}
}

// debounce stores the state a moment after its last change.
type debounce struct {
	after   After
	save    func()
	cancel  func()
	pending bool
	// gen tells a timer that was cancelled after it fired from the live one.
	gen int
}

// change waits for more changes before it stores.
func (d *debounce) change() {
	if d.cancel != nil {
		d.cancel()
	}
	d.pending = true
	d.gen++
	gen := d.gen
	d.cancel = d.after(saveWait, func() {
		if d.pending && d.gen == gen {
			d.Flush()
		}
	})
}

// Flush stores now what is waiting to be stored.
func (d *debounce) Flush() {
	if !d.pending {
		return
	}
	d.drop()
	d.save()
}

// drop forgets what is waiting to be stored.
func (d *debounce) drop() {
	d.pending = false
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}

// jsonText writes v as JSON.stringify does: without escaping HTML.
func jsonText(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return string(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}

// The store is input from outside: another version, the user or a full disk
// may have put anything there. What follows reads a decoded JSON value and
// accepts only the shape it expects, as lib/safeStorage.ts does.

func record(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

// strs is a list of strings.
func strs(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(list))
	for i, x := range list {
		if out[i], ok = str(x); !ok {
			return nil, false
		}
	}
	return out, true
}

// decode reads text as JSON, which anything but JSON is not.
func decode(text string) (any, bool) {
	var v any
	return v, json.Unmarshal([]byte(text), &v) == nil
}

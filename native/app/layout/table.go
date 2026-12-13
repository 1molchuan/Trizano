package layout

import (
	"reflect"
	"slices"

	"github.com/egoist/mygo/ui"
)

// opt is a value that may be absent: a key nothing was set for.
type opt[V any] struct {
	v  V
	ok bool
}

// table is a map from string keys to values with a signal for each key, made
// when the key is first read, so a view binds to the one entry it shows. It is
// the owner of its entries and changes them on the main thread only.
type table[V any] struct {
	sigs map[string]*ui.Signal[opt[V]]
	// changed is called after a set that changed an entry, with what to store.
	changed func()
}

func newTable[V any](changed func()) *table[V] {
	return &table[V]{sigs: map[string]*ui.Signal[opt[V]]{}, changed: changed}
}

func (t *table[V]) sig(key string) *ui.Signal[opt[V]] {
	s, ok := t.sigs[key]
	if !ok {
		s = ui.NewSignalFunc(opt[V]{}, nil)
		t.sigs[key] = s
	}
	return s
}

// get is the entry of the key, bound to it; ok is false when it has none.
func (t *table[V]) get(key string) (V, bool) {
	o := t.sig(key).Get()
	return o.v, o.ok
}

// peek is get without binding.
func (t *table[V]) peek(key string) (V, bool) {
	o := t.sig(key).Peek()
	return o.v, o.ok
}

// put sets the entry, waking its readers unless it already is v.
func (t *table[V]) put(key string, v V) bool {
	s, n := t.sig(key), opt[V]{v, true}
	if reflect.DeepEqual(s.Peek(), n) {
		return false
	}
	s.Set(n)
	return true
}

func (t *table[V]) set(key string, v V) {
	if t.put(key, v) {
		t.changed()
	}
}

// drop removes the entry. Its signal stays, so those reading it still hear of
// a later set.
func (t *table[V]) drop(key string) {
	if s := t.sig(key); s.Peek().ok {
		s.Set(opt[V]{})
		t.changed()
	}
}

// keys are the keys with an entry, in order.
func (t *table[V]) keys() []string {
	var keys []string
	for k, s := range t.sigs {
		if s.Peek().ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

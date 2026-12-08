//go:build js

package store

import (
	"errors"
	"syscall/js"
	"time"
)

// toastTime is how long a failed write stays on screen; long enough to read.
const toastTime = 8 * time.Second

// Open opens the page's two storages. A write the browser refuses (a full or
// blocked storage) goes to report; the value stays only in the caller's memory.
func Open(report func(error)) *Store {
	g := js.Global()
	return &Store{
		Local:   &web{area: g.Get("localStorage"), report: report},
		Session: &web{area: g.Get("sessionStorage"), report: report},
	}
}

// web is a storage of the page.
type web struct {
	area   js.Value
	report func(error)
}

func (w *web) Get(key string) (string, bool) {
	v := w.area.Call("getItem", key)
	if v.IsNull() {
		return "", false
	}
	return v.String(), true
}

func (w *web) Set(key, value string) { w.write("setItem", key, value) }

func (w *web) Remove(key string) { w.write("removeItem", key) }

// write calls a storage method, whose exceptions are the browser's refusals.
func (w *web) write(method string, args ...any) {
	defer func() {
		if r := recover(); r != nil {
			err, ok := r.(js.Error)
			if !ok {
				panic(r)
			}
			w.report(errors.New(err.Error()))
		}
	}()
	w.area.Call(method, args...)
}

// Watch listens to the page's storage event, which the browser sends to the
// other pages of the origin and never to the one that wrote.
func (w *web) Watch(fn func(string)) {
	js.Global().Call("addEventListener", "storage", js.FuncOf(func(_ js.Value, args []js.Value) any {
		e := args[0]
		if !e.Get("storageArea").Equal(w.area) {
			return nil
		}
		key := e.Get("key")
		if key.IsNull() {
			go fn("")
		} else {
			go fn(key.String())
		}
		return nil
	}))
}

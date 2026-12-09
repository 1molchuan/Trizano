//go:build js

package unload

import (
	"syscall/js"
	"testing"
)

// The page asks before it goes only while files have unsaved edits: the
// handler of beforeunload is set as they turn dirty, cancels the event, and
// is taken away as they are clean again (TestBeforeUnloadIsSetOnlyWhileDirty).
func TestBeforeUnloadIsSetOnlyWhileDirty(t *testing.T) {
	global := js.Global()
	var handlers []js.Value
	add := js.FuncOf(func(_ js.Value, args []js.Value) any {
		handlers = append(handlers, args[1])
		return nil
	})
	remove := js.FuncOf(func(_ js.Value, args []js.Value) any {
		for i, h := range handlers {
			if h.Equal(args[1]) {
				handlers = append(handlers[:i], handlers[i+1:]...)
				break
			}
		}
		return nil
	})
	global.Set("addEventListener", add)
	global.Set("removeEventListener", remove)
	t.Cleanup(func() {
		global.Delete("addEventListener")
		global.Delete("removeEventListener")
		add.Release()
		remove.Release()
	})

	Guard(false)
	if len(handlers) != 0 {
		t.Fatal("a clean page is asked about")
	}
	Guard(true)
	Guard(true)
	if len(handlers) != 1 {
		t.Fatalf("%d handlers while dirty", len(handlers))
	}
	prevented := false
	event := js.Global().Get("Object").New()
	event.Set("preventDefault", js.FuncOf(func(js.Value, []js.Value) any { prevented = true; return nil }))
	handlers[0].Invoke(event)
	if !prevented || event.Get("returnValue").String() != "" {
		t.Fatalf("the event was not cancelled: %v", prevented)
	}
	Guard(false)
	if len(handlers) != 0 {
		t.Fatal("still asked about after everything was saved")
	}
}

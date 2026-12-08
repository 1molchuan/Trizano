package markdown

import (
	"errors"
	"strconv"
	"sync"
	"syscall/js"
)

// mermaidScript is mermaid's build, beside the page (web/build.sh copies it).
const mermaidScript = "vendor/mermaid.min.js"

// loader is the page's mermaid: its script, loaded once as the first diagram
// asks for it, and the diagrams it rendered. It renders one at a time: the
// theme is mermaid's state.
var loader struct {
	sync.Mutex
	loaded bool
	n      int
}

// await waits for a promise, off the main thread.
func await(p js.Value) (js.Value, error) {
	ch := make(chan func() (js.Value, error), 1)
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { ch <- func() (js.Value, error) { return a[0], nil }; return nil })
	fail := js.FuncOf(func(_ js.Value, a []js.Value) any {
		ch <- func() (js.Value, error) { return js.Undefined(), errors.New(a[0].Call("toString").String()) }
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	p.Call("then", ok, fail)
	return (<-ch)()
}

// loadMermaid adds mermaid's script to the page and waits for it.
func loadMermaid() error {
	doc := js.Global().Get("document")
	script := doc.Call("createElement", "script")
	script.Set("src", mermaidScript)
	loading := js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, a []js.Value) any {
		script.Set("onload", a[0])
		script.Set("onerror", js.FuncOf(func(js.Value, []js.Value) any {
			a[1].Invoke("无法载入 " + mermaidScript)
			return nil
		}))
		return nil
	}))
	doc.Get("head").Call("appendChild", script)
	_, err := await(loading)
	return err
}

// render renders a diagram with the page's mermaid.
var render = func(code string, dark bool) (string, error) {
	loader.Lock()
	defer loader.Unlock()
	if !loader.loaded {
		if err := loadMermaid(); err != nil {
			return "", err
		}
		loader.loaded = true
	}
	m := js.Global().Get("mermaid")
	m.Call("initialize", configOf(dark))
	loader.n++
	id := "mmd-" + strconv.Itoa(loader.n)
	res, err := await(m.Call("render", id, code))
	if err != nil {
		// mermaid leaves its scratch nodes in <body> when a diagram fails.
		doc := js.Global().Get("document")
		for _, x := range []string{"d" + id, id} {
			if el := doc.Call("getElementById", x); !el.IsNull() {
				el.Call("remove")
			}
		}
		return "", err
	}
	return res.Get("svg").String(), nil
}

//go:build parity && js

// Package parity lets the parity bench (native/web/parity) find and drive
// the elements of the browser build, which draws on a canvas: it turns on
// MyGo's automation, listening on Go's in-memory network of js/wasm, and
// gives the page trizanoAutomation(request), which sends one line of the
// automation protocol and resolves to the answer's line.
//
// Only builds with the tag parity have it. MYGO_AUTOMATION is set here, in
// an init that runs before the plugin's, which reads it: of the packages
// whose imports are initialized, Go initializes the first by import path,
// and the plugin imports (through mygo) all this package imports, which
// sorts before github.com/egoist/....
package parity

import (
	"bufio"
	"net"
	"os"
	"syscall/js"
)

// addr is any address on the in-memory network, where nothing else listens.
const addr = "127.0.0.1:1"

func init() {
	os.Setenv("MYGO_AUTOMATION", "tcp:"+addr)
	js.Global().Set("trizanoAutomation", js.FuncOf(func(_ js.Value, args []js.Value) any {
		line := args[0].String()
		var run js.Func
		run = js.FuncOf(func(_ js.Value, p []js.Value) any {
			go func() {
				defer run.Release()
				answer, err := ask(line)
				if err != nil {
					p[1].Invoke(js.Global().Get("Error").New(err.Error()))
					return
				}
				p[0].Invoke(answer)
			}()
			return nil
		})
		return js.Global().Get("Promise").New(run)
	}))
}

// ask sends line to the plugin and returns its answer.
func ask(line string) (string, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return "", err
	}
	defer c.Close()
	if _, err := c.Write([]byte(line + "\n")); err != nil {
		return "", err
	}
	return bufio.NewReader(c).ReadString('\n')
}

//go:build !js

package diag

import (
	"bytes"
	"io"
	"log"
	"sync"
)

// mygoLog keeps the last lines MyGo writes to the standard logger, which a
// program without a console (Windows') shows nowhere: among them what becomes
// of its GPU renderer, as "mygo: drawing without the GPU: …".
var mygoLog logTap

// keptLines is how many of MyGo's lines the report keeps: enough for a renderer
// that failed and the tries after it.
const keptLines = 20

type logTap struct {
	mu   sync.Mutex
	to   io.Writer
	kept []string
}

// TapLog has the report keep what MyGo logs from now on. Call it as the program
// starts, before its window.
func TapLog() {
	mygoLog.to = log.Writer()
	log.SetOutput(&mygoLog)
}

func (t *logTap) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("mygo: ")) {
		t.mu.Lock()
		t.kept = append(t.kept[max(0, len(t.kept)+1-keptLines):], string(bytes.TrimSpace(p)))
		t.mu.Unlock()
	}
	return t.to.Write(p)
}

func (t *logTap) lines() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string{}, t.kept...)
}

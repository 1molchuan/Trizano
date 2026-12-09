//go:build !js

package diag

import (
	"bytes"
	"io"
	"log"
	"regexp"
	"slices"
	"strconv"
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
	// total and present are the times of the frames MYGO_FRAME_STATS logged
	// since the last report, in ms, and path how the last was drawn.
	total, present []float32
	path           string
}

// frameLine is a frame of MYGO_FRAME_STATS: its time, its present's, and how it
// was drawn (on the GPU, with what, or on the CPU).
var frameLine = regexp.MustCompile(`mygo: frame \d+ took ([\d.]+) ms: .*?present ([\d.]+) \(([^)]*)\)`)

// TapLog has the report keep what MyGo logs from now on. Call it as the program
// starts, before its window.
func TapLog() {
	mygoLog.to = log.Writer()
	log.SetOutput(&mygoLog)
}

func (t *logTap) Write(p []byte) (int, error) {
	if m := frameLine.FindSubmatch(p); m != nil {
		total, _ := strconv.ParseFloat(string(m[1]), 32)
		present, _ := strconv.ParseFloat(string(m[2]), 32)
		t.mu.Lock()
		t.total, t.present, t.path = append(t.total, float32(total)), append(t.present, float32(present)), string(m[3])
		t.mu.Unlock()
	} else if bytes.Contains(p, []byte("mygo: ")) {
		t.mu.Lock()
		t.kept = append(t.kept[max(0, len(t.kept)+1-keptLines):], string(bytes.TrimSpace(p)))
		t.mu.Unlock()
	}
	return t.to.Write(p)
}

// frames sums up the frames logged since it last did, nil for none.
func (t *logTap) frames() *Frames {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.total) == 0 {
		return nil
	}
	f := &Frames{Count: len(t.total), Total: quantiles(t.total), Present: quantiles(t.present), Path: t.path}
	t.total, t.present = t.total[:0], t.present[:0]
	return f
}

func quantiles(ms []float32) Quantiles {
	slices.Sort(ms)
	at := func(q float64) float32 { return ms[int(q*float64(len(ms)-1))] }
	return Quantiles{P50: at(0.5), P95: at(0.95), Max: ms[len(ms)-1]}
}

func (t *logTap) lines() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string{}, t.kept...)
}

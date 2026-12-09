//go:build !js

package diag

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestExportWritesTheReportAndTheProfile(t *testing.T) {
	Dir = t.TempDir()
	Source("route", func() any { return "home" })
	dir, err := Export()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "mem.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r map[string]json.RawMessage
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"time", "goVersion", "os", "arch", "goroutines", "heap", "heapAfterGC", "classes", "process", "open"} {
		if _, ok := r[k]; !ok {
			t.Errorf("report lacks %q", k)
		}
	}
	var heap map[string]json.RawMessage
	if err := json.Unmarshal(r["heapAfterGC"], &heap); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"HeapAlloc", "HeapInuse", "HeapIdle", "HeapReleased", "HeapSys", "StackInuse", "MSpanInuse", "Sys", "NumGC", "GCCPUFraction", "NextGC"} {
		if _, ok := heap[k]; !ok {
			t.Errorf("heap lacks %q", k)
		}
	}
	var open map[string]string
	if err := json.Unmarshal(r["open"], &open); err != nil || open["route"] != "home" {
		t.Errorf("open = %s, %v", r["open"], err)
	}
	if info, err := os.Stat(filepath.Join(dir, "heap.pprof")); err != nil || info.Size() == 0 {
		t.Errorf("heap.pprof: %v, %v", info, err)
	}
}

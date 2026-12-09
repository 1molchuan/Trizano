//go:build !js

package diag

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportWritesTheReportAndTheProfile(t *testing.T) {
	Dir = t.TempDir()
	Source("route", func() any { return "home" })
	TapLog()
	log.Print("mygo: drawing without the GPU: d3d11: no device")
	log.Print("something else")
	log.Print("mygo: frame 412 took 17.3 ms: animation 0.2, layout 1.2 (3 measured, 2 arranged, 1 shaped), paint 0.8 (4 painted, 12 reused, 0 moved), present 14.4 (drawn on the CPU), other 0.7; 2 bindings ran since the frame before; meanwhile the process made 2312 allocations, 171.0 KB, 1 text layouts; no GC")
	dir, _, err := Export()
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
	for _, k := range []string{"time", "goVersion", "os", "arch", "goroutines", "heap", "heapAfterGC", "classes", "process", "processAfterGC", "since", "mygoLog", "open"} {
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
	var logged []string
	if err := json.Unmarshal(r["mygoLog"], &logged); err != nil || len(logged) != 1 || !strings.HasSuffix(logged[0], "mygo: drawing without the GPU: d3d11: no device") {
		t.Errorf("mygoLog = %s, %v", r["mygoLog"], err)
	}
	var since Since
	if err := json.Unmarshal(r["since"], &since); err != nil || since.Wall <= 0 || since.CPU <= 0 ||
		since.Frames == nil || since.Frames.Count != 1 || since.Frames.Total.P95 != 17.3 || since.Frames.Present.Max != 14.4 || since.Frames.Path != "drawn on the CPU" {
		t.Errorf("since = %s, %v", r["since"], err)
	}
	// Started without TRIZANO_MEMPROFILE=1, the program samples nothing.
	if _, err := os.Stat(filepath.Join(dir, "heap.pprof")); !os.IsNotExist(err) {
		t.Errorf("heap.pprof without TRIZANO_MEMPROFILE: %v", err)
	}
}

//go:build !js

// Package diag writes the memory report the command palette's "导出内存报告"
// asks for: what the Go runtime holds, what the system says the process
// holds, what the window has open, and, while Profiling, a heap profile, in
// a folder of the app's data. It is for a person's machine, where the numbers
// a developer cannot see come from; a browser has none of it.
package diag

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"runtime/pprof"
	"sort"
	"strings"
	"sync"
	"time"
)

// Profiling says the program samples its heap for the report's heap.pprof,
// as TRIZANO_MEMPROFILE=1 in the environment it starts in asks: it samples
// none else. The runtime makes its table of samples, 1.4 MiB, as it samples
// its first allocation, before any package starts, and keeps it; what stops
// is the samples that add to it as the program runs, a few hundred KiB more.
// Only GODEBUG=memprofilerate=0 in the environment, or a program that never
// reads the samples, keeps the table from being made.
var Profiling = os.Getenv("TRIZANO_MEMPROFILE") == "1"

// The rate is set as the program starts.
func init() {
	if !Profiling {
		runtime.MemProfileRate = 0
	}
}

// last is when the last report was made, or the program started, and the CPU
// seconds the process had used then.
var last = struct {
	at  time.Time
	cpu float64
}{at: time.Now()}

// Dir is the folder reports go into, set by the program that has a data
// directory; empty for one that has none, which then offers no export.
var Dir string

// Enabled tells whether the program can export a report.
func Enabled() bool { return Dir != "" }

var (
	mu      sync.Mutex
	sources = map[string]func() any{}
)

// Source adds what the report tells about the window under name, as fn
// answers when a report is made, on the main thread; a name used again
// replaces its function.
func Source(name string, fn func() any) {
	mu.Lock()
	defer mu.Unlock()
	sources[name] = fn
}

// Heap is the Go runtime's MemStats, of the fields that tell where its
// memory is.
type Heap struct {
	HeapAlloc, HeapInuse, HeapIdle, HeapReleased, HeapSys uint64
	StackInuse, MSpanInuse, MCacheInuse, GCSys, OtherSys  uint64
	Sys, TotalAlloc, Mallocs, Frees                       uint64
	NumGC                                                 uint32
	GCCPUFraction                                         float64
	NextGC                                                uint64
}

func heap() Heap {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return Heap{
		HeapAlloc: m.HeapAlloc, HeapInuse: m.HeapInuse, HeapIdle: m.HeapIdle, HeapReleased: m.HeapReleased, HeapSys: m.HeapSys,
		StackInuse: m.StackInuse, MSpanInuse: m.MSpanInuse, MCacheInuse: m.MCacheInuse, GCSys: m.GCSys, OtherSys: m.OtherSys,
		Sys: m.Sys, TotalAlloc: m.TotalAlloc, Mallocs: m.Mallocs, Frees: m.Frees,
		NumGC: m.NumGC, GCCPUFraction: m.GCCPUFraction, NextGC: m.NextGC,
	}
}

// Adapter is a GPU as DXGI tells it, with how much of its memory this process
// uses (IDXGIAdapter3::QueryVideoMemoryInfo): the swap chain, textures and
// buffers of the window's renderer, and what the driver allocates for them.
// Local is the memory the GPU takes as its own, which for an integrated GPU is
// system memory; NonLocal is system memory a discrete GPU reaches. Usage counts
// this process alone; budgets are what the system lets it have.
type Adapter struct {
	Name string `json:"name"`
	// Software is Windows' software rasterizer (WARP), which Direct3D draws
	// with where there is no GPU.
	Software        bool   `json:"software"`
	DedicatedVideo  uint64 `json:"dedicatedVideo"`
	DedicatedSystem uint64 `json:"dedicatedSystem"`
	SharedSystem    uint64 `json:"sharedSystem"`
	LocalUsage      uint64 `json:"localUsage"`
	LocalBudget     uint64 `json:"localBudget"`
	NonLocalUsage   uint64 `json:"nonLocalUsage"`
	NonLocalBudget  uint64 `json:"nonLocalBudget"`
}

// Regions is the process's committed memory by type, from a walk of its address
// space: Private (what PrivateUsage counts), Mapped (sections: memory shared
// with other processes, and the GPU's memory the process sees) and Image
// (executables and libraries); and the private allocations that commit the
// most, by base address: the Go heap's arenas (at 0xc000000000 and up), the
// system heaps (Heap), which libraries allocate from, and what libraries and
// drivers allocate for themselves (Windows alone).
type Regions struct {
	Private uint64   `json:"private"`
	Mapped  uint64   `json:"mapped"`
	Image   uint64   `json:"image"`
	Largest []Region `json:"largest"`
	// Modules are the executables and libraries loaded, by name.
	Modules []string `json:"modules"`
}

// Region is an allocation of private memory.
type Region struct {
	Base      string `json:"base"`
	Committed uint64 `json:"committed"`
	Reserved  uint64 `json:"reserved"`
	Heap      bool   `json:"heap,omitempty"`
}

// Since is what passed since the program started or made the last report: wall
// and CPU seconds (the process's threads together, so 2 CPU seconds a wall
// second is two cores busy), and the frames MyGo timed meanwhile, which it does
// with MYGO_FRAME_STATS set (=all times every frame, =N those over N ms).
type Since struct {
	Wall   float64 `json:"wall"`
	CPU    float64 `json:"cpu"`
	Frames *Frames `json:"frames,omitempty"`
}

// Frames are frames' times in ms, whole and their present (on the CPU, the
// drawing itself), and how the last was drawn.
type Frames struct {
	Count   int       `json:"count"`
	Total   Quantiles `json:"total"`
	Present Quantiles `json:"present"`
	Path    string    `json:"path"`
}

// Quantiles are a series' median, 95th percentile and largest.
type Quantiles struct {
	P50 float32 `json:"p50"`
	P95 float32 `json:"p95"`
	Max float32 `json:"max"`
}

// Report is the report's JSON.
type Report struct {
	Time       string `json:"time"`
	GoVersion  string `json:"goVersion"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	Goroutines int    `json:"goroutines"`
	// Heap is read as the report starts, HeapAfterGC after a collection that gave
	// the free heap back to the system (debug.FreeOSMemory): the live data the heap
	// profile shows, and what the heap needs at least.
	Heap        Heap `json:"heap"`
	HeapAfterGC Heap `json:"heapAfterGC"`
	// Classes are the runtime's own accounting of its memory, by class (runtime/metrics
	// /memory/classes/*), in bytes; they add up to the memory it maps.
	Classes map[string]uint64 `json:"classes"`
	// Process is what the system says the process holds, in bytes, as the report
	// starts, and ProcessAfterGC after the collection; the names are the system's
	// own.
	Process        map[string]uint64 `json:"process"`
	ProcessAfterGC map[string]uint64 `json:"processAfterGC"`
	Since          Since             `json:"since"`
	// GPU are the system's GPUs, each with what this process uses of its memory
	// (Windows alone).
	GPU     []Adapter `json:"gpu,omitempty"`
	Regions *Regions  `json:"regions,omitempty"`
	// MyGoLog are the last lines MyGo logged (TapLog): what became of its GPU
	// renderer among them, that it drew without the GPU, in software, or with
	// it again.
	MyGoLog []string `json:"mygoLog"`
	// Open is what the window has open, by what each Source tells.
	Open map[string]any `json:"open"`
}

// classes reads the runtime's memory classes.
func classes() map[string]uint64 {
	var samples []metrics.Sample
	for _, d := range metrics.All() {
		if strings.HasPrefix(d.Name, "/memory/classes/") && d.Kind == metrics.KindUint64 {
			samples = append(samples, metrics.Sample{Name: d.Name})
		}
	}
	metrics.Read(samples)
	out := map[string]uint64{}
	for _, s := range samples {
		out[strings.TrimSuffix(strings.TrimPrefix(s.Name, "/memory/classes/"), ":bytes")] = s.Value.Uint64()
	}
	return out
}

// Export writes a report, and while Profiling a heap profile, into a new
// folder of Dir, named after the time, and returns the folder. Call it on
// the main thread.
func Export() (string, error) {
	now := time.Now()
	dir := filepath.Join(Dir, "mem-"+now.Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	cpu := cpuSeconds()
	r := Report{
		Since: Since{Wall: now.Sub(last.at).Seconds(), CPU: cpu - last.cpu, Frames: mygoLog.frames()},
		Time:  now.Format(time.RFC3339), GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		Goroutines: runtime.NumGoroutine(), Heap: heap(), Process: process(), GPU: gpu(), Regions: regions(), MyGoLog: mygoLog.lines(), Open: map[string]any{},
	}
	mu.Lock()
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	mu.Unlock()
	sort.Strings(names)
	for _, name := range names {
		mu.Lock()
		fn := sources[name]
		mu.Unlock()
		r.Open[name] = fn()
	}
	// The profile shows the live data, which only a collection leaves.
	debug.FreeOSMemory()
	r.HeapAfterGC, r.Classes, r.ProcessAfterGC = heap(), classes(), process()
	last.at, last.cpu = now, cpu
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "mem.json"), data, 0o644); err != nil {
		return "", err
	}
	if !Profiling {
		return dir, nil
	}
	f, err := os.Create(filepath.Join(dir, "heap.pprof"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	return dir, pprof.Lookup("heap").WriteTo(f, 0)
}

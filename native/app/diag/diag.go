//go:build !js

// Package diag writes the memory report the command palette's "导出内存报告"
// asks for: what the Go runtime holds, what the system says the process
// holds, what the window has open, and, while Profiling, a heap profile, in
// a folder of the app's data. It is for a person's machine, where the numbers
// a developer cannot see come from; a browser has none of it.
package diag

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"runtime/pprof"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// Profiling says the program samples its heap for the report's heap.pprof
// and allocation sites (Report.Sites), as TRIZANO_MEMPROFILE=1 in the
// environment it starts in asks: it samples none else. The runtime makes its
// table of samples, 1.4 MiB, as it samples its first allocation, before any
// package starts, and keeps it; what stops is the samples that add to it as
// the program runs, a few hundred KiB more. Only GODEBUG=memprofilerate=0 in
// the environment, or a program that never reads the samples, keeps the
// table from being made.
var Profiling = os.Getenv("TRIZANO_MEMPROFILE") == "1"

// The rate is set as the program starts: none, or a sample every 64 KiB,
// finer than the runtime's 512, for the report's allocation sites.
func init() {
	runtime.MemProfileRate = 0
	if Profiling {
		runtime.MemProfileRate = 64 << 10
	}
}

// started is when the program started, about.
var started = time.Now()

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

// Drop takes away what name told, which let go of what it held.
func Drop(name string) {
	mu.Lock()
	defer mu.Unlock()
	delete(sources, name)
}

// Heap is the Go runtime's MemStats, of the fields that tell where its
// memory is.
type Heap struct {
	HeapAlloc, HeapInuse, HeapIdle, HeapReleased, HeapSys uint64
	StackInuse, MSpanInuse, MCacheInuse, GCSys, OtherSys  uint64
	Sys, TotalAlloc, Mallocs, Frees                       uint64
	// HeapObjects are the objects allocated and not freed: after a
	// collection, those live. A leak grows them first, while the bytes
	// grow in steps, as tables double.
	HeapObjects   uint64
	NumGC         uint32
	GCCPUFraction float64
	NextGC        uint64
}

func heap() Heap {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return Heap{
		HeapAlloc: m.HeapAlloc, HeapInuse: m.HeapInuse, HeapIdle: m.HeapIdle, HeapReleased: m.HeapReleased, HeapSys: m.HeapSys,
		StackInuse: m.StackInuse, MSpanInuse: m.MSpanInuse, MCacheInuse: m.MCacheInuse, GCSys: m.GCSys, OtherSys: m.OtherSys,
		Sys: m.Sys, TotalAlloc: m.TotalAlloc, Mallocs: m.Mallocs, Frees: m.Frees, HeapObjects: m.HeapObjects,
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

// Memory is the process's memory as the Task Manager counts it: Resident is
// its private pages in memory (the private working set), the 内存 column of
// its 进程 tab; Committed its private commit (提交大小), which also counts what
// is committed and never touched, as a driver's pools, and the copy-on-write
// pages of its images not written to. Compare Resident. Linux has no commit:
// there, Resident is smaps' Anonymous, the pages no file holds, and Committed
// is 0.
type Memory struct {
	Resident  uint64 `json:"resident"`
	Committed uint64 `json:"committed,omitempty"`
}

// Regions is the process's memory from a walk of its address space (Windows:
// VirtualQuery and QueryWorkingSetEx; Linux: /proc/self/smaps), for what the
// Go runtime does not tell: each part's committed bytes and what of them is
// resident, private to the process, as Memory counts them.
//
// Go is the Go heap's arenas (4 MiB reservations on Windows, one after the
// other); Other all other private allocations, whose largest are listed, and
// Sizes them by how much is resident; Stacks the threads' stacks (by their
// guard pages); Images the executables and libraries, by module, with the
// copy-on-write pages not written to (committed, not resident); Mapped the
// views of files and sections, by file. Shared is what is resident and could
// be shared with other processes, as a file's pages as they are. A window
// drawn on the CPU's frame is an allocation of pixels × 4 bytes (window:
// pixels).
type Regions struct {
	Go          Part     `json:"go"`
	Other       Part     `json:"other"`
	Sizes       Sizes    `json:"sizes"`
	Stacks      Part     `json:"stacks"`
	Images      Part     `json:"images"`
	CopyOnWrite uint64   `json:"copyOnWrite"`
	Mapped      Part     `json:"mapped"`
	Largest     []Region `json:"largest"`
	Modules     []Module `json:"modules"`
	Files       []Module `json:"files"`
	// Threads is the process's threads, and Handles its kernel handles
	// (Windows) or open files (Linux); GDI and USER are its GDI and USER
	// objects (Windows).
	Threads int `json:"threads"`
	Handles int `json:"handles"`
	GDI     int `json:"gdi,omitempty"`
	USER    int `json:"user,omitempty"`
}

// Part is a part of the process's memory: committed (Linux: the size of what
// can be written to), resident and private, resident and shared, in how many
// allocations.
type Part struct {
	Committed uint64 `json:"committed"`
	Resident  uint64 `json:"resident"`
	Shared    uint64 `json:"shared,omitempty"`
	Count     int    `json:"count,omitempty"`
}

// add counts an allocation in p.
func (p *Part) add(committed, resident, shared uint64) {
	p.Committed += committed
	p.Resident += resident
	p.Shared += shared
	p.Count++
}

// Sizes are the other private allocations by what of each is resident: from
// 8 MiB, from 1 MiB, and under.
type Sizes struct {
	Large  Part `json:"large"`
	Medium Part `json:"medium"`
	Small  Part `json:"small"`
}

// add counts g by its size.
func (s *Sizes) add(g Region) {
	p := &s.Small
	switch {
	case g.Resident >= 8<<20:
		p = &s.Large
	case g.Resident >= 1<<20:
		p = &s.Medium
	}
	p.add(g.Committed, g.Resident, 0)
}

// Region is an allocation of private memory: where it starts, what of it is
// committed and resident, its whole size reserved, and its pages'
// protections: r, rw, rx, rwx; wc for copy on write; guard for a stack's
// guard page; nocache, and wcomb for write-combined, as a GPU's memory the
// process writes to is. What is what it is as far as the walk tells: "heap"
// for where a heap (HeapCreate, the C runtime's malloc) keeps its blocks,
// Linux's name of the mapping ([heap], [anon:…]), or "" for what a library,
// a driver or the Go runtime (mostly in chunks of 256 KiB; the classes' total
// less the heap) allocated itself.
type Region struct {
	Base      string `json:"base"`
	Committed uint64 `json:"committed"`
	Resident  uint64 `json:"resident"`
	Reserved  uint64 `json:"reserved,omitempty"`
	Protect   string `json:"protect"`
	What      string `json:"what,omitempty"`
}

// Module is a module loaded, or a file mapped, by name: what of it is
// committed, resident and private, resident and shared, and, of a module's
// image, copy on write and not written to.
type Module struct {
	Name        string `json:"name"`
	Committed   uint64 `json:"committed"`
	Resident    uint64 `json:"resident"`
	Shared      uint64 `json:"shared"`
	CopyOnWrite uint64 `json:"copyOnWrite,omitempty"`
}

// largestRegions, largestModules and largestFiles are how many of each the
// report lists.
const largestRegions, largestModules, largestFiles = 30, 40, 20

// goArenas returns a range of addresses that holds the Go heap's arenas and
// little else: around a heap object, as far either way as the heap has, with
// an arena to spare. The runtime reserves its arenas one after the other, up
// from a base it picks at random.
func goArenas() (lo, hi uintptr) {
	p := uintptr(unsafe.Pointer(new(uint64)))
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	reach := uintptr(ms.HeapSys) + 64<<20
	return p - min(p, reach), p + reach
}

// top keeps the n largest of xs by the first of sizes, then the next.
func top[T any](xs []T, n int, sizes ...func(T) uint64) []T {
	slices.SortFunc(xs, func(a, b T) int {
		for _, size := range sizes {
			if c := cmp.Compare(size(b), size(a)); c != 0 {
				return c
			}
		}
		return 0
	})
	return xs[:min(len(xs), n)]
}

// privateFirst and sharedNext order modules and files by what of each is
// resident and private, as Memory counts, then by what is resident and shared.
func privateFirst(m Module) uint64 { return m.Resident }
func sharedNext(m Module) uint64   { return m.Shared }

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
	Time string `json:"time"`
	// Started is when the program started, and Uptime the seconds since:
	// two reports hours apart tell how fast what they count grows.
	Started    string  `json:"started"`
	Uptime     float64 `json:"uptime"`
	GoVersion  string  `json:"goVersion"`
	OS         string  `json:"os"`
	Arch       string  `json:"arch"`
	Goroutines int     `json:"goroutines"`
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
	// Memory is the process's memory as the Task Manager counts it, from
	// Process, and MemoryAfterGC from ProcessAfterGC.
	Memory        Memory `json:"memory"`
	MemoryAfterGC Memory `json:"memoryAfterGC"`
	Since         Since  `json:"since"`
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
	// Sites are where the objects live after the collection were allocated,
	// those with the most first, while Profiling: of two reports, what grows.
	Sites []Site `json:"sites,omitempty"`
}

// Site is where objects were allocated, by the calls that made them, the
// allocating one first, and how many of them live, and their bytes, as the
// heap's samples tell (scaled up as pprof does).
type Site struct {
	Stack   string `json:"stack"`
	Objects int64  `json:"objects"`
	Bytes   int64  `json:"bytes"`
}

// sitesListed is how many sites the report lists, and siteFrames how many
// calls of each it names.
const sitesListed, siteFrames = 20, 3

// sites are the sites of the live objects of the last collection's heap
// profile.
func sites() []Site {
	// The records may grow as they are read: read again, with room for more.
	var records []runtime.MemProfileRecord
	n, ok := runtime.MemProfile(nil, true)
	for !ok {
		records = make([]runtime.MemProfileRecord, n+64)
		n, ok = runtime.MemProfile(records, true)
	}
	by := map[string]*Site{}
	rate := float64(runtime.MemProfileRate)
	for _, rec := range records[:n] {
		objects, bytes := rec.InUseObjects(), rec.InUseBytes()
		if objects == 0 {
			continue
		}
		// A sample stands for the allocations of its size it was one of.
		scale := 1 / (1 - math.Exp(-float64(bytes)/float64(objects)/rate))
		stack := siteOf(rec.Stack())
		st := by[stack]
		if st == nil {
			st = &Site{Stack: stack}
			by[stack] = st
		}
		st.Objects += int64(float64(objects) * scale)
		st.Bytes += int64(float64(bytes) * scale)
	}
	out := make([]Site, 0, len(by))
	for _, st := range by {
		out = append(out, *st)
	}
	return top(out, sitesListed, func(s Site) uint64 { return uint64(s.Objects) }, func(s Site) uint64 { return uint64(s.Bytes) })
}

// siteOf names the first siteFrames calls of pcs outside the runtime, each
// by its function and line, the package by its last element; the runtime's
// own allocations, by their first call.
func siteOf(pcs []uintptr) string {
	frames := runtime.CallersFrames(pcs)
	name := func(f runtime.Frame) string {
		return fmt.Sprintf("%s:%d", f.Function[strings.LastIndexByte(f.Function, '/')+1:], f.Line)
	}
	var first string
	var names []string
	for len(names) < siteFrames {
		f, more := frames.Next()
		if first == "" {
			first = name(f)
		}
		if !strings.HasPrefix(f.Function, "runtime.") {
			names = append(names, name(f))
		}
		if !more {
			break
		}
	}
	if len(names) == 0 {
		return first
	}
	return strings.Join(names, " < ")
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
// folder of Dir, named after the time, and returns the folder and the
// memory the process has as the Task Manager counts it (Memory.Resident).
// Call it on the main thread.
func Export() (string, uint64, error) {
	now := time.Now()
	dir := filepath.Join(Dir, "mem-"+now.Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	cpu := cpuSeconds()
	r := Report{
		Since: Since{Wall: now.Sub(last.at).Seconds(), CPU: cpu - last.cpu, Frames: mygoLog.frames()},
		Time:  now.Format(time.RFC3339), Started: started.Format(time.RFC3339), Uptime: now.Sub(started).Seconds(),
		GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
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
	r.Memory, r.MemoryAfterGC = memoryOf(r.Process), memoryOf(r.ProcessAfterGC)
	if Profiling {
		r.Sites = sites()
	}
	last.at, last.cpu = now, cpu
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", 0, err
	}
	if err := os.WriteFile(filepath.Join(dir, "mem.json"), data, 0o644); err != nil {
		return "", 0, err
	}
	if !Profiling {
		return dir, r.Memory.Resident, nil
	}
	f, err := os.Create(filepath.Join(dir, "heap.pprof"))
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	return dir, r.Memory.Resident, pprof.Lookup("heap").WriteTo(f, 0)
}

package diag

import (
	"cmp"
	"fmt"
	"slices"
	"syscall"
	"unsafe"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	virtualQuery       = kernel32.NewProc("VirtualQuery")
	getProcessHeaps    = kernel32.NewProc("GetProcessHeaps")
	enumProcessModules = kernel32.NewProc("K32EnumProcessModules")
	getModuleBaseName  = kernel32.NewProc("K32GetModuleBaseNameW")
)

// basicInfo is MEMORY_BASIC_INFORMATION of 64-bit Windows, which MyGo builds for.
type basicInfo struct {
	base, allocationBase uintptr
	allocationProtect    uint32
	partition            uint16
	size                 uintptr
	state, protect, kind uint32
}

const (
	memCommit  = 0x1000
	memPrivate = 0x20000
	memMapped  = 0x40000
	memImage   = 0x1000000
	// largestRegions is how many allocations the report lists: the Go heap's
	// arenas, the system heaps, and the largest of what libraries and drivers
	// allocate themselves, the GPU driver's among them.
	largestRegions = 40
)

// regions walks the process's address space (VirtualQuery) and sums what is
// committed by type, and the private memory by allocation.
func regions() *Regions {
	heaps := make([]uintptr, 256)
	n, _, _ := getProcessHeaps.Call(uintptr(len(heaps)), uintptr(unsafe.Pointer(&heaps[0])))
	heaps = heaps[:min(int(n), len(heaps))]
	r := &Regions{}
	byBase := map[uintptr]*Region{}
	var m basicInfo
	for at := uintptr(0); ; at = m.base + m.size {
		if got, _, _ := virtualQuery.Call(at, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m)); got == 0 {
			break
		}
		committed := m.state == memCommit
		switch {
		case m.kind == memPrivate:
			g := byBase[m.allocationBase]
			if g == nil {
				g = &Region{Base: fmt.Sprintf("%#x", m.allocationBase), Heap: slices.Contains(heaps, m.allocationBase)}
				byBase[m.allocationBase] = g
			}
			g.Reserved += uint64(m.size)
			if committed {
				g.Committed += uint64(m.size)
				r.Private += uint64(m.size)
			}
		case committed && m.kind == memMapped:
			r.Mapped += uint64(m.size)
		case committed && m.kind == memImage:
			r.Image += uint64(m.size)
		}
	}
	for _, g := range byBase {
		r.Largest = append(r.Largest, *g)
	}
	slices.SortFunc(r.Largest, func(a, b Region) int { return cmp.Compare(b.Committed, a.Committed) })
	r.Largest = r.Largest[:min(len(r.Largest), largestRegions)]
	r.Modules = modules()
	return r
}

// modules names the executables and libraries loaded in the process: the GPU's
// driver, an input method's, a web view's tell what may hold memory there.
func modules() []string {
	h, _ := syscall.GetCurrentProcess()
	mods := make([]uintptr, 1024)
	var need uint32
	enumProcessModules.Call(uintptr(h), uintptr(unsafe.Pointer(&mods[0])), uintptr(len(mods))*unsafe.Sizeof(mods[0]), uintptr(unsafe.Pointer(&need)))
	mods = mods[:min(int(need/uint32(unsafe.Sizeof(mods[0]))), len(mods))]
	names := make([]string, 0, len(mods))
	var name [260]uint16
	for _, m := range mods {
		n, _, _ := getModuleBaseName.Call(uintptr(h), m, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		names = append(names, syscall.UTF16ToString(name[:n]))
	}
	slices.Sort(names)
	return names
}

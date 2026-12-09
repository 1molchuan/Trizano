package diag

import (
	"fmt"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	virtualQuery             = kernel32.NewProc("VirtualQuery")
	queryWorkingSetEx        = kernel32.NewProc("K32QueryWorkingSetEx")
	getMappedFileName        = kernel32.NewProc("K32GetMappedFileNameW")
	getProcessHeaps          = kernel32.NewProc("GetProcessHeaps")
	heapLock                 = kernel32.NewProc("HeapLock")
	heapUnlock               = kernel32.NewProc("HeapUnlock")
	heapWalk                 = kernel32.NewProc("HeapWalk")
	getProcessHandleCount    = kernel32.NewProc("GetProcessHandleCount")
	createToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	thread32First            = kernel32.NewProc("Thread32First")
	thread32Next             = kernel32.NewProc("Thread32Next")
	getGuiResources          = syscall.NewLazyDLL("user32.dll").NewProc("GetGuiResources")
)

// basicInfo is MEMORY_BASIC_INFORMATION of 64-bit Windows, which MyGo builds for.
type basicInfo struct {
	base, allocationBase uintptr
	allocationProtect    uint32
	partition            uint16
	size                 uintptr
	state, protect, kind uint32
}

// workingSetInfo is PSAPI_WORKING_SET_EX_INFORMATION: a page, and whether it
// is in the working set (bit 0) and shared (bit 15).
type workingSetInfo struct{ page, attributes uintptr }

// heapEntry is PROCESS_HEAP_ENTRY, its union left out.
type heapEntry struct {
	data             uintptr
	size             uint32
	overhead, region uint8
	flags            uint16
	_                [3]uintptr
}

// threadEntry is THREADENTRY32.
type threadEntry struct {
	size, usage, id, owner uint32
	basePri, deltaPri      int32
	flags                  uint32
}

const (
	pageSize   = 4096
	memCommit  = 0x1000
	memReserve = 0x2000
	memPrivate = 0x20000
	memImage   = 0x1000000
	pageGuard  = 0x100
	// The protections of pages copied as they are written to.
	pageWriteCopy, pageExecuteWriteCopy = 0x08, 0x80
	snapThread                          = 0x4 // TH32CS_SNAPTHREAD
	// A heap's entry is a region of it, or a block in use.
	heapRegion, heapBusy = 0x1, 0x4
	// Blocks from this size have an allocation of their own.
	heapLargeBlock  = 512 << 10
	guiGDI, guiUSER = 0, 1
)

// protections names the protections of pages, by their low byte, and the
// modifiers above it.
var (
	protections = map[uint32]string{0x01: "none", 0x02: "r", 0x04: "rw", 0x08: "wc", 0x10: "x", 0x20: "rx", 0x40: "rwx", 0x80: "rwxc"}
	modifiers   = map[uint32]string{0x100: "guard", 0x200: "nocache", 0x400: "wcomb"}
)

// regions walks the process's address space (VirtualQuery), and counts what
// of each region is in its working set (QueryWorkingSetEx).
func regions() *Regions {
	h, _ := syscall.GetCurrentProcess()
	heaps := heapAllocations()
	lo, hi := goArenas()
	type allocation struct {
		Region
		protect map[string]bool
		stack   bool
	}
	private := map[uintptr]*allocation{}
	images, files := map[uintptr]*Module{}, map[string]*Module{}
	r := &Regions{}
	ws := make([]workingSetInfo, 16384)
	var m basicInfo
	for at := uintptr(0); ; at = m.base + m.size {
		if got, _, _ := virtualQuery.Call(at, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m)); got == 0 {
			break
		}
		if m.kind == memPrivate && (m.state == memCommit || m.state == memReserve) {
			a := private[m.allocationBase]
			if a == nil {
				a = &allocation{Region: Region{Base: fmt.Sprintf("%#x", m.allocationBase)}, protect: map[string]bool{}}
				if heaps[m.allocationBase] {
					a.What = "heap"
				}
				private[m.allocationBase] = a
			}
			a.Reserved += uint64(m.size)
			if m.state == memReserve {
				continue
			}
			res, _ := resident(h, ws, m.base, m.size)
			a.Committed += uint64(m.size)
			a.Resident += res
			a.protect[protections[m.protect&0xff]] = true
			for bit, name := range modifiers {
				if m.protect&bit != 0 {
					a.protect[name] = true
				}
			}
			a.stack = a.stack || m.protect&pageGuard != 0
			continue
		}
		if m.state != memCommit {
			continue
		}
		res, shared := resident(h, ws, m.base, m.size)
		if m.kind == memImage {
			mod := images[m.allocationBase]
			if mod == nil {
				mod = &Module{Name: mappedName(h, m.base)}
				images[m.allocationBase] = mod
			}
			mod.Committed += uint64(m.size)
			mod.Resident += res
			mod.Shared += shared
			if p := m.protect & 0xff; p == pageWriteCopy || p == pageExecuteWriteCopy {
				mod.CopyOnWrite += uint64(m.size)
				r.CopyOnWrite += uint64(m.size)
			}
			continue
		}
		name := mappedName(h, m.base)
		if name == "" {
			name = "(section in the page file)"
		}
		f := files[name]
		if f == nil {
			f = &Module{Name: name}
			files[name] = f
		}
		f.Committed += uint64(m.size)
		f.Resident += res
		f.Shared += shared
	}
	for base, a := range private {
		switch {
		case a.stack:
			r.Stacks.add(a.Committed, a.Resident, 0)
		case base >= lo && base < hi:
			r.Go.add(a.Committed, a.Resident, 0)
		case a.Committed > 0:
			names := make([]string, 0, len(a.protect))
			for p := range a.protect {
				names = append(names, p)
			}
			slices.Sort(names)
			a.Protect = strings.Join(names, ",")
			r.Other.add(a.Committed, a.Resident, 0)
			r.Sizes.add(a.Region)
			r.Largest = append(r.Largest, a.Region)
		}
	}
	r.Largest = top(r.Largest, largestRegions, func(g Region) uint64 { return g.Resident })
	for _, mod := range images {
		r.Images.add(mod.Committed, mod.Resident, mod.Shared)
		r.Modules = append(r.Modules, *mod)
	}
	r.Modules = top(r.Modules, largestModules, func(m Module) uint64 { return m.Resident + m.Shared })
	for _, f := range files {
		r.Mapped.add(f.Committed, f.Resident, f.Shared)
		r.Files = append(r.Files, *f)
	}
	r.Files = top(r.Files, largestFiles, func(m Module) uint64 { return m.Resident + m.Shared })
	r.Threads, r.Handles = threads(), handles()
	gdi, _, _ := getGuiResources.Call(uintptr(h), guiGDI)
	user, _, _ := getGuiResources.Call(uintptr(h), guiUSER)
	r.GDI, r.USER = int(gdi), int(user)
	return r
}

// heapAllocations are the allocations the process's heaps keep their blocks
// in, by base: their regions, and the blocks too large for one. The heaps are
// those of the system, of the C runtime and of libraries and drivers.
func heapAllocations() map[uintptr]bool {
	heaps := make([]uintptr, 256)
	n, _, _ := getProcessHeaps.Call(uintptr(len(heaps)), uintptr(unsafe.Pointer(&heaps[0])))
	out := map[uintptr]bool{}
	var m basicInfo
	for _, heap := range heaps[:min(int(n), len(heaps))] {
		heapLock.Call(heap)
		e := heapEntry{}
		for ok, _, _ := heapWalk.Call(heap, uintptr(unsafe.Pointer(&e))); ok != 0; ok, _, _ = heapWalk.Call(heap, uintptr(unsafe.Pointer(&e))) {
			if e.flags&heapRegion != 0 || e.flags&heapBusy != 0 && e.size >= heapLargeBlock {
				virtualQuery.Call(e.data, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
				out[m.allocationBase] = true
			}
		}
		heapUnlock.Call(heap)
	}
	return out
}

// resident counts the pages of size bytes from start that are in the
// process's working set, its own and shared, asking for them ws at a time.
func resident(h syscall.Handle, ws []workingSetInfo, start, size uintptr) (own, shared uint64) {
	for done := uintptr(0); done < size; {
		n := min(int((size-done)/pageSize), len(ws))
		for i := range n {
			ws[i] = workingSetInfo{page: start + done + uintptr(i)*pageSize}
		}
		queryWorkingSetEx.Call(uintptr(h), uintptr(unsafe.Pointer(&ws[0])), uintptr(n)*unsafe.Sizeof(ws[0]))
		for _, w := range ws[:n] {
			switch {
			case w.attributes&1 == 0:
			case w.attributes&0x8000 != 0:
				shared += pageSize
			default:
				own += pageSize
			}
		}
		done += uintptr(n) * pageSize
	}
	return own, shared
}

// mappedName is the file name of what is mapped at addr, "" for none.
func mappedName(h syscall.Handle, addr uintptr) string {
	var name [1024]uint16
	n, _, _ := getMappedFileName.Call(uintptr(h), addr, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	path := syscall.UTF16ToString(name[:n])
	return path[strings.LastIndexByte(path, '\\')+1:]
}

// threads counts the process's threads, in a snapshot of the system's.
func threads() int {
	snap, _, _ := createToolhelp32Snapshot.Call(snapThread, 0)
	defer syscall.CloseHandle(syscall.Handle(snap))
	pid := uint32(syscall.Getpid())
	t := threadEntry{size: uint32(unsafe.Sizeof(threadEntry{}))}
	n := 0
	for ok, _, _ := thread32First.Call(snap, uintptr(unsafe.Pointer(&t))); ok != 0; ok, _, _ = thread32Next.Call(snap, uintptr(unsafe.Pointer(&t))) {
		if t.owner == pid {
			n++
		}
	}
	return n
}

// handles is how many kernel handles the process has open.
func handles() int {
	h, _ := syscall.GetCurrentProcess()
	var n uint32
	getProcessHandleCount.Call(uintptr(h), uintptr(unsafe.Pointer(&n)))
	return int(n)
}

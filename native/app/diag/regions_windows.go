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
	getProcessHeaps          = kernel32.NewProc("GetProcessHeaps")
	getModuleBaseName        = kernel32.NewProc("K32GetModuleBaseNameW")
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

// threadEntry is THREADENTRY32.
type threadEntry struct {
	size, usage, id, owner uint32
	basePri, deltaPri      int32
	flags                  uint32
}

const (
	memCommit  = 0x1000
	memPrivate = 0x20000
	memMapped  = 0x40000
	memImage   = 0x1000000
	pageGuard  = 0x100
	// The protections whose pages a process wrote to, its own (read-write),
	// and may write to, copied as it does (copy on write).
	pageReadWrite, pageExecuteReadWrite = 0x04, 0x40
	pageWriteCopy, pageExecuteWriteCopy = 0x08, 0x80
	snapThread                          = 0x4 // TH32CS_SNAPTHREAD
	guiGDI, guiUSER                     = 0, 1
)

// protections names the protections of pages, by their low byte.
var protections = map[uint32]string{0x01: "none", 0x02: "r", 0x04: "rw", 0x08: "wc", 0x10: "x", 0x20: "rx", 0x40: "rwx", 0x80: "rwxc"}

// regions walks the process's address space (VirtualQuery): what is committed
// by type, the private memory by reservation, and each module's image.
func regions() *Regions {
	heaps := make([]uintptr, 256)
	n, _, _ := getProcessHeaps.Call(uintptr(len(heaps)), uintptr(unsafe.Pointer(&heaps[0])))
	heaps = heaps[:min(int(n), len(heaps))]
	lo, hi := goArenas()
	r := &Regions{}
	type reservation struct {
		Region
		protect map[string]bool
	}
	private := map[uintptr]*reservation{}
	images := map[uintptr]*Module{}
	var m basicInfo
	for at := uintptr(0); ; at = m.base + m.size {
		if got, _, _ := virtualQuery.Call(at, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m)); got == 0 {
			break
		}
		committed := m.state == memCommit
		switch m.kind {
		case memPrivate:
			g := private[m.allocationBase]
			if g == nil {
				g = &reservation{Region: Region{Base: fmt.Sprintf("%#x", m.allocationBase)}, protect: map[string]bool{}}
				switch {
				case m.allocationBase >= lo && m.allocationBase < hi:
					g.What = "go"
				case slices.Contains(heaps, m.allocationBase):
					g.What = "heap"
				}
				private[m.allocationBase] = g
			}
			g.Reserved += uint64(m.size)
			if !committed {
				break
			}
			g.Committed += uint64(m.size)
			g.protect[protections[m.protect&0xff]] = true
			if m.protect&pageGuard != 0 {
				g.protect["guard"] = true
				if g.What == "" {
					g.What = "stack"
				}
			}
			r.Private += uint64(m.size)
			if g.What == "go" {
				r.Go += uint64(m.size)
			}
		case memMapped:
			if committed {
				r.Mapped += uint64(m.size)
			}
		case memImage:
			if !committed {
				break
			}
			r.Image += uint64(m.size)
			mod := images[m.allocationBase]
			if mod == nil {
				mod = &Module{Name: moduleName(m.allocationBase)}
				images[m.allocationBase] = mod
			}
			mod.Committed += uint64(m.size)
			switch m.protect & 0xff {
			case pageReadWrite, pageExecuteReadWrite:
				mod.Writable += uint64(m.size)
			case pageWriteCopy, pageExecuteWriteCopy:
				mod.CopyOnWrite += uint64(m.size)
			}
		}
	}
	r.Rest = r.Private - r.Go
	for _, g := range private {
		if g.Committed == 0 {
			continue
		}
		names := make([]string, 0, len(g.protect))
		for p := range g.protect {
			names = append(names, p)
		}
		slices.Sort(names)
		g.Protect = strings.Join(names, ",")
		r.Largest = append(r.Largest, g.Region)
	}
	r.Largest = top(r.Largest, largestRegions, func(g Region) uint64 { return g.Committed })
	for _, mod := range images {
		r.Modules = append(r.Modules, *mod)
	}
	r.Modules = top(r.Modules, largestModules, func(m Module) uint64 { return m.Writable })
	r.Threads, r.Handles = threads(), handles()
	h, _ := syscall.GetCurrentProcess()
	gdi, _, _ := getGuiResources.Call(uintptr(h), guiGDI)
	user, _, _ := getGuiResources.Call(uintptr(h), guiUSER)
	r.GDI, r.USER = int(gdi), int(user)
	return r
}

// moduleName is the file name of the module loaded at base.
func moduleName(base uintptr) string {
	h, _ := syscall.GetCurrentProcess()
	var name [260]uint16
	n, _, _ := getModuleBaseName.Call(uintptr(h), base, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	return syscall.UTF16ToString(name[:n])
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

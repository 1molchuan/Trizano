package diag

import (
	"syscall"
	"unsafe"
)

var createDXGIFactory1 = syscall.NewLazyDLL("dxgi.dll").NewProc("CreateDXGIFactory1")

var (
	iidFactory1 = syscall.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidAdapter3 = syscall.GUID{Data1: 0x645967a4, Data2: 0x1392, Data3: 0x4310, Data4: [8]byte{0xa7, 0x98, 0x80, 0x53, 0xce, 0x3e, 0x93, 0xfd}}
)

// The methods called, by their place in their interface's table.
const (
	queryInterface, release = 0, 2       // IUnknown
	enumAdapters1           = 12         // IDXGIFactory1
	getDesc1                = 10         // IDXGIAdapter1
	queryVideoMemoryInfo    = 14         // IDXGIAdapter3
	adapterFlagSoftware     = 2          // DXGI_ADAPTER_FLAG_SOFTWARE
	errNotFound             = 0x887a0002 // DXGI_ERROR_NOT_FOUND: no adapter of that index
)

// adapterDesc is DXGI_ADAPTER_DESC1.
type adapterDesc struct {
	description                                   [128]uint16
	vendor, device, subSys, revision              uint32
	dedicatedVideo, dedicatedSystem, sharedSystem uintptr
	luid                                          [2]uint32
	flags                                         uint32
}

// memoryInfo is DXGI_QUERY_VIDEO_MEMORY_INFO.
type memoryInfo struct {
	budget, usage, availableForReservation, reservation uint64
}

// gpu lists the system's adapters, each with what this process uses of it.
func gpu() []Adapter {
	var factory uintptr
	if r, _, _ := createDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidFactory1)), uintptr(unsafe.Pointer(&factory))); uint32(r) != 0 {
		return nil
	}
	defer comCall(factory, release)
	var out []Adapter
	for i := uintptr(0); ; i++ {
		var adapter uintptr
		if uint32(comCall(factory, enumAdapters1, i, uintptr(unsafe.Pointer(&adapter)))) == errNotFound {
			return out
		}
		var d adapterDesc
		comCall(adapter, getDesc1, uintptr(unsafe.Pointer(&d)))
		a := Adapter{Name: syscall.UTF16ToString(d.description[:]), Software: d.flags&adapterFlagSoftware != 0,
			DedicatedVideo: uint64(d.dedicatedVideo), DedicatedSystem: uint64(d.dedicatedSystem), SharedSystem: uint64(d.sharedSystem)}
		var a3 uintptr
		if uint32(comCall(adapter, queryInterface, uintptr(unsafe.Pointer(&iidAdapter3)), uintptr(unsafe.Pointer(&a3)))) == 0 {
			var local, nonLocal memoryInfo
			comCall(a3, queryVideoMemoryInfo, 0, 0, uintptr(unsafe.Pointer(&local)))
			comCall(a3, queryVideoMemoryInfo, 0, 1, uintptr(unsafe.Pointer(&nonLocal)))
			a.LocalUsage, a.LocalBudget, a.NonLocalUsage, a.NonLocalBudget = local.usage, local.budget, nonLocal.usage, nonLocal.budget
			comCall(a3, release)
		}
		comCall(adapter, release)
		out = append(out, a)
	}
}

// comCall calls method i of a COM object; the pointers passed as uintptr stay
// valid until it returns.
//
//go:uintptrescapes
func comCall(obj uintptr, i int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(pointer(obj))
	fn := *(*uintptr)(unsafe.Add(pointer(vtbl), i*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// pointer is a COM object's address as a pointer, which go vet takes from a
// uintptr this way alone.
func pointer(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }

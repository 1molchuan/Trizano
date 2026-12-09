package diag

import (
	"syscall"
	"unsafe"
)

// counters is PROCESS_MEMORY_COUNTERS_EX.
type counters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
}

var getProcessMemoryInfo = syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

// process is what GetProcessMemoryInfo tells, in bytes: the working set, the peak one,
// and the private commit that the task manager's "memory" is.
func process() map[string]uint64 {
	var c counters
	c.cb = uint32(unsafe.Sizeof(c))
	h, _ := syscall.GetCurrentProcess()
	if r, _, _ := getProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); r == 0 {
		return nil
	}
	return map[string]uint64{
		"WorkingSetSize": uint64(c.WorkingSetSize), "PeakWorkingSetSize": uint64(c.PeakWorkingSetSize),
		"PrivateUsage": uint64(c.PrivateUsage), "PagefileUsage": uint64(c.PagefileUsage),
	}
}

package diag

import (
	"syscall"
	"unsafe"
)

// counters is PROCESS_MEMORY_COUNTERS_EX2 (Windows 10 1809 and later).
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
	PrivateWorkingSetSize      uintptr
	SharedCommitUsage          uint64
}

var getProcessMemoryInfo = syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

// process is what GetProcessMemoryInfo tells, in bytes: the working set and its
// peak; the private working set, which the task manager's "memory" column shows; the
// private commit (PrivateUsage, its "commit size"), which counts memory committed
// and never touched too; and the commit of sections the process shares.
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
		"PrivateWorkingSetSize": uint64(c.PrivateWorkingSetSize), "SharedCommitUsage": c.SharedCommitUsage,
	}
}

// cpuSeconds is the CPU time the process has used, its threads' together.
func cpuSeconds() float64 {
	var created, exited, kernel, user syscall.Filetime
	h, _ := syscall.GetCurrentProcess()
	syscall.GetProcessTimes(h, &created, &exited, &kernel, &user)
	ticks := func(f syscall.Filetime) float64 { return float64(uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime)) }
	return (ticks(kernel) + ticks(user)) / 1e7 // Filetime counts 100 ns
}

// memoryOf is p as the Task Manager counts it: its private working set, and
// its private commit.
func memoryOf(p map[string]uint64) Memory {
	return Memory{Resident: p["PrivateWorkingSetSize"], Committed: p["PrivateUsage"]}
}

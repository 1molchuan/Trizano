package node

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")

	cpuMu     sync.Mutex
	prevTotal uint64
	prevIdle  uint64
)

// memoryStatusEx is MEMORYSTATUSEX.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// sampleHealth reads the machine's CPU, memory and disk use and uptime.
// Windows keeps no load average.
func sampleHealth(homeDir string) *nodev1.NodeHealth {
	h := &nodev1.NodeHealth{SampleTime: timestamppb.Now(), UptimeSeconds: uint64(windows.DurationSinceBoot().Seconds())}

	// CPU from the system's idle, kernel (idle included) and user times
	// since the last sample.
	var idle, kernel, user windows.Filetime
	if r, _, _ := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r != 0 {
		total := filetime(kernel) + filetime(user)
		cpuMu.Lock()
		if prevTotal > 0 && total > prevTotal {
			dTotal, dIdle := total-prevTotal, filetime(idle)-prevIdle
			h.CpuPercent = float64(dTotal-dIdle) * 100 / float64(dTotal)
		}
		prevTotal, prevIdle = total, filetime(idle)
		cpuMu.Unlock()
	}

	mem := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&mem))); r != 0 {
		h.MemTotalBytes, h.MemUsedBytes = mem.TotalPhys, mem.TotalPhys-mem.AvailPhys
	}

	if dir, err := windows.UTF16PtrFromString(homeDir); err == nil {
		var avail, total, free uint64
		if windows.GetDiskFreeSpaceEx(dir, &avail, &total, &free) == nil {
			h.DiskTotalBytes, h.DiskUsedBytes = total, total-avail
		}
	}
	return h
}

func filetime(ft windows.Filetime) uint64 { return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime) }

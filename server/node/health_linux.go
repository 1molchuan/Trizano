//go:build linux

package node

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

var (
	cpuMu     sync.Mutex
	prevTotal uint64
	prevIdle  uint64
)

func sampleHealth(homeDir string) *nodev1.NodeHealth {
	h := &nodev1.NodeHealth{SampleTime: timestamppb.Now()}

	// CPU % via delta of /proc/stat aggregate line.
	if total, idle, ok := readProcCPU(); ok {
		cpuMu.Lock()
		if prevTotal > 0 && total > prevTotal {
			dTotal := total - prevTotal
			dIdle := idle - prevIdle
			if dTotal > 0 && dTotal >= dIdle {
				h.CpuPercent = float64(dTotal-dIdle) * 100 / float64(dTotal)
			}
		}
		prevTotal, prevIdle = total, idle
		cpuMu.Unlock()
	}

	// Memory via /proc/meminfo.
	if f, err := os.Open("/proc/meminfo"); err == nil {
		var memTotal, memAvail uint64
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 2 {
				continue
			}
			val, _ := strconv.ParseUint(fields[1], 10, 64)
			switch fields[0] {
			case "MemTotal:":
				memTotal = val * 1024
			case "MemAvailable:":
				memAvail = val * 1024
			}
		}
		f.Close()
		h.MemTotalBytes = memTotal
		if memTotal >= memAvail {
			h.MemUsedBytes = memTotal - memAvail
		}
	}

	// Load average via /proc/loadavg.
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		if fields := strings.Fields(string(data)); len(fields) >= 1 {
			h.Load_1M, _ = strconv.ParseFloat(fields[0], 64)
		}
	}

	// Uptime via /proc/uptime.
	if data, err := os.ReadFile("/proc/uptime"); err == nil {
		if fields := strings.Fields(string(data)); len(fields) >= 1 {
			if secs, err := strconv.ParseFloat(fields[0], 64); err == nil && secs > 0 {
				h.UptimeSeconds = uint64(secs)
			}
		}
	}

	// Disk usage via statfs on homeDir (or /).
	target := homeDir
	if target == "" {
		target = "/"
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(target, &fs); err == nil {
		bsize := uint64(fs.Bsize)
		h.DiskTotalBytes = fs.Blocks * bsize
		avail := fs.Bavail * bsize
		if h.DiskTotalBytes >= avail {
			h.DiskUsedBytes = h.DiskTotalBytes - avail
		}
	}

	return h
}

func readProcCPU() (total, idle uint64, ok bool) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0, false
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, false
	}
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			continue
		}
		total += v
		if i == 4 || i == 5 { // idle + iowait
			idle += v
		}
	}
	return total, idle, total > 0
}

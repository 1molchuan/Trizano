//go:build darwin

package node

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

func sampleHealth(homeDir string) *nodev1.NodeHealth {
	h := &nodev1.NodeHealth{SampleTime: timestamppb.Now()}

	// Total RAM via sysctl hw.memsize.
	if out, err := exec.Command("sysctl", "-n", "hw.memsize").Output(); err == nil {
		h.MemTotalBytes, _ = strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	}

	// Used RAM via vm_stat (active + wired + compressed pages).
	if out, err := exec.Command("vm_stat").Output(); err == nil {
		pageSize := uint64(4096)
		var active, wired, compressed uint64
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "page size of ") {
				parts := strings.Split(line, "page size of ")
				if len(parts) == 2 {
					num := strings.Fields(parts[1])[0]
					if ps, err := strconv.ParseUint(num, 10, 64); err == nil && ps > 0 {
						pageSize = ps
					}
				}
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			n, _ := strconv.ParseUint(strings.TrimRight(strings.TrimSpace(v), "."), 10, 64)
			switch strings.TrimSpace(k) {
			case "Pages active":
				active = n
			case "Pages wired down":
				wired = n
			case "Pages occupied by compressor":
				compressed = n
			}
		}
		h.MemUsedBytes = (active + wired + compressed) * pageSize
		if h.MemTotalBytes > 0 && h.MemUsedBytes > h.MemTotalBytes {
			h.MemUsedBytes = h.MemTotalBytes
		}
	}

	// Load average via sysctl vm.loadavg -> "{ 1.23 1.45 1.67 }".
	if out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output(); err == nil {
		clean := strings.Trim(strings.TrimSpace(string(out)), "{}")
		if fields := strings.Fields(clean); len(fields) >= 1 {
			h.Load_1M, _ = strconv.ParseFloat(fields[0], 64)
		}
	}

	// CPU % approximation from 1m load normalized by logical CPUs (fast & zero-CGO).
	if cpus := runtime.NumCPU(); cpus > 0 && h.Load_1M > 0 {
		pct := (h.Load_1M / float64(cpus)) * 100
		if pct > 100 {
			pct = 100
		}
		h.CpuPercent = pct
	}

	// Boot time via sysctl kern.boottime -> "{ sec = 1700000000, usec = 0 } ...".
	if out, err := exec.Command("sysctl", "-n", "kern.boottime").Output(); err == nil {
		s := string(out)
		if idx := strings.Index(s, "sec = "); idx >= 0 {
			rest := s[idx+len("sec = "):]
			if end := strings.IndexAny(rest, ", }"); end > 0 {
				if sec, err := strconv.ParseInt(rest[:end], 10, 64); err == nil {
					if up := time.Now().Unix() - sec; up > 0 {
						h.UptimeSeconds = uint64(up)
					}
				}
			}
		}
	}

	// Disk usage via statfs.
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

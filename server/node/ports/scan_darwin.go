//go:build darwin

package ports

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
)

func scanListeningPorts(ctx context.Context) ([]rawPort, error) {
	out, err := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pcn").Output()
	if err != nil && len(out) == 0 {
		return nil, err
	}
	type entry struct {
		pid  uint32
		proc string
		port uint32
	}
	var entries []entry
	var curPID uint32
	var curProc string
	for _, line := range strings.Split(string(out), "\n") {
		if len(line) < 2 {
			continue
		}
		val := line[1:]
		switch line[0] {
		case 'p':
			v, err := strconv.ParseUint(val, 10, 32)
			if err == nil {
				curPID = uint32(v)
				curProc = ""
			}
		case 'c':
			curProc = val
		case 'n':
			if curPID == 0 {
				continue
			}
			idx := strings.LastIndex(val, ":")
			if idx < 0 {
				continue
			}
			pStr := strings.TrimSpace(val[idx+1:])
			p, err := strconv.ParseUint(pStr, 10, 16)
			if err != nil || p == 0 {
				continue
			}
			entries = append(entries, entry{pid: curPID, proc: curProc, port: uint32(p)})
		}
	}
	if len(entries) == 0 {
		return nil, nil
	}

	cwdByPID := make(map[uint32]string)
	cmdByPID := make(map[uint32]string)
	res := make([]rawPort, 0, len(entries))
	for _, e := range entries {
		cwd, ok := cwdByPID[e.pid]
		if !ok {
			cwd = lsofCwd(ctx, e.pid)
			cwdByPID[e.pid] = cwd
			cmdByPID[e.pid] = psCommand(ctx, e.pid)
		}
		res = append(res, rawPort{
			Port:    e.port,
			PID:     e.pid,
			Process: e.proc,
			Cmdline: cmdByPID[e.pid],
			Cwd:     cwd,
		})
	}
	return res, nil
}

func lsofCwd(ctx context.Context, pid uint32) string {
	out, err := exec.CommandContext(ctx, "lsof", "-a", "-p", strconv.FormatUint(uint64(pid), 10), "-d", "cwd", "-Fn").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") {
			return strings.TrimSpace(line[1:])
		}
	}
	return ""
}

func psCommand(ctx context.Context, pid uint32) string {
	out, err := exec.CommandContext(ctx, "ps", "-p", strconv.FormatUint(uint64(pid), 10), "-o", "command=").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

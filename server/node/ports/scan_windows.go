//go:build windows

package ports

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func scanListeningPorts(ctx context.Context) ([]rawPort, error) {
	out, err := exec.CommandContext(ctx, "netstat.exe", "-ano", "-p", "TCP").Output()
	if err != nil {
		return nil, err
	}
	type pair struct {
		port uint32
		pid  uint32
	}
	var pairs []pair
	needPIDs := make(map[uint32]bool)
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") {
			continue
		}
		// Listening rows have a zero foreign address (0.0.0.0:0 or [::]:0); this
		// avoids relying on localized state names like "LISTENING" / "侦听".
		foreign := fields[2]
		if foreign != "0.0.0.0:0" && foreign != "[::]:0" {
			continue
		}
		local := fields[1]
		idx := strings.LastIndex(local, ":")
		if idx < 0 {
			continue
		}
		port, err := strconv.ParseUint(local[idx+1:], 10, 16)
		if err != nil || port == 0 {
			continue
		}
		pid, err := strconv.ParseUint(fields[len(fields)-1], 10, 32)
		if err != nil || pid == 0 {
			continue
		}
		pairs = append(pairs, pair{port: uint32(port), pid: uint32(pid)})
		needPIDs[uint32(pid)] = true
	}
	if len(pairs) == 0 {
		return nil, nil
	}

	names := snapshotProcessNames()
	cmdlines := queryProcessCmdlines(ctx, needPIDs)
	res := make([]rawPort, 0, len(pairs))
	for _, p := range pairs {
		res = append(res, rawPort{
			Port:    p.port,
			PID:     p.pid,
			Process: names[p.pid],
			Cmdline: cmdlines[p.pid],
		})
	}
	return res, nil
}

func snapshotProcessNames() map[uint32]string {
	out := make(map[uint32]string)
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return out
	}
	for {
		out[entry.ProcessID] = windows.UTF16ToString(entry.ExeFile[:])
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return out
}

func queryProcessCmdlines(ctx context.Context, pids map[uint32]bool) map[uint32]string {
	out := make(map[uint32]string)
	if len(pids) == 0 {
		return out
	}
	var ids []string
	for pid := range pids {
		ids = append(ids, strconv.FormatUint(uint64(pid), 10))
	}
	script := "$p=@(" + strings.Join(ids, ",") + "); Get-CimInstance Win32_Process | Where-Object { $p -contains $_.ProcessId } | Select-Object ProcessId,CommandLine | ConvertTo-Json -Compress"
	raw, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil || len(raw) == 0 {
		return out
	}
	type row struct {
		ProcessId   uint32 `json:"ProcessId"`
		CommandLine string `json:"CommandLine"`
	}
	var rows []row
	if err := json.Unmarshal(raw, &rows); err != nil {
		var single row
		if json.Unmarshal(raw, &single) == nil && single.ProcessId != 0 {
			rows = []row{single}
		}
	}
	for _, r := range rows {
		out[r.ProcessId] = r.CommandLine
	}
	return out
}

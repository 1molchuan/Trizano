//go:build linux

package ports

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func scanListeningPorts(_ context.Context) ([]rawPort, error) {
	uid := os.Getuid()
	inodes := make(map[string]uint32)
	for _, procFile := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		parseProcNetTCP(procFile, uid, inodes)
	}
	if len(inodes) == 0 {
		return nil, nil
	}

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []rawPort
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		fdDir := filepath.Join("/proc", entry.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		var matchedPorts []uint32
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			if !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
				continue
			}
			inode := target[len("socket:[") : len(target)-1]
			if port, ok := inodes[inode]; ok {
				matchedPorts = append(matchedPorts, port)
			}
		}
		if len(matchedPorts) == 0 {
			continue
		}
		procDir := filepath.Join("/proc", entry.Name())
		comm := readTrimmed(filepath.Join(procDir, "comm"))
		cmdline := readCmdline(filepath.Join(procDir, "cmdline"))
		cwd, _ := os.Readlink(filepath.Join(procDir, "cwd"))
		for _, port := range matchedPorts {
			out = append(out, rawPort{
				Port:    port,
				PID:     uint32(pid),
				Process: comm,
				Cmdline: cmdline,
				Cwd:     cwd,
			})
		}
	}
	return out, nil
}

func parseProcNetTCP(path string, wantUID int, inodes map[string]uint32) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	// Skip header line.
	if !sc.Scan() {
		return
	}
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		// sl local_address rem_address st tx_queue:rx_queue tr:tm->when retrnsmt uid timeout inode
		if len(fields) < 10 {
			continue
		}
		// 0A = TCP_LISTEN.
		if fields[3] != "0A" {
			continue
		}
		uid, err := strconv.Atoi(fields[7])
		if err != nil || uid != wantUID {
			continue
		}
		inode := fields[9]
		if inode == "0" || inode == "" {
			continue
		}
		_, portHex, ok := strings.Cut(fields[1], ":")
		if !ok {
			continue
		}
		port, err := strconv.ParseUint(portHex, 16, 16)
		if err != nil || port == 0 {
			continue
		}
		inodes[inode] = uint32(port)
	}
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readCmdline(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return ""
	}
	parts := strings.Split(string(b), "\x00")
	var nonEmpty []string
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, " ")
}

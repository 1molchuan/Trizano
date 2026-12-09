//go:build unix && !linux

package lsp

import (
	"bufio"
	"bytes"
	"os/exec"
	"strconv"
	"strings"
)

// residentBytes is the resident memory of the processes in the group pid
// leads, from ps.
func residentBytes(pid int) (int64, error) {
	out, err := exec.Command("ps", "-A", "-o", "pgid=,rss=").Output()
	if err != nil {
		return 0, err
	}
	var kib int64
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || fields[0] != strconv.Itoa(pid) {
			continue
		}
		rss, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return 0, err
		}
		kib += rss
	}
	return kib << 10, scanner.Err()
}

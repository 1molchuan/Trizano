package diag

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// process is the process's smaps_rollup, in bytes.
func process() map[string]uint64 {
	f, err := os.Open("/proc/self/smaps_rollup")
	if err != nil {
		return nil
	}
	defer f.Close()
	out := map[string]uint64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		fields := strings.Fields(rest)
		if !ok || len(fields) != 2 {
			continue
		}
		if kb, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
			out[name] = kb * 1024
		}
	}
	return out
}

// memoryOf is p's private pages in memory, as Windows counts them: the
// anonymous ones. Linux has no commit.
func memoryOf(p map[string]uint64) Memory {
	return Memory{Resident: p["Anonymous"]}
}

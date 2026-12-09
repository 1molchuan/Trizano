package diag

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// regions walks the process's mappings (/proc/self/smaps): what is anonymous,
// resident of files and shared, the anonymous mappings, and each file's.
func regions() *Regions {
	f, err := os.Open("/proc/self/smaps")
	if err != nil {
		return nil
	}
	defer f.Close()
	lo, hi := goArenas()
	r := &Regions{}
	files := map[string]*Module{}
	// m is the mapping being read: its start, protections and name, and the
	// fields of it read so far, in bytes.
	var m struct {
		start       uintptr
		perms, name string
		size        uint64
		fields      map[string]uint64
	}
	flush := func() {
		if m.fields == nil {
			return
		}
		anon, rss := m.fields["Anonymous"], m.fields["Rss"]
		r.Private += anon
		switch {
		case strings.HasPrefix(m.name, "/memfd:") || strings.HasPrefix(m.name, "/dev/shm/") || strings.HasPrefix(m.name, "/SYSV"):
			r.Mapped += rss
		case strings.HasPrefix(m.name, "/"):
			r.Image += rss - anon
			mod := files[m.name]
			if mod == nil {
				mod = &Module{Name: m.name}
				files[m.name] = mod
			}
			mod.Committed += rss
			mod.Writable += m.fields["Private_Dirty"]
		}
		if anon == 0 {
			return
		}
		g := Region{Base: "0x" + strconv.FormatUint(uint64(m.start), 16), Committed: anon, Reserved: m.size, Protect: protectOf(m.perms)}
		switch {
		case m.start >= lo && m.start < hi:
			g.What = "go"
			r.Go += anon
		case strings.HasPrefix(m.name, "["):
			g.What = m.name
		}
		r.Largest = append(r.Largest, g)
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		name, rest, _ := strings.Cut(line, ":")
		if fields := strings.Fields(rest); len(fields) == 2 && fields[1] == "kB" && !strings.Contains(name, " ") {
			kb, _ := strconv.ParseUint(fields[0], 10, 64)
			m.fields[name] = kb * 1024
			continue
		}
		if !strings.Contains(line, "-") || strings.HasPrefix(line, "VmFlags") {
			continue
		}
		flush()
		parts := strings.Fields(line)
		span, _, _ := strings.Cut(parts[0], "-")
		start, _ := strconv.ParseUint(span, 16, 64)
		end, _ := strconv.ParseUint(parts[0][len(span)+1:], 16, 64)
		m.start, m.perms, m.size, m.name, m.fields = uintptr(start), parts[1], end-start, "", map[string]uint64{}
		if len(parts) > 5 {
			m.name = strings.Join(parts[5:], " ")
		}
	}
	flush()
	r.Rest = r.Private - r.Go
	r.Largest = top(r.Largest, largestRegions, func(g Region) uint64 { return g.Committed })
	for _, mod := range files {
		r.Modules = append(r.Modules, *mod)
	}
	r.Modules = top(r.Modules, largestModules, func(m Module) uint64 { return m.Writable })
	tasks, _ := os.ReadDir("/proc/self/task")
	fds, _ := os.ReadDir("/proc/self/fd")
	r.Threads, r.Handles = len(tasks), len(fds)
	return r
}

// protectOf names a mapping's protections as the Windows walk does: r, rw, rx,
// rwx, none.
func protectOf(perms string) string {
	out := strings.ReplaceAll(perms[:3], "-", "")
	if out == "" {
		return "none"
	}
	return out
}

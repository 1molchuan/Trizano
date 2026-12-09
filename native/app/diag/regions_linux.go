package diag

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// regions walks the process's mappings (/proc/self/smaps) into the parts the
// Windows walk has. Linux commits what a mapping private and writable can
// hold, and counts as private what of a file only this process maps (as
// Memory does): an image's pages are private there, shared on Windows.
// Modules are the files mapped executable, Files the rest, and Mapped the
// views of files and shared memory that are not modules; a thread's stack is
// the anonymous mapping right above a guard page, or [stack].
func regions() *Regions {
	f, err := os.Open("/proc/self/smaps")
	if err != nil {
		return nil
	}
	defer f.Close()
	lo, hi := goArenas()
	r := &Regions{}
	files, exec := map[string]*Module{}, map[string]bool{}
	// m is the mapping being read: where it starts and ends, its protections
	// and name, and the fields of it read so far, in bytes; guard is where
	// the guard page before it ended, if there was one.
	var m struct {
		start, end  uint64
		perms, name string
		fields      map[string]uint64
	}
	var guard uint64
	flush := func() {
		if m.fields == nil {
			return
		}
		size := m.end - m.start
		own, shared := m.fields["Private_Clean"]+m.fields["Private_Dirty"], m.fields["Shared_Clean"]+m.fields["Shared_Dirty"]
		var committed uint64
		if m.perms[1] == 'w' && m.perms[3] == 'p' {
			committed = size
		}
		anonymous := m.name == "" || strings.HasPrefix(m.name, "[")
		wasGuard := guard == m.start
		guard = 0
		switch {
		case !anonymous || m.perms[3] == 's':
			name := m.name
			if name == "" {
				name = "(shared memory)"
			}
			mod := files[name]
			if mod == nil {
				mod = &Module{Name: name}
				files[name] = mod
			}
			mod.Committed += committed
			mod.Resident += own
			mod.Shared += shared
			if committed > 0 {
				mod.CopyOnWrite += committed - m.fields["Anonymous"]
			}
			exec[name] = exec[name] || m.perms[2] == 'x'
		case m.start >= uint64(lo) && m.start < uint64(hi):
			r.Go.add(committed, own, shared)
		case m.name == "[stack]" || wasGuard:
			r.Stacks.add(committed, own, shared)
		case m.perms == "---p" && size == pageSize:
			guard = m.end
		case committed > 0 || own > 0:
			g := Region{Base: "0x" + strconv.FormatUint(m.start, 16), Committed: committed, Resident: own, Reserved: size, Protect: protectOf(m.perms), What: m.name}
			r.Other.add(committed, own, shared)
			r.Sizes.add(g)
			r.Largest = append(r.Largest, g)
		}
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
		start, end, _ := strings.Cut(parts[0], "-")
		m.start, _ = strconv.ParseUint(start, 16, 64)
		m.end, _ = strconv.ParseUint(end, 16, 64)
		m.perms, m.name, m.fields = parts[1], "", map[string]uint64{}
		if len(parts) > 5 {
			m.name = strings.Join(parts[5:], " ")
		}
	}
	flush()
	r.Largest = top(r.Largest, largestRegions, func(g Region) uint64 { return g.Resident })
	for name, mod := range files {
		if exec[name] {
			r.Images.add(mod.Committed, mod.Resident, mod.Shared)
			r.CopyOnWrite += mod.CopyOnWrite
			r.Modules = append(r.Modules, *mod)
		} else {
			r.Mapped.add(mod.Committed, mod.Resident, mod.Shared)
			r.Files = append(r.Files, *mod)
		}
	}
	r.Modules = top(r.Modules, largestModules, func(m Module) uint64 { return m.Resident + m.Shared })
	r.Files = top(r.Files, largestFiles, func(m Module) uint64 { return m.Resident + m.Shared })
	tasks, _ := os.ReadDir("/proc/self/task")
	fds, _ := os.ReadDir("/proc/self/fd")
	r.Threads, r.Handles = len(tasks), len(fds)
	return r
}

// pageSize is the size of a page, of a guard page.
const pageSize = 4096

// protectOf names a mapping's protections as the Windows walk does: r, rw, rx,
// rwx, none.
func protectOf(perms string) string {
	out := strings.ReplaceAll(perms[:3], "-", "")
	if out == "" {
		return "none"
	}
	return out
}

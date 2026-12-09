package ide

import "github.com/egoist/mygo/ui"

// The edit-location history of a workspace (history.ts).

// Location is a place in a file, the line and the column from 1.
type Location struct {
	Path         string
	Line, Column int
}

// Stack is the places visited and where the history stands among them.
type Stack struct {
	Entries []Location
	Index   int
}

const (
	// maxLocations is how many places the history keeps (MAX_ENTRIES).
	maxLocations = 50
	// jumpLines is how far a move in the same file counts as a jump of its
	// own (JUMP_LINES); a nearer one only updates the place.
	jumpLines = 10
)

func emptyStack() Stack { return Stack{Index: -1} }

// Push records a place: a move near the last in the same file updates it in
// place; a jump or another file pushes and drops what was forward.
func (s Stack) Push(loc Location) Stack {
	if s.Index >= 0 {
		cur := s.Entries[s.Index]
		if cur.Path == loc.Path {
			if cur == loc {
				return s
			}
			if d := loc.Line - cur.Line; d < jumpLines && -d < jumpLines {
				entries := append([]Location(nil), s.Entries...)
				entries[s.Index] = loc
				return Stack{entries, s.Index}
			}
		}
	}
	return s.jump(loc)
}

// jump pushes a place, however near the last, and drops what was forward.
func (s Stack) jump(loc Location) Stack {
	if s.Index >= 0 && s.Entries[s.Index] == loc {
		return s
	}
	next := append(append([]Location(nil), s.Entries[:s.Index+1]...), loc)
	if len(next) > maxLocations {
		next = next[len(next)-maxLocations:]
	}
	return Stack{next, len(next) - 1}
}

// CanBack and CanForward say whether there is a place before or after.
func (s Stack) CanBack() bool    { return s.Index > 0 }
func (s Stack) CanForward() bool { return s.Index >= 0 && s.Index < len(s.Entries)-1 }

// Back steps to the place before; ok is false when there is none.
func (s Stack) Back() (Stack, Location, bool) {
	if !s.CanBack() {
		return s, Location{}, false
	}
	s.Index--
	return s, s.Entries[s.Index], true
}

// Forward steps to the place after.
func (s Stack) Forward() (Stack, Location, bool) {
	if !s.CanForward() {
		return s, Location{}, false
	}
	s.Index++
	return s, s.Entries[s.Index], true
}

// History is the stacks of the workspaces, which the window's buttons follow.
type History struct {
	stacks map[string]*ui.Signal[Stack]
}

func newHistory() *History { return &History{stacks: map[string]*ui.Signal[Stack]{}} }

func (h *History) of(wsKey string) *ui.Signal[Stack] {
	s, ok := h.stacks[wsKey]
	if !ok {
		s = ui.NewSignalFunc(emptyStack(), func(a, b Stack) bool {
			return a.Index == b.Index && len(a.Entries) == len(b.Entries) && sameEntries(a, b)
		})
		h.stacks[wsKey] = s
	}
	return s
}

func sameEntries(a, b Stack) bool {
	for i := range a.Entries {
		if a.Entries[i] != b.Entries[i] {
			return false
		}
	}
	return true
}

// Record records a place of the workspace.
func (h *History) Record(wsKey string, loc Location) {
	s := h.of(wsKey)
	s.Set(s.Peek().Push(loc))
}

// Jump records a place gone to on purpose, as a definition: a place of its
// own, however near the last.
func (h *History) Jump(wsKey string, loc Location) {
	s := h.of(wsKey)
	s.Set(s.Peek().jump(loc))
}

// Moved makes the places follow files renamed or moved (rebase gives the path a
// file is at now, "" for one deleted, ok false for one that stayed): the
// places of deleted files go.
func (h *History) Moved(wsKey string, rebase func(path string) (string, bool)) {
	sig := h.of(wsKey)
	st := sig.Peek()
	var entries []Location
	index := st.Index
	for i, loc := range st.Entries {
		to, ok := rebase(loc.Path)
		if ok && to == "" {
			if i <= st.Index {
				index--
			}
			continue
		}
		if ok {
			loc.Path = to
		}
		entries = append(entries, loc)
	}
	if len(entries) == 0 {
		index = -1
	} else {
		index = max(index, 0)
	}
	sig.Set(Stack{entries, index})
}

// Back and Forward step the workspace's history, returning the place to go
// to.
func (h *History) Back(wsKey string) (Location, bool) {
	s := h.of(wsKey)
	next, loc, ok := s.Peek().Back()
	s.Set(next)
	return loc, ok
}

func (h *History) Forward(wsKey string) (Location, bool) {
	s := h.of(wsKey)
	next, loc, ok := s.Peek().Forward()
	s.Set(next)
	return loc, ok
}

// CanBack and CanForward follow the history, as a binding reads them.
func (h *History) CanBack(wsKey string) bool    { return h.of(wsKey).Get().CanBack() }
func (h *History) CanForward(wsKey string) bool { return h.of(wsKey).Get().CanForward() }

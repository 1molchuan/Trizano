package lsp

import (
	"maps"
	"slices"
	"time"
)

// watchDelay coalesces the files changed in a burst, such as an agent's
// edits or a branch switch, into one notification.
var watchDelay = 300 * time.Millisecond

// The kinds of FileChange, as LSP's FileChangeType numbers them.
const (
	FileCreated = 1
	FileChanged = 2
	FileDeleted = 3
)

// FileChange is a file that changed on disk other than through an editor.
type FileChange struct {
	Path string // Absolute.
	Kind int
}

// FilesChanged tells the servers of the workspaces the files lie in, in one
// workspace/didChangeWatchedFiles per server watchDelay later.
func (m *Manager) FilesChanged(changes []FileChange) {
	m.post(func() { m.filesChanged(changes) })
}

func (m *Manager) filesChanged(changes []FileChange) {
	for _, sp := range m.spaces {
		for _, s := range sp.servers {
			r := s.ready()
			if r == nil {
				continue
			}
			for _, c := range changes {
				if sp.contains(c.Path) {
					uri := fileURI(c.Path)
					s.watch[uri] = mergeChange(s.watch[uri], c.Kind)
				}
			}
			if len(s.watch) != 0 && s.watchTimer == nil {
				s.watchTimer = m.clock.AfterFunc(watchDelay, func() { m.post(func() { m.flushWatch(r) }) })
			}
		}
	}
}

// mergeChange is what a change after another of the same file amounts to.
func mergeChange(prev, next int) int {
	switch {
	case prev == FileCreated && next == FileChanged:
		return FileCreated
	case prev == FileDeleted && next == FileCreated:
		return FileChanged
	}
	return next
}

func (m *Manager) flushWatch(r *run) {
	s := r.srv
	if s.run != r || s.watchTimer == nil {
		return
	}
	s.watchTimer = nil
	events := make([]map[string]any, 0, len(s.watch))
	for _, uri := range slices.Sorted(maps.Keys(s.watch)) {
		events = append(events, map[string]any{"uri": uri, "type": s.watch[uri]})
	}
	clear(s.watch)
	r.rpc.notify("workspace/didChangeWatchedFiles", map[string]any{"changes": events})
}

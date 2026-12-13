package editor

import (
	"maps"
	"slices"
)

// Moved makes the buffers of files that a person renamed or moved the
// buffers of the files at their new paths, edits not saved and all: rebase
// gives the path a file is at now, ok false for one that stayed. It does so in
// every window's pool.
func Moved(wsKey string, rebase func(path string) (string, bool)) {
	poolsMu.Lock()
	ps := slices.Collect(maps.Values(pools))
	poolsMu.Unlock()
	for _, p := range ps {
		p.moved(wsKey, rebase)
	}
}

func (p *Models) moved(wsKey string, rebase func(path string) (string, bool)) {
	var moved []*Entry
	for key, e := range p.entries {
		if e.WsKey != wsKey {
			continue
		}
		if to, ok := rebase(e.Path); ok {
			delete(p.entries, key)
			e.Path = to
			moved = append(moved, e)
		}
	}
	for _, e := range moved {
		p.entries[modelKey(wsKey, e.Path)] = e
	}
	if len(moved) > 0 {
		p.emit()
	}
}

// Gone is told that files a person deleted are gone from the disk, in every
// window's pool: a buffer with unsaved edits is then of a file that is no more,
// which saving makes again.
func Gone(wsKey string, gone func(path string) bool) {
	poolsMu.Lock()
	ps := slices.Collect(maps.Values(pools))
	poolsMu.Unlock()
	for _, p := range ps {
		for _, e := range p.entries {
			if e.WsKey == wsKey && gone(e.Path) {
				e.Sha = ""
			}
		}
	}
}

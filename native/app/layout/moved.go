package layout

import "strings"

// MovedFiles follows files of the workspace that a person renamed or moved:
// rebase gives the path a file is at now, ok false for one that stayed. The
// tabs, the one shown and the preview tab take the new paths, and so do the
// Markdown mode and the editor switch of each file.
func (p *Panes) MovedFiles(wsKey string, rebase func(path string) (string, bool)) {
	next := func(path string) string {
		if to, ok := rebase(path); ok {
			return to
		}
		return path
	}
	p.setFilesOf(wsKey, func(f *FilesState) {
		tabs := make([]string, len(f.Tabs))
		for i, t := range f.Tabs {
			tabs[i] = next(t)
		}
		f.Tabs, f.Active, f.Preview = tabs, next(f.Active), next(f.Preview)
	})
	prefix := wsKey + "\x00"
	for _, k := range p.markdownModes.keys() {
		if path, ok := strings.CutPrefix(k, prefix); ok {
			if to, moved := rebase(path); moved {
				mode, _ := p.markdownModes.peek(k)
				p.markdownModes.drop(k)
				p.markdownModes.set(pathKey(wsKey, to), mode)
			}
		}
	}
	for _, k := range p.fileEditing.keys() {
		if path, ok := strings.CutPrefix(k, prefix); ok {
			if to, moved := rebase(path); moved {
				p.fileEditing.drop(k)
				p.fileEditing.set(pathKey(wsKey, to), true)
			}
		}
	}
}

package gitpane

import (
	"slices"
	"strings"
)

// The changes' file tree, kept pure (diffTree.ts): folders first, a folder
// holding only one folder shown as one row (src/components/panes), and which
// file a jump from elsewhere names.

// TreeEntry is a file of the tree: its key in the diff, its path there, and
// the path the pane shows, which places it in the tree.
type TreeEntry struct{ ID, Path string }

// TreeNode is a folder of the tree, or a file.
type TreeNode struct {
	Dir      bool
	ID       string // a file's
	Path     string
	Name     string
	Children []*TreeNode // a folder's
}

type dir struct {
	names []string
	dirs  map[string]*dir
	files []TreeEntry
}

func newDir() *dir { return &dir{dirs: map[string]*dir{}} }

// BuildDiffTree is the tree of entries, folders first then files, by name; a
// folder of one folder merges into one row.
func BuildDiffTree(entries []TreeEntry) []*TreeNode {
	root := newDir()
	for _, e := range entries {
		// An absolute path (a session's file outside the workspace) starts at its first folder.
		parts := slices.DeleteFunc(strings.Split(e.Path, "/"), func(p string) bool { return p == "" })
		d := root
		for _, part := range parts[:len(parts)-1] {
			next, ok := d.dirs[part]
			if !ok {
				next = newDir()
				d.dirs[part] = next
				d.names = append(d.names, part)
			}
			d = next
		}
		d.files = append(d.files, e)
	}
	return nodesOf(root, "")
}

// localeCompare orders as the web's String.localeCompare does names of
// files: by letters ignoring case, a lowercase letter before its capital.
func localeCompare(a, b string) int {
	if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	return -strings.Compare(a, b)
}

func nodesOf(d *dir, prefix string) []*TreeNode {
	var dirs, files []*TreeNode
	for _, name := range d.names {
		sub, path := d.dirs[name], prefix+name
		// Down through folders that hold one folder and nothing else.
		for len(sub.files) == 0 && len(sub.names) == 1 {
			next := sub.names[0]
			name, path, sub = name+"/"+next, path+"/"+next, sub.dirs[next]
		}
		dirs = append(dirs, &TreeNode{Dir: true, Path: path, Name: name, Children: nodesOf(sub, path+"/")})
	}
	for _, f := range d.files {
		files = append(files, &TreeNode{ID: f.ID, Path: f.Path, Name: f.Path[strings.LastIndex(f.Path, "/")+1:]})
	}
	byName := func(a, b *TreeNode) int { return localeCompare(a.Name, b.Name) }
	slices.SortStableFunc(dirs, byName)
	slices.SortStableFunc(files, byName)
	return append(dirs, files...)
}

// Past LargeDiffFiles files or LargeDiffLines changed lines, the changes
// show one file at a time (LARGE_DIFF_FILES, LARGE_DIFF_LINES): more would
// draw too many diffs at once.
const (
	LargeDiffFiles = 40
	LargeDiffLines = 3000
)

func IsLargeDiff(files, lines int) bool { return files > LargeDiffFiles || lines > LargeDiffLines }

// TreeFileIDs are the ids of the files of nodes in the order the tree shows
// them.
func TreeFileIDs(nodes []*TreeNode) []string {
	var out []string
	for _, n := range nodes {
		if n.Dir {
			out = append(out, TreeFileIDs(n.Children)...)
		} else {
			out = append(out, n.ID)
		}
	}
	return out
}

// OrderedFileIDs are the ids of the files of the sections of a tree, each
// once, in the order the tree shows them.
func OrderedFileIDs(sections [][]TreeEntry) []string {
	var out []string
	for _, entries := range sections {
		for _, id := range TreeFileIDs(BuildDiffTree(entries)) {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// AdjacentFile is the file before (delta -1) or after (1) current in order,
// "" at either end.
func AdjacentFile(order []string, current string, delta int) string {
	i := slices.Index(order, current)
	if i == -1 || i+delta < 0 || i+delta >= len(order) {
		return ""
	}
	return order[i+delta]
}

// JumpTarget is the id of the file a jump names, a path as the pane shows
// it, as the diff has it, or as a tool wrote it (absolute, or relative to
// the workspace): an exact match first, else the longest shown path the
// jump's ends with; "" for none.
func JumpTarget(entries []TreeEntry, jump string) string {
	if i := slices.IndexFunc(entries, func(e TreeEntry) bool { return e.Path == jump || e.ID == jump }); i != -1 {
		return entries[i].ID
	}
	best := -1
	for i, e := range entries {
		if strings.HasSuffix(jump, "/"+e.Path) && (best == -1 || len(e.Path) > len(entries[best].Path)) {
			best = i
		}
	}
	if best == -1 {
		return ""
	}
	return entries[best].ID
}

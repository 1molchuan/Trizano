package fixture

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The nodes' file systems: what BrowseDirectory lists, which CreateDirectory
// adds to, and the files of the workspaces SearchFiles looks through. A node
// whose NodeInfo says its os is windows has drives, and its home is C:/Users/me.

// tree is the directories of a Unix node by path, and of a Windows node's
// drive C. A name ending in "/" is a Git repository.
var (
	unixTree = map[string][]string{
		"/":                   {"Users", "srv", "tmp"},
		"/Users":              {"me"},
		"/Users/me":           {".config", "Documents", "Downloads", "Music", "notes", "projects", "trizano/"},
		"/Users/me/projects":  {"alpha/", "beta", "web-ui"},
		"/Users/me/trizano":   {"docs", "native", "server", "web"},
		"/Users/me/notes":     {},
		"/Users/me/Documents": {"周报"},
	}
	windowsTree = map[string][]string{
		"C:/":                  {"Program Files", "Users"},
		"C:/Users":             {"me"},
		"C:/Users/me":          {"Desktop", "projects", "work/"},
		"D:/":                  {"photos"},
		"C:/Users/me/projects": {"alpha/"},
	}
	// unixFiles are the files of a Unix node, which are no directories.
	unixFiles = map[string][]string{"/Users/me": {"readme.txt"}}
)

// filesystem is a node's directories, made from its tree as first browsed.
type filesystem map[string]map[string][]*nodev1.DirectoryEntry

func (a *actions) kids(n *state.Node) map[string][]*nodev1.DirectoryEntry {
	if a.fs == nil {
		a.fs = filesystem{}
	}
	if a.fs[n.ID] == nil {
		tree := unixTree
		if isWindows(n) {
			tree = windowsTree
		}
		kids := map[string][]*nodev1.DirectoryEntry{}
		for dir, names := range tree {
			for _, name := range names {
				git := strings.HasSuffix(name, "/")
				name = strings.TrimSuffix(name, "/")
				kids[dir] = append(kids[dir], &nodev1.DirectoryEntry{Name: name, Directory: true, GitRepository: git, Path: join(dir, name)})
			}
		}
		for dir, names := range unixFiles {
			for _, name := range names {
				kids[dir] = append(kids[dir], &nodev1.DirectoryEntry{Name: name, Path: join(dir, name)})
			}
		}
		// A directory with nothing in it is still there.
		for _, entries := range slices.Collect(maps.Values(kids)) {
			for _, e := range entries {
				if _, ok := kids[e.GetPath()]; !ok && e.GetDirectory() {
					kids[e.GetPath()] = nil
				}
			}
		}
		a.fs[n.ID] = kids
	}
	return a.fs[n.ID]
}

func isWindows(n *state.Node) bool { return n.Info.Peek().GetInfo().GetOs() == "windows" }

// join is dir's child name: dir is "/" or a drive's "C:/" at a root.
func join(dir, name string) string {
	if strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// workspaces is the WorkspaceService of a node of the fixture's.
type workspaces struct {
	nodev1connect.WorkspaceServiceClient
	a *actions
	n *state.Node
}

func (w workspaces) ListWorkspaces(context.Context, *nodev1.ListWorkspacesRequest) (*nodev1.ListWorkspacesResponse, error) {
	return &nodev1.ListWorkspacesResponse{Workspaces: w.n.Workspaces.Peek()}, nil
}

// CreateWorkspace returns the workspace of the path, or makes one.
func (w workspaces) CreateWorkspace(_ context.Context, req *nodev1.CreateWorkspaceRequest) (*nodev1.CreateWorkspaceResponse, error) {
	for _, ws := range w.n.Workspaces.Peek() {
		if ws.GetPath() == req.GetPath() {
			return &nodev1.CreateWorkspaceResponse{Workspace: ws}, nil
		}
	}
	title := req.GetTitle()
	if title == "" {
		title = path.Base(req.GetPath())
	}
	ws := &nodev1.Workspace{Name: "workspaces/" + title, Path: req.GetPath(), Title: title, CreateTime: timestamppb.Now()}
	w.n.Workspaces.Set(append(slices.Clip(w.n.Workspaces.Peek()), ws))
	return &nodev1.CreateWorkspaceResponse{Workspace: ws}, nil
}

// BrowseDirectory lists a directory, home for "" and "~", with its parent.
func (w workspaces) BrowseDirectory(_ context.Context, req *nodev1.BrowseDirectoryRequest) (*nodev1.BrowseDirectoryResponse, error) {
	kids := w.a.kids(w.n)
	home := "/Users/me"
	if isWindows(w.n) {
		home = "C:/Users/me"
	}
	dir := req.GetPath()
	switch {
	case dir == "" || dir == "~":
		dir = home
	case strings.HasPrefix(dir, "~/"):
		dir = join(home, dir[2:])
	}
	entries, ok := kids[dir]
	if !ok && dir != "/" {
		return nil, connect.NewError(connect.CodeNotFound, "没有这个目录："+dir)
	}
	if dir == "/" && isWindows(w.n) {
		entries = []*nodev1.DirectoryEntry{{Name: "C:", Directory: true, Path: "C:/"}, {Name: "D:", Directory: true, Path: "D:/"}}
	}
	return &nodev1.BrowseDirectoryResponse{Path: dir, Parent: parent(dir, isWindows(w.n)), Entries: entries}, nil
}

// parent is the directory holding dir: empty at the root, and "/" at a
// Windows drive.
func parent(dir string, windows bool) string {
	switch {
	case dir == "/":
		return ""
	case windows && strings.HasSuffix(dir, ":/"):
		return "/"
	}
	up := path.Dir(dir)
	if windows && strings.HasSuffix(up, ":") {
		up += "/"
	}
	return up
}

// CreateDirectory makes a directory in an existing one.
func (w workspaces) CreateDirectory(_ context.Context, req *nodev1.CreateDirectoryRequest) (*nodev1.CreateDirectoryResponse, error) {
	kids := w.a.kids(w.n)
	if slices.ContainsFunc(kids[req.GetParent()], func(e *nodev1.DirectoryEntry) bool { return e.GetName() == req.GetName() }) {
		return nil, connect.NewError(connect.CodeAlreadyExists, "已有同名的文件或文件夹")
	}
	entry := &nodev1.DirectoryEntry{Name: req.GetName(), Directory: true, Path: join(req.GetParent(), req.GetName())}
	kids[req.GetParent()] = append(kids[req.GetParent()], entry)
	kids[entry.Path] = nil
	return &nodev1.CreateDirectoryResponse{Entry: entry}, nil
}

// workspaceFiles are the files of the workspaces, by workspace name, and
// their directories (a name ending in "/").
var workspaceFiles = map[string][]string{
	"workspaces/trizano": {
		"README.md", "Makefile", "native/", "native/app/", "native/app/app.go", "native/app/workspace/", "native/app/workspace/dialog.go",
		"native/app/workspace/files.go", "native/app/sidebar/sidebar.go", "server/hub/hub.go", "server/node/node.go", "web/src/main.tsx",
		"web/src/components/FilePicker.tsx", "docs/tech-route.md",
	},
}

// files is the FileService of a node of the fixture's.
type files struct {
	nodev1connect.FileServiceClient
	a *actions
	n *state.Node
}

// SearchFiles finds the paths having the query's letters in order, shortest
// first, with the offsets in bytes of the letters it matched.
func (f files) SearchFiles(_ context.Context, req *nodev1.SearchFilesRequest) (*nodev1.SearchFilesResponse, error) {
	q := strings.ToLower(strings.Join(strings.Fields(req.GetQuery()), ""))
	var found []*nodev1.FileMatch
	for _, p := range workspaceFiles[req.GetWorkspace()] {
		lower := strings.ToLower(p)
		var at []int32
		for i, k := 0, 0; i < len(lower) && k < len(q); i++ {
			if lower[i] == q[k] {
				at = append(at, int32(i))
				k++
			}
		}
		if len(at) == len(q) {
			found = append(found, &nodev1.FileMatch{Path: strings.TrimSuffix(p, "/"), Directory: strings.HasSuffix(p, "/"), Positions: at})
		}
	}
	slices.SortStableFunc(found, func(a, b *nodev1.FileMatch) int { return len(a.Path) - len(b.Path) })
	if limit := int(req.GetLimit()); len(found) > limit {
		found = found[:limit]
	}
	return &nodev1.SearchFilesResponse{Matches: found}, nil
}

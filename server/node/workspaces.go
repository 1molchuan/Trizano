package node

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/git"
	"github.com/1molchuan/trizano/server/node/store"
)

// workspaces are the directories sessions run in.
type workspaces struct {
	store       *store.Store
	publish     func(*nodev1.Event)
	nodeScripts string

	mu   sync.Mutex
	byID map[string]*nodev1.Workspace
}

func loadWorkspaces(st *store.Store, publish func(*nodev1.Event), nodeScripts string) (*workspaces, error) {
	list, err := st.Workspaces()
	if err != nil {
		return nil, err
	}
	w := &workspaces{
		store:       st,
		publish:     publish,
		nodeScripts: nodeScripts,
		byID:        make(map[string]*nodev1.Workspace, len(list)),
	}
	for _, ws := range list {
		id, _ := ids.ID("workspaces", ws.Name)
		// Written before paths were given with forward slashes on Windows.
		ws.Path = filepath.ToSlash(ws.Path)
		w.byID[id] = ws
	}
	return w, nil
}

func (w *workspaces) project(name string) (*nodev1.Workspace, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, ws, err := w.lookup(name)
	return ws, err
}

// lookup returns the workspace's id and the workspace. w.mu is held.
func (w *workspaces) lookup(name string) (string, *nodev1.Workspace, error) {
	id, ok := ids.ID("workspaces", name)
	if !ok {
		return "", nil, connect.Errorf(connect.CodeInvalidArgument, "%q is not a workspace name", name)
	}
	ws, ok := w.byID[id]
	if !ok {
		return "", nil, connect.Errorf(connect.CodeNotFound, "%s not found", name)
	}
	return id, ws, nil
}

// Sessions and knowledge belong to registered projects only.
type projects struct{ *workspaces }

func (p projects) Path(name string) (string, error) {
	ws, err := p.project(name)
	if err != nil {
		return "", err
	}
	return ws.Path, nil
}

func (w *workspaces) resolveWorktree(ctx context.Context, project, path string) (*nodev1.Workspace, error) {
	ws, err := w.project(project)
	if err != nil {
		return nil, err
	}
	wt, err := git.ResolveWorktree(ctx, ws.Path, path)
	if err != nil {
		return nil, err
	}
	return &nodev1.Workspace{
		Name:       wt.WorkspaceName(ws.Name, ws.Path),
		Path:       wt.Path,
		Title:      ws.Title,
		Scripts:    ws.Scripts,
		CreateTime: ws.CreateTime,
	}, nil
}

func (w *workspaces) get(name string) (*nodev1.Workspace, error) {
	project, encoded, scoped := strings.Cut(name, ".")
	if !scoped {
		return w.project(name)
	}
	path, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "工作树资源名无效")
	}
	ws, err := w.resolveWorktree(context.Background(), project, string(path))
	if err != nil {
		return nil, err
	}
	if ws.Name != name {
		return nil, connect.NewError(connect.CodeInvalidArgument, "工作树资源名不规范")
	}
	return ws, nil
}

func (w *workspaces) Path(name string) (string, error) {
	ws, err := w.get(name)
	if err != nil {
		return "", err
	}
	return ws.Path, nil
}

func (w *workspaces) list() []*nodev1.Workspace {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]*nodev1.Workspace, 0, len(w.byID))
	for _, ws := range w.byID {
		out = append(out, ws)
	}
	slices.SortFunc(out, func(a, b *nodev1.Workspace) int {
		return cmp.Compare(a.CreateTime.AsTime().UnixNano(), b.CreateTime.AsTime().UnixNano())
	})
	return out
}

func (w *workspaces) create(path, title string) (*nodev1.Workspace, error) {
	if !filepath.IsAbs(path) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q is not an absolute path", path)
	}
	// The real path, as the agents working in it and git tell theirs.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%v", err)
	}
	// Given with forward slashes, as every path the node gives: C:/Users/me/app.
	path = filepath.ToSlash(resolved)
	info, err := os.Stat(path)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%v", err)
	}
	if !info.IsDir() {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s is not a directory", path)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, ws := range w.byID {
		if ws.Path == path {
			return ws, nil
		}
	}
	id := ids.New()
	ws := &nodev1.Workspace{
		Name:       ids.Name("workspaces", id),
		Path:       path,
		Title:      cmp.Or(title, filepath.Base(path)),
		CreateTime: timestamppb.Now(),
	}
	if err := w.store.PutWorkspace(id, ws); err != nil {
		return nil, err
	}
	w.byID[id] = ws
	w.publish(&nodev1.Event{Kind: &nodev1.Event_Workspace{Workspace: &nodev1.WorkspaceChanged{Workspace: ws}}})
	return ws, nil
}

// update retitles the workspace and, when scripts is set, replaces its
// scripts, giving new ones an id.
func (w *workspaces) update(name string, title *string, scripts *nodev1.ProjectScripts) (*nodev1.Workspace, error) {
	for _, sc := range scripts.GetScripts() {
		if sc.Name == "" || sc.Command == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "脚本的名称和命令都不能为空")
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	id, prev, err := w.lookup(name)
	if err != nil {
		return nil, err
	}
	// Workspaces in the map may be read by a response being sent; replace, not change.
	ws := proto.Clone(prev).(*nodev1.Workspace)
	if title != nil {
		ws.Title = cmp.Or(*title, filepath.Base(ws.Path))
	}
	if scripts != nil {
		ws.Scripts = scripts.Scripts
		for _, sc := range ws.Scripts {
			sc.Id = cmp.Or(sc.Id, ids.New())
			sc.Source = nodev1.ScriptSource_SCRIPT_SOURCE_UNSPECIFIED
		}
	}
	if err := w.store.PutWorkspace(id, ws); err != nil {
		return nil, err
	}
	w.byID[id] = ws
	w.publish(&nodev1.Event{Kind: &nodev1.Event_Workspace{Workspace: &nodev1.WorkspaceChanged{Workspace: ws}}})
	return ws, nil
}

// listScripts merges scripts from the app, the workspace's .trizano/scripts.json,
// and the node's scripts.json in that order.
func (w *workspaces) listScripts(name string) ([]*nodev1.ProjectScript, error) {
	ws, err := w.get(name)
	if err != nil {
		return nil, err
	}
	repo, err := loadScriptManifest(filepath.Join(ws.Path, ".trizano", "scripts.json"), "repo:", nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY)
	if err != nil {
		return nil, err
	}
	nodeList, err := loadScriptManifest(w.nodeScripts, "node:", nodev1.ScriptSource_SCRIPT_SOURCE_NODE)
	if err != nil {
		return nil, err
	}
	out := make([]*nodev1.ProjectScript, 0, len(ws.Scripts)+len(repo)+len(nodeList))
	out = append(out, ws.Scripts...)
	out = append(out, repo...)
	out = append(out, nodeList...)
	return out, nil
}

// script returns the workspace's script with id from whichever source owns it.
func (w *workspaces) script(ws *nodev1.Workspace, id string) (*nodev1.ProjectScript, error) {
	var list []*nodev1.ProjectScript
	var err error
	switch {
	case strings.HasPrefix(id, "repo:"):
		list, err = loadScriptManifest(filepath.Join(ws.Path, ".trizano", "scripts.json"), "repo:", nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY)
	case strings.HasPrefix(id, "node:"):
		list, err = loadScriptManifest(w.nodeScripts, "node:", nodev1.ScriptSource_SCRIPT_SOURCE_NODE)
	default:
		list = ws.Scripts
	}
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(sc *nodev1.ProjectScript) bool { return sc.Id == id })
	if i < 0 {
		return nil, connect.Errorf(connect.CodeNotFound, "%s has no script %q", ws.Name, id)
	}
	return list[i], nil
}

func (w *workspaces) delete(name string) error {
	if _, err := w.project(name); err != nil {
		return err
	}
	id, _ := ids.ID("workspaces", name)
	if err := w.store.DeleteWorkspace(id); err != nil {
		return err
	}
	w.mu.Lock()
	delete(w.byID, id)
	w.mu.Unlock()
	w.publish(&nodev1.Event{Kind: &nodev1.Event_WorkspaceRemoved{WorkspaceRemoved: &nodev1.WorkspaceRemoved{Name: name}}})
	return nil
}

// browse lists a directory, directories first: path is absolute, or "~" or
// "~/..." under the home directory, which an empty path lists too. Its paths
// have forward slashes; on Windows "/", above the drives' roots, lists the drives.
func browse(path string) (*nodev1.BrowseDirectoryResponse, error) {
	if res, ok, err := browseRoots(path); ok {
		return res, err
	}
	if path == "" {
		path = "~"
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, path[1:])
	}
	if !filepath.IsAbs(path) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q is not an absolute path", path)
	}
	path = filepath.Clean(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%v", err)
	}
	res := &nodev1.BrowseDirectoryResponse{Path: filepath.ToSlash(path), Parent: rootsPath}
	if parent := filepath.Dir(path); parent != path {
		res.Parent = filepath.ToSlash(parent)
	}
	for _, e := range entries {
		entry := &nodev1.DirectoryEntry{Name: e.Name(), Directory: e.IsDir(), Path: filepath.ToSlash(filepath.Join(path, e.Name()))}
		if e.IsDir() {
			_, err := os.Stat(filepath.Join(path, e.Name(), ".git"))
			entry.GitRepository = err == nil
		}
		res.Entries = append(res.Entries, entry)
	}
	slices.SortFunc(res.Entries, func(a, b *nodev1.DirectoryEntry) int {
		if a.Directory != b.Directory {
			if a.Directory {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return res, nil
}

// createDirectory makes the directory name, one path element, in the existing
// directory parent and gives its entry.
func createDirectory(parent, name string) (*nodev1.DirectoryEntry, error) {
	if !filepath.IsAbs(parent) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不是绝对路径", parent)
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q 不能用作文件夹名", name)
	}
	if err := checkDirName(name); err != nil {
		return nil, err
	}
	dir := filepath.Join(parent, name)
	// The umask decides the mode, as it does for mkdir.
	if err := os.Mkdir(dir, 0o777); errors.Is(err, fs.ErrExist) {
		return nil, connect.Errorf(connect.CodeAlreadyExists, "已有名为 %q 的文件或文件夹", name)
	} else if err != nil {
		code := connect.CodeInvalidArgument
		switch {
		case errors.Is(err, fs.ErrNotExist):
			code = connect.CodeNotFound
		case errors.Is(err, fs.ErrPermission):
			code = connect.CodePermissionDenied
		}
		return nil, connect.NewError(code, err.Error()).WithCause(err)
	}
	return &nodev1.DirectoryEntry{Name: name, Directory: true, Path: filepath.ToSlash(dir)}, nil
}

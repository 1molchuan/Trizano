package node

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/store"
)

// workspaces are the directories sessions run in.
type workspaces struct {
	store   *store.Store
	publish func(*nodev1.Event)

	mu   sync.Mutex
	byID map[string]*nodev1.Workspace
}

func loadWorkspaces(st *store.Store, publish func(*nodev1.Event)) (*workspaces, error) {
	list, err := st.Workspaces()
	if err != nil {
		return nil, err
	}
	w := &workspaces{store: st, publish: publish, byID: make(map[string]*nodev1.Workspace, len(list))}
	for _, ws := range list {
		id, _ := ids.ID("workspaces", ws.Name)
		w.byID[id] = ws
	}
	return w, nil
}

func (w *workspaces) get(name string) (*nodev1.Workspace, error) {
	id, ok := ids.ID("workspaces", name)
	if !ok {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q is not a workspace name", name)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ws, ok := w.byID[id]
	if !ok {
		return nil, connect.Errorf(connect.CodeNotFound, "%s not found", name)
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
	path = filepath.Clean(path)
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

func (w *workspaces) delete(name string) error {
	if _, err := w.get(name); err != nil {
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

// browse lists a directory, directories first.
func browse(path string) (*nodev1.BrowseDirectoryResponse, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = home
	}
	if !filepath.IsAbs(path) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%q is not an absolute path", path)
	}
	path = filepath.Clean(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%v", err)
	}
	res := &nodev1.BrowseDirectoryResponse{Path: path}
	if parent := filepath.Dir(path); parent != path {
		res.Parent = parent
	}
	for _, e := range entries {
		entry := &nodev1.DirectoryEntry{Name: e.Name(), Directory: e.IsDir()}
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

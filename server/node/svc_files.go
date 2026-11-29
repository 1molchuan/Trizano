package node

import (
	"cmp"
	"context"
	"net/http"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/files"
)

// The Connect handlers of FileService and the raw bytes beside it. They only
// translate requests; the behavior lives in files.

// fileIndex caches the searchable paths of every workspace.
var fileIndex files.Index

type fileService struct{ n *Node }

func (s fileService) ListDirectory(ctx context.Context, req *nodev1.ListDirectoryRequest) (*nodev1.ListDirectoryResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	return files.List(dir, req.Path)
}

func (s fileService) ReadFile(ctx context.Context, req *nodev1.ReadFileRequest) (*nodev1.ReadFileResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	return files.Read(dir, req.Path)
}

func (s fileService) SearchFiles(ctx context.Context, req *nodev1.SearchFilesRequest) (*nodev1.SearchFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	matches, err := fileIndex.Search(ctx, dir, req.Query, cmp.Or(int(req.Limit), 50))
	if err != nil {
		return nil, err
	}
	return &nodev1.SearchFilesResponse{Matches: matches}, nil
}

// rawHandler serves the bytes of a workspace's file at
// GET /raw?workspace={workspace}&path={path}[&download=1].
type rawHandler struct{ n *Node }

func (h rawHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	files.Raw(h.n.workspaces).ServeHTTP(w, r)
}

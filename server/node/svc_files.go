package node

import (
	"cmp"
	"context"
	"net/http"
	"os"

	"connectrpc.com/connect/v2"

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

func (s fileService) WriteFile(ctx context.Context, req *nodev1.WriteFileRequest) (*nodev1.WriteFileResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	res, err := s.n.review.WriteFile(ctx, req.Workspace, dir, req.Path, req.Text, req.ExpectedSha256, req.Force)
	if err != nil {
		return nil, err
	}
	fileIndex.Invalidate(dir)
	return res, nil
}

// ReadExternalFile reads a file outside the workspaces from where agents
// write: their own directories, the workspaces and the sessions' worktrees.
func (s fileService) ReadExternalFile(ctx context.Context, req *nodev1.ReadExternalFileRequest) (*nodev1.ReadExternalFileResponse, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	roots := files.AgentDirs(home)
	for _, ws := range s.n.workspaces.list() {
		roots = append(roots, ws.Path)
	}
	for _, sess := range s.n.sessions.List() {
		if sess.WorktreePath != "" {
			roots = append(roots, sess.WorktreePath)
		}
	}
	return files.ReadExternal(home, req.Path, roots)
}

func (s fileService) SearchFiles(ctx context.Context, req *nodev1.SearchFilesRequest) (*nodev1.SearchFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	n, err := limit(req.Limit, 50)
	if err != nil {
		return nil, err
	}
	matches, err := fileIndex.Search(ctx, dir, req.Query, n)
	if err != nil {
		return nil, err
	}
	return &nodev1.SearchFilesResponse{Matches: matches}, nil
}

func (s fileService) SearchContent(ctx context.Context, req *nodev1.SearchContentRequest) (*nodev1.SearchContentResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	maxMatches, err := limit(req.MaxMatches, 500)
	if err != nil {
		return nil, err
	}
	return fileIndex.SearchContent(ctx, dir, files.GrepOptions{
		Query:         req.Query,
		Regex:         req.Regex,
		CaseSensitive: req.CaseSensitive,
		WholeWord:     req.WholeWord,
		IncludeGlob:   req.IncludeGlob,
		ExcludeGlob:   req.ExcludeGlob,
		MaxMatches:    maxMatches,
	})
}

// limit is a request's limit on how many it lists, def when 0.
func limit(n int32, def int) (int, error) {
	if n < 0 {
		return 0, connect.Errorf(connect.CodeInvalidArgument, "limit 不能是负数：%d", n)
	}
	return cmp.Or(int(n), def), nil
}

// rawHandler serves the bytes of a workspace's file at
// GET /raw?workspace={workspace}&path={path}[&download=1].
type rawHandler struct{ n *Node }

func (h rawHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	files.Raw(h.n.workspaces).ServeHTTP(w, r)
}

// uploadRawHandler writes a file into a workspace directory at
// POST /raw?workspace={workspace}&dir={dir}&name={name}.
type uploadRawHandler struct{ n *Node }

func (h uploadRawHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	files.Upload(h.n.workspaces, fileIndex.Invalidate).ServeHTTP(w, r)
}

// mediaHandler serves media files (images, video, audio, PDF) at an absolute
// path on the node: GET /media?path={absPath}[&download=1].
type mediaHandler struct{}

func (mediaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	files.Media().ServeHTTP(w, r)
}

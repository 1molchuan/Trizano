package node

import (
	"context"
	"path/filepath"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/lsp"
)

// StatFiles tells whether the files are there and what their bytes are, and
// tells the language servers of those the caller holds otherwise than they
// are now: changed under it, as by a command in a terminal or another device.
func (s fileService) StatFiles(ctx context.Context, req *nodev1.StatFilesRequest) (*nodev1.StatFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	res, err := files.Stat(dir, req.Files)
	if err != nil {
		return nil, err
	}
	var changes []lsp.FileChange
	for i, st := range req.Files {
		got := res.Files[i]
		if st.Sha256 == "" || got.Exists && got.Sha256 == st.Sha256 {
			continue
		}
		c := lsp.FileChange{Path: filepath.Join(filepath.FromSlash(dir), filepath.FromSlash(got.Path)), Kind: lsp.FileChanged}
		if !got.Exists {
			c.Kind = lsp.FileDeleted
		}
		changes = append(changes, c)
	}
	if len(changes) != 0 {
		s.n.languages.FilesChanged(changes)
	}
	return res, nil
}

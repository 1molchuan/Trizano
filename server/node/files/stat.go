package files

import (
	"errors"
	"io/fs"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Stat tells, for each file of the workspace at dir, whether it is there and
// the SHA-256 of its bytes, for files up to MaxText.
func Stat(dir string, stamps []*nodev1.FileStamp) (*nodev1.StatFilesResponse, error) {
	root, _, err := openRoot(dir, "")
	if err != nil {
		return nil, err
	}
	defer root.Close()
	res := &nodev1.StatFilesResponse{Files: make([]*nodev1.FileStat, len(stamps))}
	for i, st := range stamps {
		rel, err := resolve(dir, st.Path)
		if err != nil {
			return nil, err
		}
		out := &nodev1.FileStat{Path: slash(rel)}
		res.Files[i] = out
		info, err := root.Stat(rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return nil, fileError(err)
		case !info.Mode().IsRegular():
			continue
		}
		out.Exists = true
		if info.Size() > MaxText {
			continue
		}
		data, err := root.ReadFile(rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// Deleted since its Stat.
			out.Exists = false
		case err != nil:
			return nil, fileError(err)
		default:
			out.Sha256 = SHA256(data)
		}
	}
	return res, nil
}

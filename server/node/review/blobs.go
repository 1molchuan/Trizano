package review

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/files"
)

// blobStore stores immutable baseline file contents addressed by SHA-256 under
// <root>/review/blobs/<sha[:2]>/<sha>.
type blobStore struct {
	dir string
}

func (b *blobStore) path(sha string) string {
	return filepath.Join(b.dir, sha[:2], sha)
}

func (b *blobStore) put(data []byte) (string, error) {
	sha := files.SHA256(data)
	dst := b.path(sha)
	if _, err := os.Stat(dst); err == nil {
		return sha, nil
	}
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	tmp := filepath.Join(parent, ".tmp-"+ids.New())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		if _, serr := os.Stat(dst); serr == nil {
			return sha, nil
		}
		return "", err
	}
	return sha, nil
}

func (b *blobStore) get(sha string) ([]byte, error) {
	return os.ReadFile(b.path(sha))
}

// getCapped reads at most limit+1 bytes of the blob so callers can tell when it
// exceeds limit without loading a huge file into memory.
func (b *blobStore) getCapped(sha string, limit int) ([]byte, bool, error) {
	f, err := os.Open(b.path(sha))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

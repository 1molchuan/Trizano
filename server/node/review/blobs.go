package review

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/files"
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
		now := time.Now()
		return sha, os.Chtimes(dst, now, now)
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
		// Another directory's owner stored the same bytes meanwhile.
		if _, serr := os.Stat(dst); serr == nil {
			now := time.Now()
			return sha, os.Chtimes(dst, now, now)
		}
		return "", err
	}
	return sha, nil
}

// get reads at most limit bytes of the blob sha.
func (b *blobStore) get(sha string, limit int64) ([]byte, error) {
	f, err := os.Open(b.path(sha))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// sweep removes unreferenced blobs and leftover temp files older than before.
func (b *blobStore) sweep(keep map[string]bool, before time.Time) error {
	shards, err := os.ReadDir(b.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, s := range shards {
		if !s.IsDir() {
			continue
		}
		shardDir := filepath.Join(b.dir, s.Name())
		entries, err := os.ReadDir(shardDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || keep[e.Name()] {
				continue
			}
			info, err := e.Info()
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if info.ModTime().Before(before) {
				if err := os.Remove(filepath.Join(shardDir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
		}
	}
	return nil
}

// Renaming, moving and copying files of a workspace. The naming of copies
// follows github.com/Licoy/huncrow internal/workspace/copy.go (v0.6.0,
// commit 9d6b5c0, AGPL-3.0); modified for Trizano 2026-12-09.
package files

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
)

// Rename renames the file or directory at p of the workspace at dir to name
// in the same directory, which must be free. It returns the new path.
func Rename(dir, p, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", connect.Errorf(connect.CodeInvalidArgument, "名称 %q 无效", name)
	}
	root, rel, err := openRoot(dir, p)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if rel == "." {
		return "", errWorkspace
	}
	old, err := root.Lstat(rel)
	if err != nil {
		return "", fileError(err)
	}
	to := filepath.Join(filepath.Dir(rel), name)
	// A name differing in case only is the entry itself on a file system that
	// ignores case.
	if taken, err := root.Lstat(to); err == nil && !os.SameFile(old, taken) {
		return "", exists(to)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fileError(err)
	}
	if err := root.Rename(rel, to); err != nil {
		return "", fileError(err)
	}
	return slash(to), nil
}

// Move moves the entries at paths of the workspace at dir into the directory
// destDir of it, and returns where each is now. It checks them all before it
// moves any.
func Move(dir string, paths []string, destDir string) ([]string, error) {
	return transfer(dir, paths, destDir, false)
}

// Copy copies the entries at paths of the workspace at dir into the directory
// destDir of it, each as "name copy.ext" when its name is taken there, and
// returns where each copy is.
func Copy(dir string, paths []string, destDir string) ([]string, error) {
	return transfer(dir, paths, destDir, true)
}

func transfer(dir string, paths []string, destDir string, copying bool) ([]string, error) {
	root, dest, err := openRoot(dir, destDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if info, err := root.Stat(dest); err != nil {
		return nil, fileError(err)
	} else if !info.IsDir() {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 不是目录", slash(dest))
	}
	type job struct{ from, to string }
	jobs := make([]job, len(paths))
	taken := map[string]bool{}
	for i, p := range paths {
		from, err := resolve(dir, p)
		if err != nil {
			return nil, err
		}
		if from == "." {
			return nil, errWorkspace
		}
		info, err := root.Lstat(from)
		if err != nil {
			return nil, fileError(err)
		}
		if info.IsDir() && (dest == from || strings.HasPrefix(dest, from+string(filepath.Separator))) {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "不能把目录 %s 放进它自己里面", slash(from))
		}
		to := filepath.Join(dest, filepath.Base(from))
		if copying {
			if to, err = freeName(root, to, info.IsDir(), taken); err != nil {
				return nil, err
			}
		} else if _, err := root.Lstat(to); err == nil || taken[to] {
			return nil, exists(to)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, fileError(err)
		}
		taken[to] = true
		jobs[i] = job{from, to}
	}
	moved := make([]string, len(jobs))
	for i, j := range jobs {
		if copying {
			err = CopyTree(root, j.from, root, j.to)
		} else {
			err = root.Rename(j.from, j.to)
		}
		if err != nil {
			return nil, fileError(err)
		}
		moved[i] = slash(j.to)
	}
	return moved, nil
}

// exists is the error for a path whose name is taken.
func exists(rel string) error {
	return connect.Errorf(connect.CodeAlreadyExists, "%s 已存在", slash(rel))
}

// freeName is to when nothing is there and no earlier copy of the request
// took it, else its "copy" names in turn.
func freeName(root *os.Root, to string, isDir bool, taken map[string]bool) (string, error) {
	base := filepath.Base(to)
	stem, ext := copyNameParts(base, isDir)
	for n := 0; ; n++ {
		cand := filepath.Join(filepath.Dir(to), copyName(base, stem, ext, n))
		_, err := root.Lstat(cand)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if !taken[cand] {
				return cand, nil
			}
		case err != nil:
			return "", fileError(err)
		}
	}
}

// copyExts are extensions of two parts, which a copy's name goes before.
var copyExts = []string{".tar.gz", ".tar.bz2", ".tar.xz", ".d.ts"}

func copyNameParts(name string, isDir bool) (stem, ext string) {
	if isDir {
		return name, ""
	}
	lower := strings.ToLower(name)
	for _, e := range copyExts {
		if len(name) > len(e) && strings.HasSuffix(lower, e) {
			return name[:len(name)-len(e)], name[len(name)-len(e):]
		}
	}
	ext = filepath.Ext(name)
	if ext == name {
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

func copyName(name, stem, ext string, n int) string {
	switch n {
	case 0:
		return name
	case 1:
		return stem + " copy" + ext
	}
	return stem + " copy " + strconv.Itoa(n) + ext
}

// CopyTree copies the entry at from of src to to of dst, which must be free:
// a directory with what it holds, a symlink as a link. It removes what it made
// when it fails.
func CopyTree(src *os.Root, from string, dst *os.Root, to string) error {
	if err := copyEntry(src, from, dst, to); err != nil {
		return errors.Join(err, dst.RemoveAll(to))
	}
	return nil
}

func copyEntry(src *os.Root, from string, dst *os.Root, to string) error {
	info, err := src.Lstat(from)
	if err != nil {
		return err
	}
	switch {
	case info.IsDir():
		if err := dst.Mkdir(to, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := fs.ReadDir(src.FS(), path.Clean(filepath.ToSlash(from)))
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyEntry(src, filepath.Join(from, e.Name()), dst, filepath.Join(to, e.Name())); err != nil {
				return err
			}
		}
		return dst.Chtimes(to, info.ModTime(), info.ModTime())
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := src.Readlink(from)
		if err != nil {
			return err
		}
		return dst.Symlink(target, to)
	case info.Mode().IsRegular():
		return copyFile(src, from, dst, to, info)
	}
	return connect.Errorf(connect.CodeFailedPrecondition, "%s 不是文件或目录", slash(from))
}

func copyFile(src *os.Root, from string, dst *os.Root, to string, info fs.FileInfo) error {
	in, err := src.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := dst.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	// The source of a copy that is a move is removed next.
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return dst.Chtimes(to, info.ModTime(), info.ModTime())
}

// Measure tells how many files and directories lie inside the entry at p of
// the workspace at dir (none for a file), and how many bytes its files hold.
func Measure(dir, p string) (items int32, size int64, err error) {
	root, rel, err := openRoot(dir, p)
	if err != nil {
		return 0, 0, err
	}
	defer root.Close()
	return measure(root, rel)
}

func measure(root *os.Root, rel string) (items int32, size int64, err error) {
	err = fs.WalkDir(root.FS(), path.Clean(filepath.ToSlash(rel)), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) != p {
			items++
		}
		if !d.IsDir() {
			info, err := d.Info()
			size += info.Size()
			return err
		}
		return nil
	})
	if err != nil {
		return 0, 0, fileError(err)
	}
	return items, size, nil
}

package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"connectrpc.com/connect/v2"
)

var errWorkspace = connect.NewError(connect.CodeInvalidArgument, "不能操作工作区本身")

// wrap is fileError of err, nil for nil.
func wrap(err error) error {
	if err == nil {
		return nil
	}
	return fileError(err)
}

// rename moves an entry within a file system; a test makes it fail the way a
// move across file systems does.
var rename = os.Rename

// Trashed is what Trash took into the trash.
type Trashed struct {
	Directory bool
	// Size is the bytes of the files; Items how many files and directories
	// lie inside a directory.
	Size  int64
	Items int32
}

// Trash moves the entry at p of the workspace at dir into the directory
// trashDir/id, under its own name. It is a rename, or, where that fails as it
// does across file systems, a copy that must be whole before the original is
// removed.
func Trash(dir, p, trashDir, id string) (Trashed, error) {
	root, rel, err := openRoot(dir, p)
	if err != nil {
		return Trashed{}, err
	}
	defer root.Close()
	if rel == "." {
		return Trashed{}, errWorkspace
	}
	info, err := root.Lstat(rel)
	if err != nil {
		return Trashed{}, fileError(err)
	}
	t := Trashed{Directory: info.IsDir()}
	if t.Items, t.Size, err = measure(root, rel); err != nil {
		return Trashed{}, err
	}
	entry := filepath.Join(trashDir, id)
	if err := os.MkdirAll(entry, 0o700); err != nil {
		return Trashed{}, fileError(err)
	}
	name := filepath.Base(rel)
	if err := rename(filepath.Join(dir, rel), filepath.Join(entry, name)); err == nil {
		return t, nil
	}
	if err := across(root, rel, entry, name); err != nil {
		return Trashed{}, errors.Join(err, os.RemoveAll(entry))
	}
	return t, wrap(root.RemoveAll(rel))
}

// across copies rel of root to name in the directory entry, that being on
// another file system.
func across(root *os.Root, rel, entry, name string) error {
	to, err := os.OpenRoot(entry)
	if err != nil {
		return fileError(err)
	}
	defer to.Close()
	return CopyTree(root, rel, to, name)
}

// Restore moves what Trash took into trashDir/id back to p of the workspace at
// dir, making the directories on the way, and removes the entry's directory.
// A place that is taken is ALREADY_EXISTS.
func Restore(trashDir, id, dir, p string) error {
	root, rel, err := openRoot(dir, p)
	if err != nil {
		return err
	}
	defer root.Close()
	if _, err := root.Lstat(rel); err == nil {
		return exists(rel)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fileError(err)
	}
	if err := root.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		return fileError(err)
	}
	entry := filepath.Join(trashDir, id)
	name := filepath.Base(rel)
	if err := rename(filepath.Join(entry, name), filepath.Join(dir, rel)); err != nil {
		from, err := os.OpenRoot(entry)
		if err != nil {
			return fileError(err)
		}
		defer from.Close()
		if err := CopyTree(from, name, root, rel); err != nil {
			return fileError(err)
		}
	}
	return wrap(os.RemoveAll(entry))
}

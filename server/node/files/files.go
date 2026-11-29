// Package files reads the files of a workspace. Every path stays inside the
// workspace's directory, also through symlinks: files are opened through an
// os.Root.
package files

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

const (
	// maxEntries is how many entries a listing holds.
	maxEntries = 5000
	// maxText is how much of a file ReadFile returns.
	maxText = 1 << 20
)

// resolve makes a request path relative to root: a relative path as given,
// an absolute one when it lies under root.
func resolve(root, p string) (string, error) {
	if filepath.IsAbs(p) {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return "", err
		}
		p = rel
	}
	p = filepath.Clean(filepath.FromSlash(cmp.Or(p, ".")))
	if !filepath.IsLocal(p) {
		return "", connect.Errorf(connect.CodeInvalidArgument, "%s 不在工作区内", p)
	}
	return p, nil
}

// openRoot opens the workspace at dir and makes path relative to it.
func openRoot(dir, path string) (*os.Root, string, error) {
	rel, err := resolve(dir, path)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", fileError(err)
	}
	return root, rel, nil
}

// open opens rel, a file or a directory. Anything else is refused before
// it is opened, as opening a FIFO waits for its writer.
func open(root *os.Root, rel string) (*os.File, error) {
	info, err := root.Stat(rel)
	if err != nil {
		return nil, fileError(err)
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 不是文件或目录", slash(rel))
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, fileError(err)
	}
	return f, nil
}

// fileError makes an error of the file system a Connect error.
func fileError(err error) error {
	code := connect.CodeInvalidArgument
	if errors.Is(err, fs.ErrNotExist) {
		code = connect.CodeNotFound
	}
	return connect.NewError(code, err.Error()).WithCause(err)
}

// slash is a path relative to the workspace as responses give it.
func slash(rel string) string {
	if rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

// describe tells what rel, whose Lstat is l, is. A symlink is described by
// its target, unless that lies outside root or nowhere.
func describe(root *os.Root, rel string, l fs.FileInfo) *nodev1.FileInfo {
	fi := &nodev1.FileInfo{Path: slash(rel), Symlink: l.Mode()&fs.ModeSymlink != 0}
	if fi.Symlink {
		target, err := root.Stat(rel)
		if err != nil {
			return fi
		}
		l = target
	}
	fi.Directory, fi.Size, fi.ModifyTime = l.IsDir(), l.Size(), timestamppb.New(l.ModTime())
	return fi
}

// List lists a directory of the workspace at dir.
func List(dir, path string) (*nodev1.ListDirectoryResponse, error) {
	root, rel, err := openRoot(dir, path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := open(root, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	l, err := root.Lstat(rel)
	if err != nil {
		return nil, fileError(err)
	}
	res := &nodev1.ListDirectoryResponse{Directory: describe(root, rel, l)}
	if !res.Directory.Directory {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 不是目录", res.Directory.Path)
	}
	entries, err := f.ReadDir(-1)
	if err != nil {
		return nil, fileError(err)
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			// Removed since the directory was read.
			continue
		}
		res.Entries = append(res.Entries, describe(root, filepath.Join(rel, e.Name()), info))
	}
	slices.SortFunc(res.Entries, func(a, b *nodev1.FileInfo) int {
		if a.Directory != b.Directory {
			if a.Directory {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path)), cmp.Compare(a.Path, b.Path))
	})
	if len(res.Entries) > maxEntries {
		res.Entries, res.Truncated = res.Entries[:maxEntries], true
	}
	markIgnored(filepath.Join(dir, rel), res.Entries)
	return res, nil
}

// markIgnored marks the entries of the directory at abs that git ignores, in
// one git process. .git itself is always ignored.
func markIgnored(abs string, entries []*nodev1.FileInfo) {
	var names bytes.Buffer
	byName := make(map[string]*nodev1.FileInfo, len(entries))
	for _, e := range entries {
		name := filepath.Base(e.Path)
		if name == ".git" {
			e.Ignored = true
			continue
		}
		byName[name] = e
		names.WriteString(name + "\x00")
	}
	if len(byName) == 0 {
		return
	}
	// git answers nothing outside a work tree (exit 128) and when it ignores
	// none of them (exit 1).
	out, _ := git(context.Background(), abs, &names, "check-ignore", "-z", "--stdin")
	for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if e, ok := byName[name]; ok {
			e.Ignored = true
		}
	}
}

// Read reads a file of the workspace at dir: its text, or only what it is
// when it is binary.
func Read(dir, path string) (*nodev1.ReadFileResponse, error) {
	root, rel, err := openRoot(dir, path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := open(root, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	l, err := root.Lstat(rel)
	if err != nil {
		return nil, fileError(err)
	}
	res := &nodev1.ReadFileResponse{File: describe(root, rel, l)}
	if res.File.Directory {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 是目录", res.File.Path)
	}
	head, err := io.ReadAll(io.LimitReader(f, maxText))
	if err != nil {
		return nil, fileError(err)
	}
	res.Truncated = res.File.Size > int64(len(head))
	res.MimeType = mimeType(rel, head)
	if res.Binary = isBinary(head, res.Truncated); !res.Binary {
		res.Text = string(trimCut(head, res.Truncated))
	}
	return res, nil
}

// git runs git in dir with stdin as its input.
func git(ctx context.Context, dir string, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Stdin = stdin
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	return cmd.Output()
}

// Package files reads the files of a workspace. Every path stays inside the
// workspace's directory, also through symlinks: files are opened through an
// os.Root.
package files

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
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

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
)

const (
	// maxEntries is how many entries a listing holds.
	maxEntries = 5000
	// MaxText is how much of a file ReadFile returns.
	MaxText = 1 << 20
	maxText = MaxText
)

// SHA256 returns the lowercase hex SHA-256 of b.
func SHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Resolve validates path stays inside dir and returns it slash-separated,
// relative to dir ("" for dir itself).
func Resolve(dir, path string) (string, error) {
	rel, err := resolve(dir, path)
	if err != nil {
		return "", err
	}
	return slash(rel), nil
}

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

// Read reads a file of the workspace at dir: its text in UTF-8, or only what
// it is when it is binary. The text is decoded as encoding, or as the encoding
// found out when that is empty.
func Read(dir, path, encoding string) (*nodev1.ReadFileResponse, error) {
	if err := validEncoding(encoding); err != nil {
		return nil, err
	}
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
	if res.Binary = IsBinary(head); !res.Binary {
		res.Text, _, res.Lossy, res.Encoding = decode(head, encoding, !res.Truncated)
		if !res.Truncated {
			res.Sha256 = SHA256(head)
		}
	}
	return res, nil
}

// Write writes text to path in the workspace at dir via a temporary file and
// rename, creating parent directories as needed and keeping the file's
// existing permission bits. The file is written in encoding, or in the one it
// is in when that is empty (UTF-8 for a new file). Unless force is true,
// expectedSHA must match the file's current SHA-256 (empty when creating a
// new file). It also returns the bytes written.
func Write(dir, path, text, encoding, expectedSHA string, force bool) (*nodev1.WriteFileResponse, []byte, error) {
	if err := validEncoding(encoding); err != nil {
		return nil, nil, err
	}
	root, rel, err := openRoot(dir, path)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	if rel == "." {
		return nil, nil, connect.NewError(connect.CodeInvalidArgument, "文件路径不能为空")
	}

	if rel, err = linkTarget(root, rel); err != nil {
		return nil, nil, err
	}
	perm := fs.FileMode(0o644)
	existed := false
	info, err := root.Stat(rel)
	if err == nil {
		if info.IsDir() {
			return nil, nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 是目录", slash(rel))
		}
		if !info.Mode().IsRegular() {
			return nil, nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 不是普通文件", slash(rel))
		}
		existed = true
		perm = info.Mode().Perm()
		if !force {
			if expectedSHA == "" {
				return nil, nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 已存在", slash(rel))
			}
			cur, err := root.ReadFile(rel)
			if err != nil {
				return nil, nil, fileError(err)
			}
			if SHA256(cur) != expectedSHA {
				return nil, nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 已被修改，请重新加载", slash(rel))
			}
		}
		if encoding == "" {
			if encoding, err = diskEncoding(root, rel); err != nil {
				return nil, nil, err
			}
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		if !force && expectedSHA != "" {
			return nil, nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 已不存在", slash(rel))
		}
	} else {
		return nil, nil, fileError(err)
	}

	data, err := Encode(text, cmp.Or(encoding, UTF8))
	if err != nil {
		return nil, nil, err
	}
	if err := WriteBytes(root, rel, data, perm, existed); err != nil {
		return nil, nil, err
	}
	l, err := root.Lstat(rel)
	if err != nil {
		return nil, nil, fileError(err)
	}
	return &nodev1.WriteFileResponse{
		File:   describe(root, rel, l),
		Sha256: SHA256(data),
	}, data, nil
}

// maxLinks is how many symlinks a write follows to the file it is for, as
// the kernel's limit of 40.
const maxLinks = 40

// linkTarget is the file rel stands for when written: rel itself, or, when
// that is a symlink, the file it leads to, through any number of links. The
// write goes there, so the link stays a link. A target that does not exist is
// made. os.Root does not follow an absolute link, so one that leads into the
// workspace is made relative here.
func linkTarget(root *os.Root, rel string) (string, error) {
	for range maxLinks {
		info, err := root.Lstat(rel)
		if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode()&fs.ModeSymlink == 0 {
			return rel, nil
		}
		if err != nil {
			return "", fileError(err)
		}
		to, err := root.Readlink(rel)
		if err != nil {
			return "", fileError(err)
		}
		if filepath.IsAbs(to) {
			to, err = filepath.Rel(root.Name(), to)
		} else {
			to = filepath.Join(filepath.Dir(rel), to)
		}
		if err != nil || !filepath.IsLocal(to) {
			return "", connect.Errorf(connect.CodeInvalidArgument, "%s 是指向工作区之外的符号链接，不能写入", slash(rel))
		}
		rel = to
	}
	return "", connect.Errorf(connect.CodeFailedPrecondition, "%s 的符号链接层数过多", slash(rel))
}

// diskEncoding is the encoding of the file at rel, found out from its start.
func diskEncoding(root *os.Root, rel string) (string, error) {
	f, err := root.Open(rel)
	if err != nil {
		return "", fileError(err)
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, maxText))
	if err != nil {
		return "", fileError(err)
	}
	return Detect(head, len(head) < maxText), nil
}

// WriteBytes atomically writes data to rel inside root, creating parent
// directories as needed. When preservePerm is true it chmods the temp file to
// perm so umask does not strip existing permission bits.
func WriteBytes(root *os.Root, rel string, data []byte, perm fs.FileMode, preservePerm bool) error {
	parent := filepath.Dir(rel)
	if parent != "." {
		if err := root.MkdirAll(parent, 0o755); err != nil {
			return fileError(err)
		}
	}
	tmp := filepath.Join(parent, ".trizano-write-"+ids.New())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return fileError(err)
	}
	keep := false
	defer func() {
		if !keep {
			f.Close()
			root.Remove(tmp)
		}
	}()
	if preservePerm {
		if err := f.Chmod(perm); err != nil {
			return fileError(err)
		}
	}
	if _, err := f.Write(data); err != nil {
		return fileError(err)
	}
	if err := f.Sync(); err != nil {
		return fileError(err)
	}
	if err := f.Close(); err != nil {
		return fileError(err)
	}
	if err := root.Rename(tmp, rel); err != nil {
		return fileError(err)
	}
	keep = true
	return nil
}

// git runs git in dir with stdin as its input.
func git(ctx context.Context, dir string, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Stdin = stdin
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	return cmd.Output()
}

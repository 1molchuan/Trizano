package files

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// AgentDirs are the directories agents write plans, reports and scratch files
// to, which ReadExternal may read besides the workspaces and worktrees.
func AgentDirs(home string) []string {
	return []string{
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".codex"),
		filepath.Join(home, ".gemini"),
		filepath.Join(home, ".agents"),
		"/tmp",
		os.TempDir(),
	}
}

// secretDirs are directories that hold nothing but credentials, wherever
// they are.
var secretDirs = []string{".ssh", ".gnupg", ".aws", ".kube", ".docker"}

// secretNames are files that hold credentials, the agents' own among them.
var secretNames = []string{
	".netrc", ".git-credentials", ".npmrc", ".pypirc",
	"credentials", ".credentials.json", "auth.json", "oauth_creds.json",
	"shadow", "gshadow", "sudoers", "master.key",
}

// secretExts are extensions of key and certificate files.
var secretExts = []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore"}

// secret reports whether path, absolute and clean, names a credential. Case
// is ignored: on macOS and Windows .ENV opens .env.
func secret(path string) bool {
	parts := strings.Split(strings.ToLower(filepath.ToSlash(path)), "/")
	if slices.ContainsFunc(parts[:len(parts)-1], func(dir string) bool { return slices.Contains(secretDirs, dir) }) {
		return true
	}
	name := parts[len(parts)-1]
	return strings.HasPrefix(name, ".env") ||
		strings.HasPrefix(name, "id_rsa") || strings.HasPrefix(name, "id_dsa") ||
		strings.HasPrefix(name, "id_ecdsa") || strings.HasPrefix(name, "id_ed25519") ||
		slices.Contains(secretNames, name) ||
		slices.Contains(secretExts, filepath.Ext(name))
}

// ReadExternal reads the file at path, absolute or "~/..." under home, when
// where its symlinks lead lies in one of roots and neither the path nor its
// target is a credential. The file is opened through an os.Root of the root
// it lies in, so a symlink swapped in meanwhile cannot lead out of it.
func ReadExternal(home, path string, roots []string) (*nodev1.ReadExternalFileResponse, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, path[1:])
	}
	path = filepath.Clean(filepath.FromSlash(path))
	if !filepath.IsAbs(path) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s 不是绝对路径", path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, fileError(err)
	}
	if secret(path) || secret(real) {
		return nil, connect.Errorf(connect.CodePermissionDenied, "%s 可能含有凭据，不能读取", path)
	}
	dir, rel, ok := within(real, roots)
	if !ok {
		return nil, connect.Errorf(connect.CodePermissionDenied, "%s 不在工作区、Worktree 或智能体目录内", path)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fileError(err)
	}
	defer root.Close()
	f, err := open(root, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fileError(err)
	}
	if info.IsDir() {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 是目录", path)
	}
	text, err := io.ReadAll(io.LimitReader(f, maxText+1))
	if err != nil {
		return nil, fileError(err)
	}
	if len(text) > maxText {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 超过 1 MiB，不能预览", path)
	}
	l, err := os.Lstat(path)
	if err != nil {
		return nil, fileError(err)
	}
	res := &nodev1.ReadExternalFileResponse{
		File: &nodev1.FileInfo{
			Path:       filepath.ToSlash(path),
			Size:       int64(len(text)),
			ModifyTime: timestamppb.New(info.ModTime()),
			Symlink:    l.Mode()&os.ModeSymlink != 0,
		},
		MimeType: mimeType(path, text),
	}
	if res.Binary = isBinary(text, false); !res.Binary {
		res.Text = string(text)
	}
	return res, nil
}

// within finds the root real lies in, by the root's own real path, and real
// relative to it. Roots that do not exist hold nothing.
func within(real string, roots []string) (dir, rel string, ok bool) {
	for _, r := range roots {
		dir, err := filepath.EvalSymlinks(r)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(dir, real)
		if err == nil && filepath.IsLocal(rel) {
			return dir, rel, true
		}
	}
	return "", "", false
}

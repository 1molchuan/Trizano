package files

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// WritableAgentDirs are the directories outside workspaces where
// WriteExternalFile may write agent instruction, rule and memory files.
func WritableAgentDirs(home string) []string {
	return []string{
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".codex"),
		filepath.Join(home, ".gemini"),
		filepath.Join(home, ".agents"),
		filepath.Join(home, ".config", "opencode"),
		filepath.Join(home, ".kimi-code"),
		filepath.Join(home, ".grok"),
		filepath.Join(home, ".omp"),
		filepath.Join(home, ".hermes"),
		filepath.Join(home, ".zcode"),
		filepath.Join(home, ".pi"),
	}
}

// AgentDirs are the directories agents write plans, reports and scratch files
// to, which ReadExternal may read besides the workspaces and worktrees.
func AgentDirs(home string) []string {
	return append(WritableAgentDirs(home), "/tmp", os.TempDir())
}

// secretDirs are directories that hold nothing but credentials, wherever
// they are.
var secretDirs = []string{".ssh", ".gnupg", ".aws", ".kube", ".docker"}

// secretNames are files that hold credentials, the agents' own among them.
var secretNames = []string{
	".netrc", ".git-credentials", ".npmrc", ".pypirc",
	"credentials", ".credentials.json", "auth.json", "oauth_creds.json",
	"acp-accounts.json", "provider_config.json",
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
	if res.Binary = IsBinary(text); !res.Binary {
		res.Text = Decode(text)
		res.Sha256 = SHA256(text)
	}
	return res, nil
}

// WriteExternal writes text to path, absolute or "~/..." under home, when
// where its symlinks lead lies in one of roots and neither the path nor its
// target is a credential. Missing parent directories (including the matched
// root itself) are created when expectedSHA is empty; when expectedSHA is
// non-empty the file must already exist with that SHA-256.
func WriteExternal(home, path, text, expectedSHA string, roots []string) (*nodev1.WriteExternalFileResponse, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, path[1:])
	}
	path = filepath.Clean(filepath.FromSlash(path))
	if !filepath.IsAbs(path) {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "%s 不是绝对路径", path)
	}
	if secret(path) {
		return nil, connect.Errorf(connect.CodePermissionDenied, "%s 可能含有凭据，不能写入", path)
	}
	real, err := evalPrefix(path)
	if err != nil {
		return nil, fileError(err)
	}
	if secret(real) {
		return nil, connect.Errorf(connect.CodePermissionDenied, "%s 可能含有凭据，不能写入", path)
	}
	dir, rel, ok := withinPrefix(real, roots)
	if !ok || rel == "." {
		return nil, connect.Errorf(connect.CodePermissionDenied, "%s 不在允许写入的智能体目录内", path)
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		if expectedSHA != "" {
			return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 已不存在", filepath.ToSlash(path))
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fileError(err)
		}
	} else if err != nil {
		return nil, fileError(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fileError(err)
	}
	defer root.Close()
	perm := fs.FileMode(0o644)
	existed := false
	encoding := UTF8
	info, err := root.Stat(rel)
	if err == nil {
		if info.IsDir() {
			return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 是目录", filepath.ToSlash(path))
		}
		if !info.Mode().IsRegular() {
			return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 不是普通文件", filepath.ToSlash(path))
		}
		existed = true
		perm = info.Mode().Perm()
		if expectedSHA == "" {
			return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 已存在", filepath.ToSlash(path))
		}
		cur, err := root.ReadFile(rel)
		if err != nil {
			return nil, fileError(err)
		}
		if SHA256(cur) != expectedSHA {
			return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 已被修改，请重新加载", filepath.ToSlash(path))
		}
		encoding = Detect(cur[:min(len(cur), maxText)], len(cur) <= maxText)
	} else if errors.Is(err, fs.ErrNotExist) {
		if l, lerr := root.Lstat(rel); lerr == nil && l.Mode()&os.ModeSymlink != 0 {
			return nil, connect.Errorf(connect.CodePermissionDenied, "%s 指向无效的目标", filepath.ToSlash(path))
		}
		if expectedSHA != "" {
			return nil, connect.Errorf(connect.CodeFailedPrecondition, "%s 已不存在", filepath.ToSlash(path))
		}
	} else {
		return nil, connect.Errorf(connect.CodePermissionDenied, "%s 不在允许写入的智能体目录内", filepath.ToSlash(path))
	}
	data, err := Encode(text, encoding)
	if err != nil {
		return nil, err
	}
	if err := WriteBytes(root, rel, data, perm, existed); err != nil {
		return nil, err
	}
	info, err = root.Stat(rel)
	if err != nil {
		return nil, fileError(err)
	}
	l, err := os.Lstat(path)
	if err != nil {
		return nil, fileError(err)
	}
	return &nodev1.WriteExternalFileResponse{
		File: &nodev1.FileInfo{
			Path:       filepath.ToSlash(path),
			Size:       info.Size(),
			ModifyTime: timestamppb.New(info.ModTime()),
			Symlink:    l.Mode()&os.ModeSymlink != 0,
		},
		Sha256: SHA256(data),
	}, nil
}

// evalPrefix resolves symlinks in the longest existing prefix of p and rejoins
// the remaining components that do not exist yet.
func evalPrefix(p string) (string, error) {
	var tail []string
	cur := p
	for {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				real = filepath.Join(real, tail[i])
			}
			return real, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", err
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// withinPrefix finds the root real lies in, resolving symlinks in each root's
// existing prefix so missing roots (such as ~/.config/opencode before first
// write) still match.
func withinPrefix(real string, roots []string) (dir, rel string, ok bool) {
	for _, r := range roots {
		dir, err := evalPrefix(r)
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

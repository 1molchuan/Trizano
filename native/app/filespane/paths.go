package filespane

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Paths as the node gives them, and the addresses of its files
// (web/src/lib/paths.ts and components/panes/files/files.ts): absolute ones
// start with "/", a Windows drive ("C:/") or "~/" for the home directory,
// and use forward slashes.

var (
	driveRoot = regexp.MustCompile(`^[A-Za-z]:/`)
	drive     = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	scheme    = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
)

// IsExternal reports whether a file tab's path names a file outside the
// workspace: an absolute one, or under the home directory as "~/…". The
// files pane shows it read-only, apart from the tree.
func IsExternal(path string) bool {
	return strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~/") || driveRoot.MatchString(path)
}

// slashPath writes a path as the node gives paths: an agent on Windows
// writes C:\Users\me\a.go, or c:/Users/me/a.go, which the node calls
// C:/Users/me/a.go. Other paths stay as they are.
func slashPath(path string) string {
	if !drive.MatchString(path) {
		return path
	}
	return strings.ToUpper(path[:1]) + strings.ReplaceAll(path[1:], `\`, "/")
}

// baseName is the last segment of a path.
func baseName(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// dirName is the directory holding a path, "" for a top-level entry.
func dirName(path string) string { return path[:max(0, strings.LastIndex(path, "/"))] }

// ancestors are the directories holding a path, outermost first:
// "a/b/c" gives "a", "a/b".
func ancestors(path string) []string {
	parts := strings.Split(path, "/")
	var out []string
	for i := range parts[:len(parts)-1] {
		out = append(out, strings.Join(parts[:i+1], "/"))
	}
	return out
}

func absolutePath(workspace *nodev1.Workspace, path string) string {
	if path == "" {
		return workspace.GetPath()
	}
	return workspace.GetPath() + "/" + path
}

// relativePath is path relative to the workspace, as an agent may give it
// either way; ok is false when it lies outside.
func relativePath(workspace *nodev1.Workspace, path string) (string, bool) {
	return relativeTo(workspace.GetPath(), path)
}

// relativeTo is path relative to the directory root, as an agent may give it
// either way; ok is false when it lies outside, "../" climbing out too.
func relativeTo(root, path string) (string, bool) {
	path = slashPath(path)
	if !IsExternal(path) {
		return within(path)
	}
	if path == root {
		return "", true
	}
	if rest, ok := strings.CutPrefix(path, root+"/"); ok {
		return within(rest)
	}
	return "", false
}

// within is a relative path with its "." and ".." taken out; ok is false
// when a ".." climbs above where it starts.
func within(rel string) (string, bool) {
	var parts []string
	for _, part := range strings.Split(rel, "/") {
		switch part {
		case "..":
			if len(parts) == 0 {
				return "", false
			}
			parts = parts[:len(parts)-1]
		case ".", "":
		default:
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/"), true
}

// Target is where a path an agent gave opens: in the workspace's tree, or
// read-only as a file outside it.
type Target struct {
	External bool
	Path     string
}

// TargetOf resolves a path an agent gave. A session in a worktree works
// there: its relative paths are the worktree's, and the worktree's files,
// outside the workspace's directory, open read-only. Anything else outside
// the workspace opens read-only too, where the node allows it.
func TargetOf(workspace *nodev1.Workspace, worktree, path string) Target {
	path = slashPath(path)
	if worktree != "" {
		if inTree, ok := relativeTo(worktree, path); ok {
			if inTree == "" {
				return Target{true, worktree}
			}
			return Target{true, worktree + "/" + inTree}
		}
	}
	if rel, ok := relativePath(workspace, path); ok {
		return Target{false, rel}
	}
	// A relative path climbing out of the directory it is relative to.
	if IsExternal(path) {
		return Target{true, path}
	}
	root := workspace.GetPath()
	if worktree != "" {
		root = worktree
	}
	return Target{true, joinPath(root, path)}
}

// charPositions turns the byte offsets into the UTF-8 path that the node
// gives matches as, into the indexes of the characters they are.
func charPositions(path string, bytes []int32) []int {
	wanted := map[int32]bool{}
	for _, b := range bytes {
		wanted[b] = true
	}
	var out []int
	offset := int32(0)
	for i, r := range []rune(path) {
		if wanted[offset] {
			out = append(out, i)
		}
		offset += int32(utf8.RuneLen(r))
	}
	return out
}

// joinPath is rel, relative to the directory dir ("" for the root), as a
// path: "docs" + "../a.png" gives "a.png".
func joinPath(dir, rel string) string {
	var parts []string
	for _, p := range strings.Split(dir, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	for _, part := range strings.Split(rel, "/") {
		switch part {
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		case ".", "":
		default:
			parts = append(parts, part)
		}
	}
	lead := ""
	if strings.HasPrefix(dir, "/") {
		lead = "/"
	}
	return lead + strings.Join(parts, "/")
}

// isRelativeRef reports whether a reference a Markdown file gives is
// relative to itself: not a URL, not absolute.
func isRelativeRef(ref string) bool {
	return !scheme.MatchString(ref) && !IsExternal(ref) && !strings.HasPrefix(ref, "/nodes/")
}

// versioned is a URL of the node's that reads the file again after refresh
// number version, past any cache.
func versioned(url string, version int) string {
	if version <= 0 || !strings.HasPrefix(url, "/nodes/") {
		return url
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%sv=%d", url, sep, version)
}

// encodeComponent is JavaScript's encodeURIComponent.
func encodeComponent(v string) string {
	const keep = "-_.!~*'()"
	var b strings.Builder
	for _, c := range []byte(v) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(keep, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// rawURL is the address of a workspace file's bytes on the node.
func rawURL(node, workspace, path string, download bool) string {
	return "/nodes/" + node + "/raw?workspace=" + encodeComponent(workspace) + "&path=" + encodeComponent(path) + downloadQuery(download)
}

// mediaURL is the address of a file of the node outside any workspace.
func mediaURL(node, abs string, download bool) string {
	return "/nodes/" + node + "/media?path=" + encodeComponent(abs) + downloadQuery(download)
}

func downloadQuery(download bool) string {
	if download {
		return "&download=1"
	}
	return ""
}

var (
	remoteImage = regexp.MustCompile(`(?i)^(https?:|data:image/|blob:)`)
	absRef      = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
)

// MediaURL resolves any image or media reference (a remote URL, a path
// relative to the workspace, or an absolute path of the node outside it,
// such as ~/.gemini/… or /tmp/…) into the address it loads from on the node,
// "" for none (resolveNodeMediaUrl).
func MediaURL(node string, workspace *nodev1.Workspace, filePath string, download bool) string {
	trimmed := strings.TrimSpace(filePath)
	switch {
	case trimmed == "":
		return ""
	case remoteImage.MatchString(trimmed) || strings.HasPrefix(trimmed, "/nodes/"):
		return trimmed
	}
	abs := strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "~/") || absRef.MatchString(trimmed)
	if workspace != nil {
		if rel, ok := relativePath(workspace, trimmed); ok && rel != "" {
			return rawURL(node, workspace.GetName(), rel, download)
		}
	}
	switch {
	case abs:
		return mediaURL(node, trimmed, download)
	case workspace != nil:
		return rawURL(node, workspace.GetName(), strings.TrimPrefix(trimmed, "./"), download)
	}
	return ""
}

// nextReviewFile is the next file awaiting review after current in list
// order, wrapping round; "" when no other exists.
func nextReviewFile(paths []string, current string) string {
	i := indexOf(paths, current)
	switch {
	case len(paths) == 0:
		return ""
	case i == -1:
		return paths[0]
	case len(paths) == 1:
		return ""
	}
	return paths[(i+1)%len(paths)]
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

package workspace

import (
	"regexp"
	"strings"
)

// Paths are as the node gives them (web/src/lib/paths.ts): absolute ones
// start with "/", a Windows drive ("C:/") or "~/" for the home directory,
// and use forward slashes.

// Crumb is a folder on the way down to a path.
type Crumb struct {
	// Label is a folder's name, the root "/", a drive "C:" or a share
	// "//server/share".
	Label string
	// Path is the absolute path to browse it by.
	Path string
}

// volume is a drive or a network share, as the node writes the root of
// either: "C:/", "//server/share/".
var volume = regexp.MustCompile(`^([A-Za-z]:|//[^/]+/[^/]+)(?:/|$)`)

// isWithin reports whether path is dir or lies inside it.
func isWithin(path, dir string) bool {
	if path == dir {
		return true
	}
	if !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	return strings.HasPrefix(path, dir)
}

// pathCrumbs are the folders leading down to an absolute path as the node
// gives it, from the top: the root "/" on Unix; on a Windows node, "/" above
// the drives, then the drive's or share's root.
func pathCrumbs(path string, windows bool) []Crumb {
	top := "/"
	if windows {
		top = "此电脑"
	}
	crumbs := []Crumb{{top, "/"}}
	rest := path[1:]
	if v := volume.FindStringSubmatchIndex(path); v != nil {
		crumbs = append(crumbs, Crumb{path[v[2]:v[3]], path[v[2]:v[3]] + "/"})
		rest = path[v[1]:]
	}
	for _, name := range strings.Split(rest, "/") {
		if name == "" {
			continue
		}
		dir := crumbs[len(crumbs)-1].Path
		if !strings.HasSuffix(dir, "/") {
			dir += "/"
		}
		crumbs = append(crumbs, Crumb{name, dir + name})
	}
	return crumbs
}

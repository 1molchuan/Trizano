package review

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
)

// Package-level snapshot limits so tests can override them.
var (
	maxSnapshotFiles    = 5000
	maxSnapshotFileSize = int64(1 << 20)
)

var errTooLarge = errors.New("directory exceeds snapshot limits")

var builtinIgnored = map[string]bool{
	".git":         true,
	"node_modules": true,
	"target":       true,
	".venv":        true,
	"dist":         true,
	"build":        true,
}

type ignoreRule struct {
	pattern  string
	dirOnly  bool
	anchored bool
	negated  bool
}

func parseGitignore(data []byte) []ignoreRule {
	var rules []ignoreRule
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r := ignoreRule{}
		if strings.HasPrefix(line, "!") {
			r.negated = true
			line = line[1:]
		}
		if strings.HasSuffix(line, "/") {
			r.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		if strings.HasPrefix(line, "/") {
			r.anchored = true
			line = line[1:]
		}
		if line == "" {
			continue
		}
		if strings.Contains(line, "/") {
			r.anchored = true
		}
		r.pattern = line
		rules = append(rules, r)
	}
	return rules
}

func (r ignoreRule) match(rel string, isDir bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	if r.anchored {
		return matchGlob(r.pattern, rel)
	}
	return matchGlob(r.pattern, path.Base(rel)) || matchGlob(r.pattern, rel)
}

// matchGlob matches pattern against name, supporting "**" path segments in
// addition to path.Match wildcards.
func matchGlob(pattern, name string) bool {
	if !strings.Contains(pattern, "**") {
		ok, _ := path.Match(pattern, name)
		return ok
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, seg []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			pat = pat[1:]
			if len(pat) == 0 {
				return true
			}
			for i := 0; i <= len(seg); i++ {
				if matchSegments(pat, seg[i:]) {
					return true
				}
			}
			return false
		}
		if len(seg) == 0 {
			return false
		}
		ok, _ := path.Match(pat[0], seg[0])
		if !ok {
			return false
		}
		pat, seg = pat[1:], seg[1:]
	}
	return len(seg) == 0
}

// isIgnored checks rules from ancestor directories in order (root down to the
// entry's parent); the last matching rule decides.
func isIgnored(rulesByDir map[string][]ignoreRule, rel string, isDir bool) bool {
	var dirs []string
	for d := path.Dir(rel); ; d = path.Dir(d) {
		dirs = append(dirs, d)
		if d == "." {
			break
		}
	}
	ignored := false
	for i := len(dirs) - 1; i >= 0; i-- {
		base := dirs[i]
		sub := rel
		if base != "." {
			sub = strings.TrimPrefix(rel, base+"/")
		}
		for _, r := range rulesByDir[base] {
			if r.match(sub, isDir) {
				ignored = !r.negated
			}
		}
	}
	return ignored
}

// walkSnapshot walks dir, respecting builtinIgnored and any .gitignore files.
// Returns errTooLarge if file count or any single file size exceeds the limits.
func walkSnapshot(dir string) (map[string][]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	rulesByDir := make(map[string][]ignoreRule)
	snap := make(map[string][]byte)
	var walkErr error

	fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == "." {
			if gi, err := root.ReadFile(".gitignore"); err == nil {
				rulesByDir["."] = parseGitignore(gi)
			}
			return nil
		}
		if d.IsDir() {
			if builtinIgnored[d.Name()] || isIgnored(rulesByDir, p, true) {
				return fs.SkipDir
			}
			if gi, err := root.ReadFile(p + "/.gitignore"); err == nil {
				rulesByDir[p] = parseGitignore(gi)
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if builtinIgnored[d.Name()] || isIgnored(rulesByDir, p, false) {
			return nil
		}
		if len(snap) >= maxSnapshotFiles {
			walkErr = errTooLarge
			return fs.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Size() > maxSnapshotFileSize {
			walkErr = errTooLarge
			return fs.SkipAll
		}
		data, err := root.ReadFile(p)
		if err != nil {
			return nil
		}
		if int64(len(data)) > maxSnapshotFileSize {
			walkErr = errTooLarge
			return fs.SkipAll
		}
		snap[p] = data
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	return snap, nil
}

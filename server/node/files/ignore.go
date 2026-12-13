// Parsing of .gitignore files, for listing a workspace that git does not
// list.
//
// Adapted from github.com/Licoy/huncrow internal/search/ignore.go and glob.go
// (v0.6.0, commit 9d6b5c0), AGPL-3.0; modified for Trizano on 2026-12-10.

package files

import (
	"path"
	"strings"
)

// ignoreGlob is one .gitignore pattern.
type ignoreGlob struct {
	parts []string
	// basename is set for a pattern without a slash, which matches a name at
	// any depth; dirOnly for one that ends in a slash.
	basename bool
	dirOnly  bool
}

type ignoreRule struct {
	pattern ignoreGlob
	negate  bool
}

// ignoreRules are the rules of one directory's .gitignore, that of its parent
// behind them.
type ignoreRules struct {
	// prefix is the directory of the file, with a trailing slash, "" for the
	// workspace's.
	prefix string
	rules  []ignoreRule
	parent *ignoreRules
}

// ignores tells whether the rules, the last that matches deciding and the
// nearest file first, ignore the path rel.
func (r *ignoreRules) ignores(rel string, isDir bool) bool {
	for cur := r; cur != nil; cur = cur.parent {
		parts := strings.Split(strings.TrimPrefix(rel, cur.prefix), "/")
		for i := len(cur.rules) - 1; i >= 0; i-- {
			if rule := cur.rules[i]; rule.pattern.matches(parts, isDir) {
				return !rule.negate
			}
		}
	}
	return false
}

// parseIgnoreRules parses the text of a .gitignore. A pattern that is not
// valid, as for path.Match, is left out as git leaves it.
func parseIgnoreRules(raw []byte) []ignoreRule {
	var out []ignoreRule
	text := strings.TrimPrefix(string(raw), "\ufeff")
	for line := range strings.SplitSeq(text, "\n") {
		line = trimIgnoreSpaces(strings.TrimSuffix(line, "\r"))
		if line == "" || line[0] == '#' {
			continue
		}
		line, negate := strings.CutPrefix(line, "!")
		if line == "" {
			continue
		}
		if pattern, ok := parseIgnoreGlob(normalizeIgnoreClass(line)); ok {
			out = append(out, ignoreRule{pattern, negate})
		}
	}
	return out
}

func parseIgnoreGlob(pattern string) (ignoreGlob, bool) {
	withoutSuffix := strings.TrimSuffix(pattern, "/")
	g := ignoreGlob{
		parts:    strings.Split(strings.TrimPrefix(withoutSuffix, "/"), "/"),
		basename: !strings.Contains(withoutSuffix, "/"),
		dirOnly:  pattern != withoutSuffix,
	}
	for _, part := range g.parts {
		if _, err := path.Match(part, ""); err != nil {
			return ignoreGlob{}, false
		}
	}
	return g, true
}

func (g ignoreGlob) matches(parts []string, isDir bool) bool {
	if g.dirOnly && !isDir {
		return false
	}
	if !g.basename {
		return matchIgnoreParts(g.parts, parts)
	}
	ok, _ := path.Match(g.parts[0], parts[len(parts)-1])
	return ok
}

// matchIgnoreParts matches the path segments against the pattern's, where
// "**" matches any number of segments. It backtracks only to the most recent
// "**": the earlier ones matched the shortest prefixes, so advancing them
// cannot make more suffixes available.
func matchIgnoreParts(pattern, parts []string) bool {
	p, n, star, consumed := 0, 0, -1, 0
	for {
		if p == len(pattern) && n == len(parts) {
			return true
		}
		if p < len(pattern) && pattern[p] == "**" {
			p++
			if p == len(pattern) {
				return n < len(parts)
			}
			star, consumed = p, n
			continue
		}
		if p < len(pattern) && n < len(parts) {
			if ok, _ := path.Match(pattern[p], parts[n]); ok {
				p++
				n++
				continue
			}
		}
		if star < 0 || consumed == len(parts) {
			return false
		}
		consumed++
		p, n = star, consumed
	}
}

// trimIgnoreSpaces drops the trailing spaces of a line that are not escaped.
func trimIgnoreSpaces(line string) string {
	for end := len(line); end > 0 && line[end-1] == ' '; end-- {
		i := end - 2
		for i >= 0 && line[i] == '\\' {
			i--
		}
		if (end-2-i)%2 == 1 {
			return line
		}
		line = line[:end-1]
	}
	return line
}

// normalizeIgnoreClass turns the "[!" that git takes to start a negated
// range into the "[^" path.Match takes.
func normalizeIgnoreClass(pattern string) string {
	if !strings.Contains(pattern, "[!") {
		return pattern
	}
	value := []byte(pattern)
	inClass := false
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			i++
		case ']':
			inClass = false
		case '[':
			if !inClass && i+1 < len(value) && value[i+1] == '!' {
				value[i+1] = '^'
			}
			inClass = true
		}
	}
	return string(value)
}

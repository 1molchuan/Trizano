package grep

import (
	"path"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
)

// Globs are comma-separated file filters, as an include or exclude box takes.
type Globs []globPattern

type globPattern struct {
	parts    []string
	dirParts []string
	hasSlash bool
}

// ParseGlobs parses filters; one that is not valid is INVALID_ARGUMENT.
func ParseGlobs(raw string) (Globs, error) {
	var out Globs
	for tok := range strings.SplitSeq(raw, ",") {
		p := strings.TrimSpace(tok)
		if p == "" {
			continue
		}
		p = strings.ReplaceAll(p, `\`, "/")
		p = strings.TrimPrefix(p, "./")
		p = strings.TrimPrefix(p, "/")
		dirOnly := strings.HasSuffix(p, "/")
		p = strings.TrimSuffix(p, "/")
		if p == "" {
			continue
		}
		parts := strings.Split(p, "/")
		for _, seg := range parts {
			if seg == "**" {
				continue
			}
			if _, err := path.Match(seg, ""); err != nil {
				return nil, connect.Errorf(connect.CodeInvalidArgument, "文件过滤模式无效 %q：%v", tok, err)
			}
		}
		if dirOnly {
			parts = append(parts, "**")
		}
		hasSlash := len(parts) > 1
		var dirParts []string
		if last := parts[len(parts)-1]; hasSlash && !dirOnly && last != "**" && !strings.ContainsAny(last, "*?[") {
			dirParts = append(slices.Clone(parts), "**")
		}
		out = append(out, globPattern{parts: parts, dirParts: dirParts, hasSlash: hasSlash})
	}
	return out, nil
}

// Match reports whether any filter matches the slash-separated relative path.
func (gs Globs) Match(rel string) bool {
	segs := strings.Split(rel, "/")
	for _, g := range gs {
		if g.match(segs) {
			return true
		}
	}
	return false
}

func (g globPattern) match(segs []string) bool {
	if !g.hasSlash {
		for _, seg := range segs {
			if ok, _ := path.Match(g.parts[0], seg); ok {
				return true
			}
		}
		return false
	}
	return matchParts(g.parts, segs) || (len(g.dirParts) > 0 && matchParts(g.dirParts, segs))
}

// matchParts matches path segments against glob segments, where "**" matches
// zero or more path segments and other segments use path.Match.
func matchParts(pat, segs []string) bool {
	dp := make([]bool, len(segs)+1)
	dp[0] = true
	for _, p := range pat {
		if p == "**" {
			for j := 1; j <= len(segs); j++ {
				dp[j] = dp[j] || dp[j-1]
			}
			continue
		}
		for j := len(segs); j >= 1; j-- {
			ok, _ := path.Match(p, segs[j-1])
			dp[j] = dp[j-1] && ok
		}
		dp[0] = false
	}
	return dp[len(segs)]
}

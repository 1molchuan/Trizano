// Adapted from github.com/Licoy/huncrow, internal/gitx/hosting_links.go
// (v0.6.0, commit 9d6b5c0, AGPL-3.0); modified for Trizano on 2026-12-10:
// lines are from 1 and both ends are included, refs are branch names or full
// commit hashes, and the arguments are no longer checked.

package hosting

import (
	"net/url"
	"path"
	"strconv"
	"strings"
)

// FileURL links to a file of the repository, path relative to its top, at a
// ref: a branch, or a commit given in full. A selection of lines is first to
// last from 1, both included, 0 for none. It is "" for a platform it has no
// form for.
func (h Hosting) FileURL(ref, path string, first, last int) string {
	if h.Kind == Azure {
		return azureFileURL(h.Base, ref, path, first, last)
	}
	route, refPath := "/blob/", escapePath(ref)
	switch h.Kind {
	case GitHub, Gitee:
	case GitLab:
		route = "/-/blob/"
	case Bitbucket:
		route, refPath = "/src/", url.PathEscape(ref)
	case Gitea:
		typ, name := refType(ref)
		route, refPath = "/src/"+typ+"/", escapePath(name)
	default:
		return ""
	}
	link := h.Base + route + refPath + "/" + escapePath(path)
	if fragment := h.lineFragment(first, last); fragment != "" {
		link += h.sourceViewQuery(path) + fragment
	}
	return link
}

func (h Hosting) sourceViewQuery(file string) string {
	// GitHub and Gitea need the source view to resolve Markdown line anchors.
	switch strings.ToLower(path.Ext(file)) {
	case ".md", ".livemd", ".markdown", ".mdown", ".mdwn", ".mkd", ".mkdn", ".mkdown", ".ronn", ".scd", ".workbook":
		switch h.Kind {
		case GitHub:
			return "?plain=1"
		case Gitea:
			return "?display=source"
		}
	}
	return ""
}

func (h Hosting) lineFragment(first, last int) string {
	if first <= 0 {
		return ""
	}
	prefix, separator := "#L", "-L"
	switch h.Kind {
	case GitLab, Gitee:
		separator = "-"
	case Bitbucket:
		prefix, separator = "#lines-", ":"
	}
	line := prefix + strconv.Itoa(first)
	if last > first {
		line += separator + strconv.Itoa(last)
	}
	return line
}

func azureFileURL(base, ref, path string, first, last int) string {
	typ, name := refType(ref)
	version := "GB" + name
	if typ == "commit" {
		version = "GC" + name
	}
	query := url.Values{"path": {"/" + path}, "version": {version}}
	if first > 0 {
		query.Set("line", strconv.Itoa(first))
		if last > first {
			query.Set("lineEnd", strconv.Itoa(last))
		}
	}
	return base + "?" + query.Encode()
}

// CommitURL links to a commit, by its full hash. It is "" for a platform it
// has no form for.
func (h Hosting) CommitURL(hash string) string {
	switch h.Kind {
	case GitHub, Gitee, Azure, Gitea:
		return h.Base + "/commit/" + hash
	case GitLab:
		return h.Base + "/-/commit/" + hash
	case Bitbucket:
		return h.Base + "/commits/" + hash
	}
	return ""
}

// CompareURL opens the page to merge the branch head into base, where the
// pull request is made. It is "" for a platform it has no form for.
func (h Hosting) CompareURL(base, head string) string {
	if h.Kind == Azure {
		query := url.Values{"sourceRef": {head}, "targetRef": {base}}
		return h.Base + "/pullrequestcreate?" + query.Encode()
	}
	comparison := escapePath(base) + "..." + escapePath(head)
	switch h.Kind {
	case GitHub:
		return h.Base + "/compare/" + comparison + "?expand=1"
	case GitLab:
		return h.Base + "/-/compare/" + comparison
	case Bitbucket:
		return h.Base + "/branches/compare/" + url.PathEscape(head) + "%0D" + url.PathEscape(base)
	case Gitee, Gitea:
		return h.Base + "/compare/" + comparison
	}
	return ""
}

// PullRequestWord is what a platform calls the request to merge a branch.
func (h Hosting) PullRequestWord() string {
	if h.Kind == GitLab {
		return "合并请求"
	}
	return "拉取请求"
}

// refType tells what a ref names: a commit when it is a full hash, else a
// branch.
func refType(ref string) (typ, name string) {
	if (len(ref) == 40 || len(ref) == 64) && !strings.ContainsFunc(ref, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F')
	}) {
		return "commit", ref
	}
	return "branch", ref
}

// Package hosting is the web pages of a git remote on the platform that
// hosts it: the link to a file at a line, to a commit and to a new pull
// request. The node lists a work tree's remotes (GitService.GetGitHosting);
// what the links are built from is here, as pure functions.
//
// Parse and the link builders are huncrow's gitx/hosting.go and
// hosting_links.go (github.com/Licoy/huncrow, v0.6.0, commit 9d6b5c0,
// AGPL-3.0), modified for Trizano on 2026-12-10: the settings' hint of what
// a self-hosted remote is, and the checks of the arguments of the builders,
// are gone (a remote of a host it does not know has no links), and lines
// are counted from 1, both ends inclusive.
package hosting

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Kind is a hosting platform, whose URLs have a form of their own.
type Kind int

const (
	Unknown Kind = iota
	GitHub
	GitLab
	Bitbucket
	Gitee
	Azure
	Gitea
)

// Name is the platform as the menus say it, "" for an unknown one.
func (k Kind) Name() string {
	return [...]string{"", "GitHub", "GitLab", "Bitbucket", "Gitee", "Azure DevOps", "Gitea"}[k]
}

// Hosting is a remote's web location.
type Hosting struct {
	Kind Kind
	// Base is the repository's web address, "https://github.com/owner/repo".
	Base string
}

// Parse maps the HTTP(S), SSH and SCP-style address of a remote to its web
// location. The address is what the node's git says, so it is checked once
// here: false for one that names no repository on a host.
func Parse(remote string) (Hosting, bool) {
	u, ok := parseRemote(strings.TrimSpace(remote))
	if !ok || !validHost(u) {
		return Hosting{}, false
	}
	repo := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), ".git")
	if !validPath(repo) || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
		return Hosting{}, false
	}
	if u.Scheme == "ssh" {
		if repo, ok = sshLocation(u, repo); !ok {
			return Hosting{}, false
		}
	}
	kind := kindOf(u.Hostname())
	if !validRepo(kind, repo) {
		return Hosting{}, false
	}
	base := &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host), Path: "/" + repo, RawPath: "/" + escapePath(repo)}
	return Hosting{Kind: kind, Base: base.String()}, true
}

func parseRemote(remote string) (*url.URL, bool) {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		return u, err == nil && (u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "ssh")
	}
	// SCP syntax separates the authority and path with a colon outside IPv6 brackets.
	start := 0
	if end := strings.IndexByte(remote, ']'); end >= 0 && strings.Contains(remote[:end], "[") {
		start = end + 1
	}
	index := strings.IndexByte(remote[start:], ':')
	if index < 0 {
		return nil, false
	}
	index += start
	authority, repo := remote[:index], remote[index+1:]
	if strings.ContainsAny(authority, "/\\?#") || len(authority) == 1 {
		return nil, false // Includes Windows drive-relative and drive-absolute paths.
	}
	u, err := url.Parse("ssh://" + authority)
	if err != nil {
		return nil, false
	}
	u.Path = "/" + strings.TrimPrefix(repo, "/")
	return u, true
}

// sshLocation turns the SSH address of a repository into the path and host
// of its web page.
func sshLocation(u *url.URL, repo string) (string, bool) {
	host := strings.ToLower(u.Hostname())
	u.Scheme = "https"
	switch host {
	case "ssh.dev.azure.com":
		parts := strings.Split(repo, "/")
		if len(parts) != 4 || parts[0] != "v3" {
			return "", false
		}
		u.Host = "dev.azure.com"
		return parts[1] + "/" + parts[2] + "/_git/" + parts[3], true
	case "ssh.github.com":
		u.Host = "github.com"
	default:
		// SSH ingress ports on public providers do not select a web port.
		if u.Port() != "" && (u.Port() == "22" || kindOf(host) != Unknown) {
			u.Host = host
			if strings.Contains(host, ":") {
				u.Host = "[" + host + "]"
			}
		}
	}
	return repo, true
}

func kindOf(host string) Kind {
	switch strings.ToLower(host) {
	case "github.com":
		return GitHub
	case "gitlab.com":
		return GitLab
	case "bitbucket.org":
		return Bitbucket
	case "gitee.com":
		return Gitee
	case "dev.azure.com":
		return Azure
	case "gitea.com", "codeberg.org", "code.forgejo.org":
		return Gitea
	}
	return Unknown
}

func validRepo(kind Kind, repo string) bool {
	parts := strings.Split(repo, "/")
	switch kind {
	case Azure:
		return len(parts) == 4 && parts[2] == "_git"
	case GitLab:
		return len(parts) >= 2 && !strings.Contains("/"+repo+"/", "/-/")
	case Unknown:
		return true
	}
	return len(parts) == 2
}

var hostname = regexp.MustCompile(`^[\p{L}\p{N}_-]+(?:\.[\p{L}\p{N}_-]+)*\.?$`)

func validHost(u *url.URL) bool {
	if port := u.Port(); port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return false
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return false
	}
	if strings.HasPrefix(u.Host, "[") {
		ip, err := netip.ParseAddr(u.Hostname())
		return err == nil && ip.Is6() && ip.Zone() == ""
	}
	return hostname.MatchString(u.Hostname())
}

func validPath(path string) bool {
	if strings.ContainsRune(path, '\\') || strings.ContainsFunc(path, func(r rune) bool { return r < 32 || r == 127 }) {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

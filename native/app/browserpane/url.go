package browserpane

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	scheme   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)
	portOnly = regexp.MustCompile(`^:\d+(/|$)`)
	local    = regexp.MustCompile(`(?i)^(localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1\])(:\d+)?(/|$)`)
)

// loopbackHosts are the hosts of the node's own servers, and the wildcard.
var loopbackHosts = map[string]bool{"127.0.0.1": true, "localhost": true, "0.0.0.0": true, "::1": true}

// Normalize is the address typed in the address bar as one to navigate to
// (normalizeBrowserUrl).
func Normalize(raw string) string {
	s := strings.TrimSpace(raw)
	switch {
	case s == "":
		return "about:blank"
	case scheme.MatchString(s) || s == "about:blank":
		return s
	case portOnly.MatchString(s):
		return "http://127.0.0.1" + s
	case local.MatchString(s):
		return "http://" + s
	}
	return "https://" + s
}

// Loopback is the port of an http address of a loopback or wildcard host
// with a port stated, and the address as the desktop forwards it, on
// 127.0.0.1 (parseLoopbackPort); ok is false for any other.
func Loopback(raw string) (port int, forwarded string, ok bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || !loopbackHosts[strings.ToLower(u.Hostname())] || u.Port() == "" {
		return 0, "", false
	}
	port, err = strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return 0, "", false
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	forwarded = "http://127.0.0.1:" + u.Port() + path
	if u.RawQuery != "" || u.ForceQuery {
		forwarded += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		forwarded += "#" + u.EscapedFragment()
	}
	return port, forwarded, true
}

package markdown

import (
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/1molchuan/trizano/native/state"
)

// The patterns of web/src/components/Markdown.tsx, as it reads what text
// names: files, web addresses and delegated sessions.
var (
	// fileRefRe matches file paths with either a slash or an explicit :line
	// suffix (not plain words like `ls`); on Windows also C:\Users\me\a.go
	// and C:/Users/me/a.go.
	fileRefRe = regexp.MustCompile(`^([A-Za-z]:[\\/][\w@.-]+(?:[\\/][\w@.-]+)*|(?:~/|/|\.{1,2}/)?[\w@.-]+(?:/[\w@.-]+)+|[\w.-]+\.[a-zA-Z0-9]{1,8})(?::(\d+)(?:-\d+)?(?::\d+)?)?$`)
	// mimeRe matches media types, which are not paths.
	mimeRe        = regexp.MustCompile(`(?i)^(?:application|text|image|audio|video|font|multipart|message|model)/(?:[\w-]+|(?:vnd|x|prs)[.-][\w.+-]+|[\w.-]+\+[\w.-]+)$`)
	fileExtRe     = regexp.MustCompile(`\.[a-zA-Z0-9]{1,8}$`)
	webHostPortRe = regexp.MustCompile(`(?i)^(?:localhost|\d{1,3}(?:\.\d{1,3}){3}|\[[0-9a-fA-F:]+\]):\d{1,5}(?:/\S*)?$`)
	webDomainRe   = regexp.MustCompile(`(?i)^(?:[a-z0-9-]+\.)+(?:com|org|net|io|dev|cn|ai|co|edu|gov|me|xyz|cloud|info|uk|jp|de|hk|tw|sg)(:\d{1,5})?(/\S*)?$`)
	webUnsafeRe   = regexp.MustCompile(`[<>{}$*]|[^\x20-\x7e]`)
	externalRe    = regexp.MustCompile(`(?i)^(https?:|mailto:|tel:|javascript:|data:|blob:|#)`)
	schemeRe      = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)
	hashLineRe    = regexp.MustCompile(`(?i)^L?(\d+)(?:-L?\d+)?$`)
	colonLineRe   = regexp.MustCompile(`^(.+?):(\d+)(?:-\d+)?(?::\d+)?$`)
	driveRe       = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	driveRootRe   = regexp.MustCompile(`^[A-Za-z]:/`)
	sessionLinkRe = regexp.MustCompile(`(?i)^trizano-session://([^/\s]+)/(sessions/[^\s#?]+)$`)
)

// imageExts are the extensions of images (web/src/lib/fileIcon.ts IMAGE).
var imageExts = map[string]bool{"png": true, "jpg": true, "jpeg": true, "gif": true, "webp": true, "avif": true, "svg": true,
	"ico": true, "bmp": true, "tif": true, "tiff": true, "heic": true, "heif": true}

// loopbackHosts are the hosts of the node's own servers
// (web/src/components/panes/browser/url.ts).
var loopbackHosts = map[string]bool{"127.0.0.1": true, "localhost": true, "0.0.0.0": true, "[::1]": true}

// isImagePath reports whether a path, or an address, names an image.
func isImagePath(p string) bool {
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	name := path.Base(strings.ReplaceAll(p, `\`, "/"))
	dot := strings.LastIndexByte(name, '.')
	return dot > 0 && imageExts[strings.ToLower(name[dot+1:])]
}

// isExternalPath reports whether a path is absolute, as the node writes
// them: "/…", "~/…" or "C:/…".
func isExternalPath(p string) bool {
	return strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~/") || driveRootRe.MatchString(p)
}

// slashPath writes a Windows path as the node gives paths: C:/Users/me/a.go.
func slashPath(p string) string {
	if !driveRe.MatchString(p) {
		return p
	}
	return strings.ToUpper(p[:1]) + strings.ReplaceAll(p[1:], `\`, "/")
}

// baseName is the last segment of a path of either slash.
func baseName(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	return p[strings.LastIndexByte(p, '/')+1:]
}

func isLoopback(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && loopbackHosts[strings.ToLower(hostOf(u))]
}

// hostOf is u's host as URL.hostname has it: an IPv6 address in brackets.
func hostOf(u *url.URL) string {
	if h := u.Hostname(); strings.Contains(h, ":") {
		return "[" + h + "]"
	}
	return u.Hostname()
}

func unescape(s string) string {
	if out, err := url.PathUnescape(s); err == nil {
		return out
	}
	return s
}

// parseLocal reads a link to a file: file:// URLs, absolute paths, "~/…"
// paths and relative ones, with a line from 1 after "#L12" or ":12", 0
// for none (parseLocalLinkHref).
func parseLocal(href string) (p string, line int, ok bool) {
	body := strings.TrimSpace(href)
	if body == "" || externalRe.MatchString(body) || strings.HasPrefix(body, "/nodes/") {
		return "", 0, false
	}
	if i := strings.IndexByte(body, '#'); i >= 0 {
		if m := hashLineRe.FindStringSubmatch(body[i+1:]); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		body = body[:i]
	}
	if i := strings.IndexByte(body, '?'); i >= 0 {
		body = body[:i]
	}
	if lower := strings.ToLower(body); strings.HasPrefix(lower, "file://") {
		body = body[len("file://"):]
		if strings.HasPrefix(strings.ToLower(body), "localhost") {
			body = body[len("localhost"):]
		}
		body = unescape(body)
		// file:///C:/Users/… is C:/Users/….
		if len(body) > 1 && body[0] == '/' && driveRe.MatchString(body[1:]) {
			body = body[1:]
		}
	} else {
		// Other schemes, as vscode://, name no file; C:/… does.
		if schemeRe.MatchString(body) {
			return "", 0, false
		}
		body = unescape(body)
	}
	// A line after the path, but not a drive's colon.
	if m := colonLineRe.FindStringSubmatch(body); m != nil && !driveRe.MatchString(m[1]+":/") {
		body = m[1]
		if line == 0 {
			line, _ = strconv.Atoi(m[2])
		}
	}
	return body, line, body != ""
}

// parseWebRef is the web address a span of code names, "" for none.
func parseWebRef(raw string) string {
	t := strings.TrimSpace(raw)
	if t == "" || strings.Contains(t, "...") || strings.Contains(t, "…") {
		return ""
	}
	if lower := strings.ToLower(t); strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		if webUnsafeRe.MatchString(t) {
			return ""
		}
		if u, err := url.Parse(t); err != nil || u.Host == "" {
			return ""
		}
		return t
	}
	if webHostPortRe.MatchString(t) {
		return "http://" + t
	}
	if m := webDomainRe.FindStringSubmatch(t); m != nil && (m[1] != "" || m[2] != "") {
		return "https://" + t
	}
	return ""
}

// parseFileRef is the file a span of code names: an absolute path must end
// in a file name with an extension or carry a line, so that routes such as
// /api/v1/users and directories stay plain.
func parseFileRef(raw string) (p string, line int, ok bool) {
	t := strings.TrimSpace(raw)
	if t == "" || len(t) > 260 || strings.Contains(t, "://") || strings.Contains(t, "...") || strings.Contains(t, "…") || mimeRe.MatchString(t) {
		return "", 0, false
	}
	m := fileRefRe.FindStringSubmatch(t)
	if m == nil {
		return "", 0, false
	}
	p = slashPath(m[1])
	hasLine := m[2] != ""
	if !strings.Contains(p, "/") && !hasLine || isExternalPath(p) && !hasLine && !fileExtRe.MatchString(p) {
		return "", 0, false
	}
	if hasLine {
		line, _ = strconv.Atoi(m[2])
	}
	return strings.TrimPrefix(p, "./"), line, true
}

// parseSession is the delegated session a trizano-session://<node>/sessions/<id>
// link names.
func parseSession(href string) (state.SessionKey, bool) {
	m := sessionLinkRe.FindStringSubmatch(href)
	if m == nil {
		return state.SessionKey{}, false
	}
	return state.KeyOf(m[1], m[2]), true
}

// The destinations a span of code links to (Options.CodeLink), which tell
// it from a link of the text to the same place: they keep the code's
// color, and say what they open in their tips.
const (
	codeFile  = "trizano-code-file:"  // <line>:<path>
	codeImage = "trizano-code-image:" // <path>
	codeWeb   = "trizano-code-web:"   // <address>
)

// fileTip is what a link to a file says it does.
func fileTip(p string, line int) string {
	if line > 0 {
		return "打开 " + p + " 第 " + strconv.Itoa(line) + " 行"
	}
	return "打开 " + p
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func itoa(n int) string { return strconv.Itoa(n) }

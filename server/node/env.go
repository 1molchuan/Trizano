package node

import (
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// adoptLoginPath adds to the daemon's PATH the directories a program the
// user starts now would get (see loginPath). A daemon started over ssh gets a
// minimal PATH, and one started before a CLI was installed lacks the
// directory its installer added. Directories already on PATH keep their
// precedence, but in WSL Windows' own come last.
func adoptLoginPath() {
	login, err := loginPath()
	if err != nil {
		slog.Warn("could not read the login PATH, keeping the inherited one", "err", err)
		return
	}
	merged := mergePath(os.Getenv("PATH"), login)
	if inWSL() {
		merged = windowsLast(merged)
	}
	os.Setenv("PATH", merged)
	slog.Info("adopted login PATH", "path", merged)
}

// mergePath appends the directories of extra that first lacks.
func mergePath(first, extra string) string {
	seen := make(map[string]bool)
	var dirs []string
	for _, list := range []string{first, extra} {
		for _, d := range filepath.SplitList(list) {
			if d != "" && !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// inWSL tells whether the node runs in a WSL distribution.
func inWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	release, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && (strings.Contains(strings.ToLower(string(release)), "microsoft") || strings.Contains(string(release), "WSL"))
}

// windowsDir matches the directories of Windows' PATH that WSL appends to
// a distribution's, like /mnt/c/Users/me/AppData/Roaming/npm.
var windowsDir = regexp.MustCompile(`^/mnt/[a-z](/|$)`)

// windowsLast moves Windows' directories behind the distribution's own. WSL
// puts them on the PATH a program inherits, ahead of those the login shell
// adds, so an agent CLI installed for Windows as well, like an npm shim,
// would win over the distribution's (nvm, ~/.local/bin).
func windowsLast(path string) string {
	var linux, windows []string
	for _, d := range filepath.SplitList(path) {
		if windowsDir.MatchString(d) {
			windows = append(windows, d)
		} else {
			linux = append(linux, d)
		}
	}
	return strings.Join(append(linux, windows...), string(os.PathListSeparator))
}

package node

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// adoptLoginPath adds to the daemon's PATH the directories a program the
// user starts now would get (see loginPath). A daemon started over ssh gets a
// minimal PATH, and one started before a CLI was installed lacks the
// directory its installer added. Directories already on PATH keep their
// precedence.
func adoptLoginPath() {
	login, err := loginPath()
	if err != nil {
		slog.Warn("could not read the login PATH, keeping the inherited one", "err", err)
		return
	}
	merged := mergePath(os.Getenv("PATH"), login)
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

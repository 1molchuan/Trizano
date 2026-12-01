package node

import (
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
)

// buildDir is the name of a directory the hub installs a build of the node
// program in: the build id.
var buildDir = regexp.MustCompile(`^[0-9a-f]{12}$`)

// pruneBuilds removes the builds of the node program that the hub installed
// beside exe, in <remote-dir>/bin/<build>/, but the newest of them: a daemon
// of the build before may still run until its turns end, and it is what to
// roll back to. A program not in a directory named for its build, like the
// node beside the hub, has nothing to prune.
func pruneBuilds(exe string) {
	build, err := buildid.Of(exe)
	if err != nil {
		slog.Warn("could not tell the node program's build", "err", err)
		return
	}
	dir := filepath.Dir(exe)
	if filepath.Base(dir) != build {
		return
	}
	root := filepath.Dir(dir)
	entries, err := os.ReadDir(root)
	if err != nil {
		slog.Warn("could not list the installed builds", "dir", root, "err", err)
		return
	}
	type installed struct {
		name string
		at   time.Time
	}
	var others []installed
	for _, e := range entries {
		if !e.IsDir() || e.Name() == build || !buildDir.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			// Removed since it was listed.
			continue
		}
		others = append(others, installed{e.Name(), info.ModTime()})
	}
	slices.SortFunc(others, func(a, b installed) int { return b.at.Compare(a.at) })
	for _, o := range others[min(1, len(others)):] {
		// On Windows the program of a daemon still running cannot go.
		if err := os.RemoveAll(filepath.Join(root, o.name)); err != nil {
			slog.Warn("could not remove an old build", "build", o.name, "err", err)
			continue
		}
		slog.Info("removed an old build", "build", o.name)
	}
}

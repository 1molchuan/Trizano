package editor

import (
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The files the window shows against the disk, without watching it: the pool
// is the one owner of whether they agree. The views showing a file, the
// editor's and the files pane's read-only preview, say so (Shown), with the
// SHA-256 of the file they hold, and read the file again as its count of
// changes goes up, the editor taking what it read as ever: a clean buffer
// its text, one with unsaved edits a conflict, a file gone DiskDeleted. The
// count goes up as an agent's tool call changed the file (Changed), and as a
// check found it other on disk than shown (StatFiles): as the window comes
// back, as a view of a file already open is shown again (view.load), as the
// keyboard goes back from the IDE's terminals to its editor (Check), and as
// a command typed in a workspace's terminal ended (CommandEnded).

// showing is a file the window's views show now.
type showing struct {
	node, workspace, wsKey, path string
	// holds are the SHA-256 each view holds of the file, "" for one that
	// holds none to compare, as an image's.
	holds []*func() string
	// rev counts the changes found, at which the views read the file again.
	rev *ui.Signal[int]
}

// sha is the SHA-256 a view holds of the file, "" when none holds one.
func (sh *showing) sha() string {
	for _, h := range sh.holds {
		if s := (*h)(); s != "" {
			return s
		}
	}
	return ""
}

// Shown says the view being made shows a file of a workspace, a path in it,
// until it goes; sha is the SHA-256 of the file the view holds now, "" for
// none. It returns the count the view reads the file again at.
func (p *Models) Shown(node, workspace, wsKey, path string, sha func() string) func() int {
	key := modelKey(wsKey, path)
	sh := p.shown[key]
	if sh == nil {
		sh = &showing{node: node, workspace: workspace, wsKey: wsKey, path: path, rev: ui.NewSignal(0)}
		p.shown[key] = sh
	}
	h := &sha
	sh.holds = append(sh.holds, h)
	ui.OnCleanup(func() {
		sh.holds = slices.DeleteFunc(sh.holds, func(x *func() string) bool { return x == h })
		if len(sh.holds) == 0 && p.shown[key] == sh {
			delete(p.shown, key)
		}
	})
	return sh.rev.Get
}

// Changed has the views showing those of a workspace's files among paths read
// them again: an agent changed them.
func (p *Models) Changed(wsKey string, paths []string) {
	for _, path := range paths {
		if sh := p.shown[modelKey(wsKey, path)]; sh != nil {
			sh.rev.Set(sh.rev.Peek() + 1)
		}
	}
}

// OnDiskChanged calls fn, until stop is called, with each workspace a check
// found files of changed on disk, for what shows more of it than the files
// shown, as the tree's folders.
func (p *Models) OnDiskChanged(fn func(wsKey string)) (stop func()) {
	f := &fn
	p.onDisk = append(p.onDisk, f)
	return func() {
		p.onDisk = slices.DeleteFunc(slices.Clone(p.onDisk), func(x *func(string)) bool { return x == f })
	}
}

// Deleted reports whether the open file is gone from disk (DiskDeleted): a
// binding reading it follows it.
func (p *Models) Deleted(wsKey, path string) bool {
	p.rev.Get()
	e := p.entries[modelKey(wsKey, path)]
	return e != nil && e.Conflict == DiskDeleted
}

// followWindow checks the files shown as the window comes back: active again
// and in sight, which both turning at once makes one check.
func (p *Models) followWindow(c *ui.Context) {
	active, hidden := c.WindowActive(), screen.Hidden(c)
	first := true
	ui.Watch(func() bool { return active.Get() && !hidden.Get() }, func(back, _ bool) {
		if back && !first {
			// The window coming back fetches the git status itself (git.Watch).
			p.checkShown("", func(node, workspace, wsKey string) { p.diskChanged(node, workspace, wsKey, false) })
		}
		first = false
	})
}

// Check checks the files of a workspace shown against the disk; files found
// changed have its git status and folders fetched again.
func (p *Models) Check(wsKey string) {
	p.checkShown(wsKey, func(node, workspace, wsKey string) { p.diskChanged(node, workspace, wsKey, true) })
}

// CommandEnded checks the files of a workspace shown against the disk, and
// has its git status and folders fetched again whatever they say: a command
// typed in one of its terminals ended, which may have switched the branch
// or changed files not shown.
func (p *Models) CommandEnded(node, workspace, wsKey string) {
	p.diskChanged(node, workspace, wsKey, true)
	p.checkShown(wsKey, func(string, string, string) {})
}

// checkShown asks the nodes about the files shown of the workspace of wsKey,
// of every one for "", that a view holds the SHA-256 of, one call for each
// workspace, and has those found other read again; found is told of each
// workspace that had any. A workspace being asked about already is not asked
// again: in a browser, the keyboard back from a terminal to the editor is the
// window back too. A node without StatFiles is left as it was.
func (p *Models) checkShown(wsKey string, found func(node, workspace, wsKey string)) {
	type group struct{ node, workspace, wsKey string }
	groups := map[group][]*showing{}
	for _, sh := range p.shown {
		if sh.sha() != "" && (wsKey == "" || sh.wsKey == wsKey) && !p.checking[sh.wsKey] {
			g := group{sh.node, sh.workspace, sh.wsKey}
			groups[g] = append(groups[g], sh)
		}
	}
	for g, list := range groups {
		req := &nodev1.StatFilesRequest{Workspace: g.workspace}
		for _, sh := range list {
			req.Files = append(req.Files, &nodev1.FileStamp{Path: sh.path, Sha256: sh.sha()})
		}
		var res *nodev1.StatFilesResponse
		p.checking[g.wsKey] = true
		p.scope.Do(func(ctx context.Context) (err error) {
			res, err = p.act.Node(g.node).Files.StatFiles(ctx, req)
			return err
		}, func(err error) {
			delete(p.checking, g.wsKey)
			switch {
			case connect.CodeOf(err) == connect.CodeUnimplemented:
				return
			case err != nil:
				p.m.Report(fmt.Errorf("核对打开的文件失败：%w", err))
				return
			}
			other := false
			for i, st := range res.GetFiles() {
				if sh := list[i]; !st.GetExists() || st.GetSha256() != sh.sha() {
					sh.rev.Set(sh.rev.Peek() + 1)
					other = true
				}
			}
			if other {
				found(g.node, g.workspace, g.wsKey)
			}
		})
	}
}

// diskChanged tells what follows OnDiskChanged that files of a workspace
// were found changed on disk other than through the window, and with git
// fetches its git status again, the branch among it.
func (p *Models) diskChanged(node, workspace, wsKey string, git bool) {
	if git {
		p.git.RefreshWorkspace(node, workspace)
	}
	for _, fn := range slices.Clone(p.onDisk) {
		(*fn)(wsKey)
	}
}

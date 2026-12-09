package node

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/git"
	"github.com/1molchuan/trizano/server/node/lsp"
)

// watchLanguageChanges tells the language servers about the files that
// changed on disk other than through an editor, from the node's events: the
// files the tools of sessions changed, and those that await review in a
// workspace whenever its review changed (which also covers what shell
// commands changed). It runs until the language service closes.
func (n *Node) watchLanguageChanges() {
	// reviewed are the files that awaited review in each workspace when
	// last read: a file leaving the review changed back, or was accepted.
	reviewed := make(map[string]map[string]nodev1.FileChangeKind)
	sub := n.events.Subscribe(0, "")
	var last uint64
	for {
		select {
		case ev := <-sub.C():
			last = ev.Seq
			n.languageChanges(ev, reviewed)
		case <-sub.Done():
			// Fell behind: go on from the last event, with those kept since.
			sub = n.events.Subscribe(last, n.events.Boot())
			for _, ev := range sub.Backlog {
				last = ev.Seq
				n.languageChanges(ev, reviewed)
			}
			sub.Backlog = nil
		case <-n.languages.Done():
			sub.Close()
			return
		}
	}
}

func (n *Node) languageChanges(ev *nodev1.Event, reviewed map[string]map[string]nodev1.FileChangeKind) {
	switch k := ev.Kind.(type) {
	case *nodev1.Event_Items:
		var changes []lsp.FileChange
		var dir string
		for _, it := range k.Items.Upsert {
			if it.GetTool().GetStatus() != nodev1.ToolStatus_TOOL_STATUS_COMPLETED {
				continue
			}
			for _, c := range it.GetTool().GetFileChanges().GetChanges() {
				p := filepath.FromSlash(c.Path)
				if !filepath.IsAbs(p) {
					if dir == "" {
						dir = n.sessionDir(k.Items.Session)
					}
					p = filepath.Join(dir, p)
				}
				changes = append(changes, lsp.FileChange{Path: p, Kind: changeKind(c.Kind)})
			}
		}
		if len(changes) != 0 {
			n.languages.FilesChanged(changes)
		}
	case *nodev1.Event_Review:
		n.reviewChanges(k.Review.Workspace, reviewed)
	}
}

// sessionDir is the directory a session's agent works in, which its tools'
// relative paths are relative to.
func (n *Node) sessionDir(name string) string {
	sess, err := n.sessions.Get(name)
	var snap *nodev1.Session
	if err == nil {
		snap, err = sess.Snapshot(context.Background())
	}
	if err != nil {
		// Deleted since: its changes need no telling.
		slog.Debug("language changes of a session", "session", name, "err", err)
		return ""
	}
	if snap.WorktreePath != "" {
		return filepath.FromSlash(snap.WorktreePath)
	}
	dir, _ := n.workspaces.Path(snap.Workspace)
	return filepath.FromSlash(dir)
}

// reviewChanges tells the servers of a workspace of the files that await
// review there and of those that no longer do, when one runs.
func (n *Node) reviewChanges(workspace string, reviewed map[string]map[string]nodev1.FileChangeKind) {
	ctx := context.Background()
	if !n.languages.Serving(ctx, workspace) {
		delete(reviewed, workspace)
		return
	}
	dir, err := n.workspaces.Path(workspace)
	var rev *nodev1.Review
	if err == nil {
		rev, err = n.review.GetReview(ctx, workspace, dir)
	}
	if err != nil {
		slog.Warn("read the review for the language servers", "workspace", workspace, "err", err)
		return
	}
	root := filepath.FromSlash(dir)
	now := make(map[string]nodev1.FileChangeKind, len(rev.Files))
	var changes []lsp.FileChange
	for _, f := range rev.Files {
		now[f.Path] = f.Kind
		changes = append(changes, lsp.FileChange{Path: filepath.Join(root, filepath.FromSlash(f.Path)), Kind: changeKind(f.Kind)})
	}
	var gone []string
	for p := range reviewed[workspace] {
		if _, ok := now[p]; !ok {
			gone = append(gone, p)
		}
	}
	reviewed[workspace] = now
	n.languages.FilesChanged(append(changes, onDisk(root, gone)...))
}

func changeKind(k nodev1.FileChangeKind) int {
	switch k {
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD:
		return lsp.FileCreated
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE:
		return lsp.FileDeleted
	}
	return lsp.FileChanged
}

// onDisk are paths of root as changed or, when gone, deleted.
func onDisk(root string, paths []string) []lsp.FileChange {
	changes := make([]lsp.FileChange, len(paths))
	for i, p := range paths {
		abs := filepath.Join(root, filepath.FromSlash(p))
		changes[i] = lsp.FileChange{Path: abs, Kind: lsp.FileChanged}
		if _, err := os.Lstat(abs); errors.Is(err, fs.ErrNotExist) {
			changes[i].Kind = lsp.FileDeleted
		}
	}
	return changes
}

// tellDiscarded tells the language servers of the files DiscardFiles put
// back, by their paths in the work tree of dir.
func (n *Node) tellDiscarded(ctx context.Context, dir string, paths []string) {
	root, err := git.Root(ctx, dir)
	if err != nil {
		slog.Warn("tell the language servers of discarded files", "dir", dir, "err", err)
		return
	}
	n.languages.FilesChanged(onDisk(filepath.FromSlash(root), paths))
}

// head is the commit HEAD of dir is at, "" before the first.
func head(ctx context.Context, dir string) string {
	out, _ := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "-q", "HEAD").Output()
	return strings.TrimSpace(string(out))
}

// tellSwitched tells the language servers of the files that differ between
// the commit HEAD of dir was at before a branch switch and the one it is at.
func (n *Node) tellSwitched(ctx context.Context, dir, before string) {
	after := head(ctx, dir)
	if before == "" || after == "" || before == after {
		return
	}
	root, err := git.Root(ctx, dir)
	var out []byte
	if err == nil {
		cmd := exec.CommandContext(ctx, "git", "-c", "core.quotepath=false", "diff", "--name-status", "--no-renames", "-z", before, after)
		cmd.Dir, cmd.Env = root, append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
		out, err = cmd.Output()
	}
	if err != nil {
		slog.Warn("tell the language servers of a branch switch", "dir", dir, "err", err)
		return
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	var changes []lsp.FileChange
	for i := 0; i+1 < len(fields); i += 2 {
		kind := lsp.FileChanged
		switch fields[i] {
		case "A":
			kind = lsp.FileCreated
		case "D":
			kind = lsp.FileDeleted
		}
		changes = append(changes, lsp.FileChange{Path: filepath.Join(filepath.FromSlash(root), filepath.FromSlash(fields[i+1])), Kind: kind})
	}
	n.languages.FilesChanged(changes)
}

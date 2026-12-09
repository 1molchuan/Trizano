package node

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/git"
	"github.com/1molchuan/trizano/server/node/store"
)

// maxDiscardBackupFile caps a file a discard backup keeps (10 MiB), as turn
// checkpoints cap theirs.
const maxDiscardBackupFile = 10 << 20

// defaultDiscardBackupDays is how long backups are kept unless the settings say
// otherwise; a week lets someone notice a mistake over a weekend.
const defaultDiscardBackupDays = 7

// diskState is what a path of a work tree holds, as far as a backup cares.
type diskState struct {
	// fp tells equal states apart: "" for nothing there, "file:<sha256>:<perm>",
	// "link:<target>", or "other" for a directory and the like.
	fp      string
	mode    uint32
	link    string
	data    []byte
	regular bool
	// big marks a regular file over maxDiscardBackupFile, which is not read.
	big bool
}

func readState(root *os.Root, rel string) (diskState, error) {
	name := filepath.FromSlash(rel)
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return diskState{}, nil
	}
	if err != nil {
		return diskState{}, err
	}
	st := diskState{mode: uint32(info.Mode().Perm())}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		st.link, err = root.Readlink(name)
		st.fp = "link:" + st.link
	case !info.Mode().IsRegular():
		st.fp = "other"
	case info.Size() > maxDiscardBackupFile:
		st.big = true
	default:
		st.regular = true
		st.data, err = root.ReadFile(name)
		st.fp = "file:" + files.SHA256(st.data) + ":" + strconv.FormatUint(uint64(st.mode), 8)
	}
	return st, err
}

// discardCapture keeps what a discard destroys.
type discardCapture struct {
	root     string
	files    []store.DiscardBackupFile
	unbacked []*nodev1.DiscardFileNote
}

// captureDiscard saves the files plan will change before it changes them.
func (n *Node) captureDiscard(plan *git.DiscardPlan) (*discardCapture, error) {
	root, err := os.OpenRoot(plan.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	c := &discardCapture{root: plan.Root}
	for _, t := range plan.Targets {
		st, err := readState(root, t.Path)
		if err != nil {
			return nil, connect.Errorf(connect.CodeInternal, "备份 %s 失败：%v", t.Path, err)
		}
		f := store.DiscardBackupFile{Path: t.Path, Existed: st.fp != "", Tracked: !t.Untracked, Mode: st.mode, Symlink: st.link}
		switch {
		case st.big:
			c.unbacked = append(c.unbacked, &nodev1.DiscardFileNote{Path: t.Path, Reason: "文件超过 10 MiB"})
			continue
		case st.fp == "other":
			c.unbacked = append(c.unbacked, &nodev1.DiscardFileNote{Path: t.Path, Reason: "不是普通文件"})
			continue
		case st.regular:
			if f.BlobSHA, err = n.review.PutBlob(st.data); err != nil {
				return nil, connect.Errorf(connect.CodeInternal, "备份 %s 失败：%v", t.Path, err)
			}
		}
		f.After = st.fp // the state before, until finish reads the one after
		c.files = append(c.files, f)
	}
	return c, nil
}

// finish reads the files as the discard left them and drops those it did not
// change.
func (c *discardCapture) finish() error {
	root, err := os.OpenRoot(c.root)
	if err != nil {
		return err
	}
	defer root.Close()
	var kept []store.DiscardBackupFile
	for _, f := range c.files {
		after, err := readState(root, f.Path)
		if err != nil {
			return err
		}
		if after.fp != f.After {
			f.After = after.fp
			kept = append(kept, f)
		}
	}
	c.files = kept
	return nil
}

// save keeps the capture for days and tells what was kept; nil when there is
// nothing to tell.
func (n *Node) saveDiscard(c *discardCapture, workspace, worktree string, days int32) (*nodev1.DiscardBackup, error) {
	if len(c.files) == 0 && len(c.unbacked) == 0 {
		return nil, nil
	}
	out := &nodev1.DiscardBackup{Files: int32(len(c.files)), Unbacked: c.unbacked}
	if len(c.files) > 0 {
		now := time.Now()
		b := &store.DiscardBackup{ID: ids.New(), Workspace: workspace, Worktree: worktree, Time: now, Expire: now.AddDate(0, 0, int(days)), Files: c.files}
		if err := n.store.PutDiscardBackup(b); err != nil {
			return nil, err
		}
		out.Id = b.ID
	}
	return out, nil
}

// discardFiles discards what the request names, keeping a backup first unless
// the settings say not to.
func (s gitService) discardFiles(ctx context.Context, req *nodev1.DiscardFilesRequest, dir string) (*nodev1.DiscardFilesResponse, error) {
	days := s.n.Settings().GetDiscardBackupDays()
	var st *nodev1.GitStatus
	var backup *nodev1.DiscardBackup
	if err := s.runGitOp(ctx, req.Workspace, dir, req.Worktree, func() error {
		plan, err := git.PlanDiscard(ctx, dir, req.Paths)
		if err != nil {
			return err
		}
		var c *discardCapture
		if days > 0 {
			if c, err = s.n.captureDiscard(plan); err != nil {
				return err
			}
		}
		st, err = plan.Run(ctx, dir)
		if c == nil {
			return err
		}
		// What the discard did before it failed is backed up as well.
		if ferr := c.finish(); ferr != nil {
			return errors.Join(err, ferr)
		}
		var serr error
		if backup, serr = s.n.saveDiscard(c, req.Workspace, req.Worktree, days); serr != nil {
			return errors.Join(err, serr)
		}
		return err
	}); err != nil {
		return nil, err
	}
	if req.Worktree == "" {
		s.n.tellDiscarded(ctx, dir, req.Paths)
	}
	return &nodev1.DiscardFilesResponse{Status: st, Backup: backup}, nil
}

func (s gitService) ListDiscardBackups(ctx context.Context, req *nodev1.ListDiscardBackupsRequest) (*nodev1.ListDiscardBackupsResponse, error) {
	bs, err := s.n.store.DiscardBackups(req.Workspace, req.Worktree)
	if err != nil {
		return nil, err
	}
	out := &nodev1.ListDiscardBackupsResponse{}
	for _, b := range bs {
		info := &nodev1.DiscardBackupInfo{Id: b.ID, CreateTime: timestamppb.New(b.Time)}
		for _, f := range b.Files {
			change := nodev1.GitChange_GIT_CHANGE_MODIFIED
			switch {
			case !f.Existed:
				change = nodev1.GitChange_GIT_CHANGE_DELETED
			case !f.Tracked:
				change = nodev1.GitChange_GIT_CHANGE_ADDED
			}
			info.Files = append(info.Files, &nodev1.DiscardBackupFile{Path: f.Path, Change: change})
		}
		out.Backups = append(out.Backups, info)
	}
	return out, nil
}

// RestoreDiscardBackup puts a file back only where the discard left it as it
// was: a file changed since is the user's newer work.
func (s gitService) RestoreDiscardBackup(ctx context.Context, req *nodev1.RestoreDiscardBackupRequest) (*nodev1.RestoreDiscardBackupResponse, error) {
	b, err := s.n.store.DiscardBackup(req.Id)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, connect.NewError(connect.CodeNotFound, "找不到这份备份，它可能已过期")
	}
	dir, err := s.resolveGitDir(ctx, b.Workspace, b.Worktree)
	if err != nil {
		return nil, err
	}
	root, err := git.Root(ctx, dir)
	if err != nil {
		return nil, err
	}
	picked := b.Files
	if len(req.Paths) > 0 {
		picked = nil
		for _, p := range req.Paths {
			i := slices.IndexFunc(b.Files, func(f store.DiscardBackupFile) bool { return f.Path == p })
			if i < 0 {
				return nil, connect.Errorf(connect.CodeInvalidArgument, "这份备份里没有 %s", p)
			}
			picked = append(picked, b.Files[i])
		}
	}
	out := &nodev1.RestoreDiscardBackupResponse{}
	// The restore goes the way the discard did, so the review keeps its place
	// whether or not a session works in the directory.
	if err := s.runGitOp(ctx, b.Workspace, dir, b.Worktree, func() error {
		return s.n.restoreFiles(root, picked, out)
	}); err != nil {
		return nil, err
	}
	if b.Worktree == "" {
		s.n.tellDiscarded(ctx, dir, out.Restored)
	}
	if out.Status, err = git.Status(ctx, dir); err != nil {
		return nil, err
	}
	return out, nil
}

func (n *Node) restoreFiles(rootDir string, picked []store.DiscardBackupFile, out *nodev1.RestoreDiscardBackupResponse) error {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range picked {
		cur, err := readState(root, f.Path)
		if err != nil {
			return connect.Errorf(connect.CodeInternal, "读取 %s 失败：%v", f.Path, err)
		}
		if cur.fp != f.After {
			out.Skipped = append(out.Skipped, &nodev1.DiscardFileNote{Path: f.Path, Reason: "丢弃之后又被改动过，没有覆盖"})
			continue
		}
		if err := n.restoreFile(root, f); err != nil {
			out.Skipped = append(out.Skipped, &nodev1.DiscardFileNote{Path: f.Path, Reason: fmt.Sprintf("写回失败：%v", err)})
			continue
		}
		out.Restored = append(out.Restored, f.Path)
	}
	return nil
}

func (n *Node) restoreFile(root *os.Root, f store.DiscardBackupFile) error {
	name := filepath.FromSlash(f.Path)
	if !f.Existed {
		return root.Remove(name)
	}
	if dir := filepath.Dir(name); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if f.Symlink != "" {
		if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return root.Symlink(f.Symlink, name)
	}
	data, err := n.review.Blob(f.BlobSHA)
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(name), ".trizano-restore-"+ids.New())
	if err := root.WriteFile(tmp, data, fs.FileMode(f.Mode)); err != nil {
		return err
	}
	// The write is cut by the umask; the file had its own mode.
	if err := root.Chmod(tmp, fs.FileMode(f.Mode)); err != nil {
		root.Remove(tmp)
		return err
	}
	if err := root.Rename(tmp, name); err != nil {
		root.Remove(tmp)
		return err
	}
	return nil
}

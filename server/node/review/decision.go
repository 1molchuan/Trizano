package review

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/store"
)

// Both sides are blob IDs. An empty ID means absent, including when the
// other side is a present, zero-byte file.
type reviewVersion struct {
	base, disk   string
	mode         fs.FileMode
	overlap      bool
	beforeManual string
}

type reviewChange struct {
	path          string
	before, after reviewVersion
}

type reviewDecision struct {
	token, head string
	changes     []reviewChange
}

func reviewChanged() error {
	return connect.NewError(connect.CodeAborted, "待审阅内容已变化，请刷新后重新核对")
}

// DecideReview serializes the version check, the entire selection and undo
// capture with other writers in this directory.
func (m *Manager) DecideReview(ctx context.Context, dir string, req *nodev1.DecideReviewRequest) (*nodev1.DecideReviewResponse, error) {
	rels, err := resolveFiles(dir, req.Paths)
	if err != nil {
		return nil, err
	}
	if len(rels) == 0 || len(rels) > 1 && (req.ResultText != nil || req.ExpectedSha256 != nil || req.ExpectedBaseSha256 != nil) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请选择明确的审阅范围")
	}
	if req.ResultText != nil && (req.ExpectedSha256 == nil || req.ExpectedBaseSha256 == nil) {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请提供这一处改动的两个文件版本")
	}
	return call(ctx, m, req.Workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.DecideReviewResponse, error) {
		hashes := make(map[string]string)
		rev, err := a.listReview(ctx, hashes)
		if err != nil {
			return nil, err
		}
		if rev.Rev != req.ExpectedRev || a.tooLarge {
			a.emit(rev, nil)
			return nil, reviewChanged()
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		decision := &reviewDecision{token: ids.New(), head: a.head}
		for _, rel := range rels {
			hash, pending := hashes[rel]
			if !pending {
				return nil, reviewChanged()
			}
			delete(hashes, rel)
			change, err := a.planDecision(ctx, root, req, rel, hash)
			if err != nil {
				return nil, err
			}
			decision.changes = append(decision.changes, change)
		}
		rev, err = a.applyDecision(ctx, root, decision.changes)
		if err != nil {
			return nil, err
		}
		a.undo.Store(decision)
		return &nodev1.DecideReviewResponse{Review: rev, UndoToken: decision.token}, nil
	})
}

// Capture bytes before changing anything, including bytes originally
// supplied by Git so undo doesn't depend on a commit remaining reachable.
func (a *dirActor) captureVersion(ctx context.Context, root *os.Root, rel string) (reviewVersion, error) {
	o := a.overrides[rel]
	v := reviewVersion{overlap: o.HumanOverlap, beforeManual: o.BeforeManualSHA}
	base, exists, err := a.readBase(ctx, rel, whole)
	if err != nil {
		return v, err
	}
	if exists {
		if v.base, err = a.mgr.blobs.put(base); err != nil {
			return v, err
		}
	}
	disk, exists, regular, err := readDisk(root, rel, whole)
	if err != nil || !exists {
		return v, err
	}
	if !regular {
		return v, connect.Errorf(connect.CodeFailedPrecondition, "%s 不是普通文件", rel)
	}
	info, err := root.Lstat(filepath.FromSlash(rel))
	if err != nil {
		return v, err
	}
	v.mode = info.Mode().Perm()
	v.disk, err = a.mgr.blobs.put(disk)
	return v, err
}

func (a *dirActor) planDecision(ctx context.Context, root *os.Root, req *nodev1.DecideReviewRequest, rel, hash string) (reviewChange, error) {
	c := reviewChange{path: rel}
	v, err := a.captureVersion(ctx, root, rel)
	if err != nil {
		return c, err
	}
	if v.disk != hash || req.ExpectedSha256 != nil && *req.ExpectedSha256 != v.disk ||
		req.ExpectedBaseSha256 != nil && *req.ExpectedBaseSha256 != v.base {
		return c, reviewChanged()
	}
	if req.Reject && v.overlap && !req.AllowManualConflict {
		return c, connect.Errorf(connect.CodeFailedPrecondition, "%s 包含手动编辑，请先核对还原范围", rel)
	}
	c.before, c.after = v, v
	if req.Reject {
		c.after.disk = v.base
		if v.base == "" {
			c.after.mode = 0
		} else if v.disk == "" {
			c.after.mode = 0o644
		}
	} else {
		c.after.base = v.disk
	}
	if req.ResultText != nil {
		if v.base == "" || v.disk == "" {
			return c, connect.NewError(connect.CodeInvalidArgument, "新增或删除的文件请按文件处理")
		}
		original, target := v.base, &c.after.base
		if req.Reject {
			original, target = v.disk, &c.after.disk
		}
		*target, err = a.patchText(original, *req.ResultText)
		if err != nil {
			return c, err
		}
		if *target == original {
			return c, reviewChanged()
		}
	}
	if c.after.base == c.after.disk {
		c.after.overlap = false
		c.after.beforeManual = ""
	}
	return c, nil
}

func (a *dirActor) patchText(sha, text string) (string, error) {
	data, err := a.mgr.blobs.get(sha, files.MaxText+1)
	if err != nil {
		return "", err
	}
	if len(data) > files.MaxText || files.IsBinary(data) {
		return "", connect.NewError(connect.CodeFailedPrecondition, "此文件仅支持按文件处理")
	}
	encoding := files.Detect(data, true)
	if _, ok := losslessText(data, encoding); !ok {
		return "", connect.NewError(connect.CodeFailedPrecondition, "无法无损还原文件编码，请按文件处理")
	}
	result, err := files.Encode(text, encoding)
	if err != nil {
		return "", err
	}
	return a.mgr.blobs.put(result)
}

// UndoReview compares both sides per path. Another file may have changed
// since the decision without invalidating this undo.
func (m *Manager) UndoReview(ctx context.Context, dir string, req *nodev1.UndoReviewRequest) (*nodev1.UndoReviewResponse, error) {
	return call(ctx, m, req.Workspace, dir, func(a *dirActor, ctx context.Context) (*nodev1.UndoReviewResponse, error) {
		decision := a.undo.Load()
		if decision == nil || decision.token != req.UndoToken || decision.head != a.head || a.tooLarge {
			return nil, connect.NewError(connect.CodeAborted, "上次审阅已失效，请重新核对文件")
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		changes := slices.Clone(decision.changes)
		for i, c := range changes {
			v, err := a.captureVersion(ctx, root, c.path)
			if err != nil {
				return nil, err
			}
			if v != c.after {
				return nil, connect.Errorf(connect.CodeAborted, "%s 已变化，无法直接撤销", c.path)
			}
			changes[i].before, changes[i].after = c.after, c.before
		}
		rev, err := a.applyDecision(ctx, root, changes)
		if err != nil {
			return nil, err
		}
		a.undo.Store(nil)
		return &nodev1.UndoReviewResponse{Review: rev}, nil
	})
}

func (a *dirActor) writeVersion(root *os.Root, rel string, from, to reviewVersion) error {
	name := filepath.FromSlash(rel)
	info, err := root.Lstat(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if info != nil && (!info.Mode().IsRegular() || info.Mode().Perm() != from.mode) {
		return reviewChanged()
	}
	hash, err := diskSum(root, rel)
	if err != nil {
		return err
	}
	if hash != from.disk {
		return reviewChanged()
	}
	if from.disk == to.disk {
		return nil
	}
	if to.disk == "" {
		return root.Remove(name)
	}
	data, err := a.mgr.blobs.get(to.disk, whole)
	if err != nil {
		return err
	}
	return files.WriteBytes(root, name, data, to.mode, true)
}

func (v reviewVersion) override(path string) store.ReviewOverride {
	return store.ReviewOverride{
		Path: path, Present: v.base != "", BlobSHA: v.base,
		HumanOverlap: v.overlap, BeforeManualSHA: v.beforeManual,
	}
}

// All preimages are available before the first write. Roll back completed
// writes if a later file or the atomic baseline update fails. The same
// version guard protects edits made by another process during rollback.
func (a *dirActor) applyDecision(ctx context.Context, root *os.Root, changes []reviewChange) (rev *nodev1.Review, err error) {
	var before, after []store.ReviewOverride
	written := 0
	committed := false
	defer func() {
		if err == nil {
			return
		}
		if committed {
			err = errors.Join(err, a.putOverrides(before...))
		}
		for i := written - 1; i >= 0; i-- {
			c := changes[i]
			if c.before.disk != c.after.disk {
				err = errors.Join(err, a.writeVersion(root, c.path, c.after, c.before))
			}
		}
	}()
	for _, c := range changes {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if err = a.writeVersion(root, c.path, c.before, c.after); err != nil {
			return nil, err
		}
		written++
		before = append(before, c.before.override(c.path))
		after = append(after, c.after.override(c.path))
	}
	if err = a.putOverrides(after...); err != nil {
		return nil, err
	}
	committed = true
	return a.check(context.WithoutCancel(ctx))
}

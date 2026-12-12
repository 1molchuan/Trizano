package node

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/review"
	"github.com/1molchuan/trizano/server/node/store"
)

// The handlers of FileService that change the files of a workspace as a person
// asks. Review sees them as a person's own changes (review.Manager.Human).

const (
	// defaultTrashDays is how long the trash keeps an entry when the node's
	// settings say nothing, a week to notice a mistake.
	defaultTrashDays = 7
	// trashSweepInterval is how often the trash is checked for entries whose
	// time is up, enough for days of retention.
	trashSweepInterval = 6 * time.Hour
)

// workspaceEntries resolves paths of the workspace at dir, none of which may
// be the workspace itself.
func workspaceEntries(dir string, paths []string) ([]string, error) {
	rels := make([]string, len(paths))
	for i, p := range paths {
		rel, err := files.Resolve(dir, p)
		if err != nil {
			return nil, err
		}
		if rel == "" {
			return nil, connect.NewError(connect.CodeInvalidArgument, "不能操作工作区本身")
		}
		rels[i] = rel
	}
	return rels, nil
}

func (n *Node) trashDays() int32 {
	if d := n.Settings().TrashRetentionDays; d != nil {
		return *d
	}
	return defaultTrashDays
}

func (s fileService) RenameFile(ctx context.Context, req *nodev1.RenameFileRequest) (*nodev1.RenameFileResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	rels, err := workspaceEntries(dir, []string{req.Path})
	if err != nil {
		return nil, err
	}
	var to string
	err = s.n.review.Human(ctx, req.Workspace, dir, rels, true, func() ([]review.Move, error) {
		var err error
		if to, err = files.Rename(dir, rels[0], req.NewName); err != nil {
			return nil, err
		}
		return []review.Move{{From: rels[0], To: to}}, nil
	})
	files.WorkspaceIndex.Invalidate(dir)
	return &nodev1.RenameFileResponse{Path: to}, err
}

func (s fileService) MoveFiles(ctx context.Context, req *nodev1.MoveFilesRequest) (*nodev1.MoveFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	rels, err := workspaceEntries(dir, req.Paths)
	if err != nil {
		return nil, err
	}
	var moved []string
	err = s.n.review.Human(ctx, req.Workspace, dir, rels, true, func() ([]review.Move, error) {
		var err error
		if moved, err = files.Move(dir, rels, req.DestDir); err != nil {
			return nil, err
		}
		moves := make([]review.Move, len(rels))
		for i := range rels {
			moves[i] = review.Move{From: rels[i], To: moved[i]}
		}
		return moves, nil
	})
	files.WorkspaceIndex.Invalidate(dir)
	return &nodev1.MoveFilesResponse{Paths: moved}, err
}

func (s fileService) CopyFiles(ctx context.Context, req *nodev1.CopyFilesRequest) (*nodev1.CopyFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	if _, err := workspaceEntries(dir, req.Paths); err != nil {
		return nil, err
	}
	var made []string
	err = s.n.review.Human(ctx, req.Workspace, dir, nil, false, func() ([]review.Move, error) {
		var err error
		if made, err = files.Copy(dir, req.Paths, req.DestDir); err != nil {
			return nil, err
		}
		moves := make([]review.Move, len(made))
		for i, p := range made {
			moves[i] = review.Move{To: p}
		}
		return moves, nil
	})
	files.WorkspaceIndex.Invalidate(dir)
	return &nodev1.CopyFilesResponse{Paths: made}, err
}

func (s fileService) CountFiles(ctx context.Context, req *nodev1.CountFilesRequest) (*nodev1.CountFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	res := &nodev1.CountFilesResponse{RetentionDays: s.n.trashDays()}
	for _, p := range req.Paths {
		items, _, err := files.Measure(dir, p)
		if err != nil {
			return nil, err
		}
		res.Items += items
	}
	return res, nil
}

func (s fileService) DeleteFiles(ctx context.Context, req *nodev1.DeleteFilesRequest) (*nodev1.DeleteFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	rels, err := workspaceEntries(dir, req.Paths)
	if err != nil {
		return nil, err
	}
	res := &nodev1.DeleteFilesResponse{}
	err = s.n.review.Human(ctx, req.Workspace, dir, rels, false, func() ([]review.Move, error) {
		var moves []review.Move
		for _, rel := range rels {
			id := ids.New()
			t, err := files.Trash(dir, rel, s.n.layout.Trash(), id)
			if err != nil {
				return moves, err
			}
			err = s.n.store.PutTrashItem(store.TrashItem{
				ID: id, Workspace: req.Workspace, Path: rel, DeleteTime: time.Now(), Device: req.Device,
				Directory: t.Directory, Size: t.Size, Items: t.Items,
			})
			if err != nil {
				return moves, err
			}
			res.Ids = append(res.Ids, id)
			moves = append(moves, review.Move{From: rel})
		}
		return moves, nil
	})
	files.WorkspaceIndex.Invalidate(dir)
	return res, err
}

func (s fileService) ListTrash(ctx context.Context, req *nodev1.ListTrashRequest) (*nodev1.ListTrashResponse, error) {
	items, err := s.n.store.TrashItems(req.Workspace)
	if err != nil {
		return nil, err
	}
	res := &nodev1.ListTrashResponse{RetentionDays: s.n.trashDays()}
	for _, t := range items {
		res.Entries = append(res.Entries, &nodev1.TrashEntry{
			Id: t.ID, Workspace: t.Workspace, Path: t.Path, DeleteTime: timestamppb.New(t.DeleteTime),
			Device: t.Device, Directory: t.Directory, Size: t.Size, Items: t.Items,
		})
		res.TotalSize += t.Size
	}
	return res, nil
}

func (s fileService) RestoreFiles(ctx context.Context, req *nodev1.RestoreFilesRequest) (*nodev1.RestoreFilesResponse, error) {
	items, err := s.n.store.TrashItemsByID(req.Ids)
	if err != nil {
		return nil, err
	}
	res := &nodev1.RestoreFilesResponse{}
	for _, t := range items {
		dir, err := s.n.workspaces.Path(t.Workspace)
		if connect.CodeOf(err) == connect.CodeNotFound {
			res.Skipped = append(res.Skipped, &nodev1.SkippedFile{Id: t.ID, Workspace: t.Workspace, Path: t.Path, Reason: "工作区已被移除"})
			continue
		}
		if err != nil {
			return res, err
		}
		err = s.n.review.Human(ctx, t.Workspace, dir, nil, false, func() ([]review.Move, error) {
			if err := files.Restore(s.n.layout.Trash(), t.ID, dir, t.Path); err != nil {
				return nil, err
			}
			return []review.Move{{To: t.Path}}, nil
		})
		files.WorkspaceIndex.Invalidate(dir)
		if connect.CodeOf(err) == connect.CodeAlreadyExists {
			res.Skipped = append(res.Skipped, &nodev1.SkippedFile{Id: t.ID, Workspace: t.Workspace, Path: t.Path, Reason: "原位置已有同名文件或目录"})
			continue
		}
		if err != nil {
			return res, err
		}
		if err := s.n.store.DeleteTrashItem(t.ID); err != nil {
			return res, err
		}
		res.Restored = append(res.Restored, &nodev1.RestoredFile{Id: t.ID, Workspace: t.Workspace, Path: t.Path})
	}
	return res, nil
}

func (s fileService) EmptyTrash(ctx context.Context, req *nodev1.EmptyTrashRequest) (*nodev1.EmptyTrashResponse, error) {
	items, err := s.n.store.TrashItems(req.Workspace)
	if err != nil {
		return nil, err
	}
	res := &nodev1.EmptyTrashResponse{}
	for _, t := range items {
		if len(req.Ids) > 0 && !slices.Contains(req.Ids, t.ID) {
			continue
		}
		if err := s.n.purgeTrash(t.ID); err != nil {
			return res, err
		}
		res.Removed++
	}
	return res, nil
}

// purgeTrash removes the entry id from the trash for good.
func (n *Node) purgeTrash(id string) error {
	if err := os.RemoveAll(filepath.Join(n.layout.Trash(), id)); err != nil {
		return err
	}
	return n.store.DeleteTrashItem(id)
}

// sweepTrash removes what has been in the trash longer than the node keeps it.
func (n *Node) sweepTrash(now time.Time) error {
	items, err := n.store.TrashItemsBefore(now.Add(-time.Duration(n.trashDays()) * 24 * time.Hour))
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range items {
		errs = append(errs, n.purgeTrash(t.ID))
	}
	return errors.Join(errs...)
}

// sweepTrashEvery sweeps the trash as the node starts and every
// trashSweepInterval until ctx ends.
func (n *Node) sweepTrashEvery(ctx context.Context) {
	t := time.NewTicker(trashSweepInterval)
	defer t.Stop()
	for {
		if err := n.sweepTrash(time.Now()); err != nil {
			slog.Warn("trash sweep", "err", err)
		}
		select {
		case <-t.C:
		case <-ctx.Done():
			return
		}
	}
}

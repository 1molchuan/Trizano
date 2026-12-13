package git

import (
	"context"
	"fmt"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The backups DiscardFiles makes of what it discards, and putting them back.

// ListDiscardBackups loads the backups of a work tree, the newest first. A
// node too old to keep them answers with an Unimplemented, which done gets as
// it is.
func (g *Git) ListDiscardBackups(scope state.Scope, key Key, done func([]*nodev1.DiscardBackupInfo, error)) {
	var res *nodev1.ListDiscardBackupsResponse
	scope.Do(func(ctx context.Context) error {
		var err error
		res, err = g.act.Node(key.Node).Git.ListDiscardBackups(ctx, &nodev1.ListDiscardBackupsRequest{Workspace: key.Workspace, Worktree: key.Worktree})
		return err
	}, func(err error) { done(res.GetBackups(), err) })
}

// RestoreDiscardBackup puts the files of a backup back, all of them when paths
// is empty, and takes the status the node answers with as the tree's. A failure
// goes to App.Report; done is told either way, with the error.
func (g *Git) RestoreDiscardBackup(scope state.Scope, key Key, id string, paths []string, done func(*nodev1.RestoreDiscardBackupResponse, error)) {
	var res *nodev1.RestoreDiscardBackupResponse
	scope.Do(func(ctx context.Context) error {
		var err error
		res, err = g.act.Node(key.Node).Git.RestoreDiscardBackup(ctx, &nodev1.RestoreDiscardBackupRequest{Id: id, Paths: paths})
		return err
	}, func(err error) {
		if err != nil {
			g.m.Report(fmt.Errorf("恢复已丢弃的文件失败：%w", err))
		} else {
			g.tree(key).put(res.GetStatus(), true, "")
		}
		done(res, err)
	})
}

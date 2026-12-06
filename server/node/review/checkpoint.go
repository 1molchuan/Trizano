package review

import (
	"context"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// RestorePreview tells what RestoreTurns would do.
type RestorePreview struct {
	Availability nodev1.CheckpointAvailability
	// Reason tells why, when Availability is not AVAILABLE.
	Reason string
	// Files are those RestoreTurns would write, each differing on disk from
	// what it is to become.
	Files []*nodev1.ReviewFile
}

var errCheckpointsPending = connect.NewError(connect.CodeUnimplemented, "检查点尚未实现")

// Checkpoint records the files of dir for the session's turn as it starts, or
// as it ends when end. workspace is the workspace dir belongs to, "" for a
// session's worktree: its directory then emits no ReviewChanged, so the
// workspace's review stays apart from it.
func (m *Manager) Checkpoint(ctx context.Context, workspace, dir, sessionID, turn string, end bool) error {
	return errCheckpointsPending
}

// PreviewRestore tells which files RestoreTurns would write. turns are in
// the order they ran.
func (m *Manager) PreviewRestore(ctx context.Context, workspace, dir, sessionID string, turns []string) (RestorePreview, error) {
	return RestorePreview{}, errCheckpointsPending
}

// RestoreTurns writes back the files the session's turns changed, each as it
// was when turns[0] started, and removes those that were not there then.
// turns are in the order they ran. A file changed between the turns but by
// none of them stays as it is. FAILED_PRECONDITION when the checkpoints do not
// allow it (PreviewRestore's Availability).
func (m *Manager) RestoreTurns(ctx context.Context, workspace, dir, sessionID string, turns []string) error {
	return errCheckpointsPending
}

// DropCheckpoints removes the session's checkpoints of turns.
func (m *Manager) DropCheckpoints(sessionID string, turns []string) error {
	return m.store.DeleteTurnCheckpoints(sessionID, turns)
}

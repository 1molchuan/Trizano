package session

import (
	"context"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var errEditPending = connect.NewError(connect.CodeUnimplemented, "编辑消息尚未实现")

// PreviewEdit tells what EditMessage would do for the user message item,
// changing nothing.
func (s *Session) PreviewEdit(ctx context.Context, item string) (*nodev1.PreviewEditResponse, error) {
	return nil, errEditPending
}

// EditMessage drops the turn req.Item starts and every later turn, restores
// the files they changed when req.RestoreFiles, and sends req.Text and
// req.Attachments as a new turn when there are any. A running turn is
// interrupted first and the call returns once the edit is done.
func (s *Session) EditMessage(ctx context.Context, req *nodev1.EditMessageRequest) (*nodev1.EditMessageResponse, error) {
	return nil, errEditPending
}

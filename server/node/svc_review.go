package node

import (
	"context"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/internal/ids"
	"github.com/1molchuan/trizano/server/node/files"
)

// The Connect handlers of ReviewService. They only translate requests; the
// behavior lives in review.

type reviewService struct{ n *Node }

func (s reviewService) GetReview(ctx context.Context, req *nodev1.GetReviewRequest) (*nodev1.GetReviewResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	rev, err := s.n.review.GetReview(ctx, req.Workspace, dir)
	if err != nil {
		return nil, err
	}
	return &nodev1.GetReviewResponse{Review: rev}, nil
}

func (s reviewService) GetReviewFile(ctx context.Context, req *nodev1.GetReviewFileRequest) (*nodev1.GetReviewFileResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	return s.n.review.GetReviewFile(ctx, req.Workspace, dir, req.Path)
}

func (s reviewService) DecideReview(ctx context.Context, req *nodev1.DecideReviewRequest) (*nodev1.DecideReviewResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	result, err := s.n.review.DecideReview(ctx, dir, req)
	if err == nil && req.Reject {
		files.WorkspaceIndex.Invalidate(dir)
	}
	return result, err
}

func (s reviewService) UndoReview(ctx context.Context, req *nodev1.UndoReviewRequest) (*nodev1.UndoReviewResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	result, err := s.n.review.UndoReview(ctx, dir, req)
	if err == nil {
		files.WorkspaceIndex.Invalidate(dir)
	}
	return result, err
}

func (s reviewService) AcceptFiles(ctx context.Context, req *nodev1.AcceptFilesRequest) (*nodev1.AcceptFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	rev, err := s.n.review.AcceptFiles(ctx, req.Workspace, dir, req.Paths)
	if err != nil {
		return nil, err
	}
	return &nodev1.AcceptFilesResponse{Review: rev}, nil
}

func (s reviewService) RejectFiles(ctx context.Context, req *nodev1.RejectFilesRequest) (*nodev1.RejectFilesResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	rev, err := s.n.review.RejectFiles(ctx, req.Workspace, dir, req.Paths)
	if err != nil {
		return nil, err
	}
	files.WorkspaceIndex.Invalidate(dir)
	return &nodev1.RejectFilesResponse{Review: rev}, nil
}

func (s reviewService) SetReviewBase(ctx context.Context, req *nodev1.SetReviewBaseRequest) (*nodev1.SetReviewBaseResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	return s.n.review.SetReviewBase(ctx, req.Workspace, dir, req.Path, req.BaseText, req.ExpectedBaseSha256)
}

func (s reviewService) ResetReview(ctx context.Context, req *nodev1.ResetReviewRequest) (*nodev1.ResetReviewResponse, error) {
	dir, err := s.n.workspaces.Path(req.Workspace)
	if err != nil {
		return nil, err
	}
	rev, err := s.n.review.ResetAt(ctx, req.Workspace, dir, req.ExpectedRev)
	if err != nil {
		return nil, err
	}
	return &nodev1.ResetReviewResponse{Review: rev}, nil
}

func (s reviewService) GetTurnChanges(ctx context.Context, req *nodev1.GetTurnChangesRequest) (*nodev1.GetTurnChangesResponse, error) {
	id, ok := ids.ID("sessions", req.Session)
	if !ok || req.Turn == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "请选择会话和轮次")
	}
	if _, err := s.n.sessions.Get(req.Session); err != nil {
		return nil, err
	}
	return s.n.review.TurnChanges(ctx, id, req.Turn, req.Path)
}

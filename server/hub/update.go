package hub

import (
	"context"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/internal/version"
)

const embeddedUnsupportedReason = "Hub 运行在桌面端里，随桌面端一起更新"

type hubService struct{ h *Hub }

func embeddedHubUpdate() *hubv1.HubUpdate {
	return &hubv1.HubUpdate{
		CurrentVersion:    version.Version,
		UnsupportedReason: embeddedUnsupportedReason,
	}
}

func (s hubService) GetHubUpdate(ctx context.Context, _ *hubv1.GetHubUpdateRequest) (*hubv1.GetHubUpdateResponse, error) {
	if s.h.updater == nil {
		return &hubv1.GetHubUpdateResponse{Update: embeddedHubUpdate()}, nil
	}
	return &hubv1.GetHubUpdateResponse{Update: s.h.updater.State()}, nil
}

func (s hubService) CheckHubUpdate(ctx context.Context, _ *hubv1.CheckHubUpdateRequest) (*hubv1.CheckHubUpdateResponse, error) {
	if s.h.updater == nil {
		return &hubv1.CheckHubUpdateResponse{Update: embeddedHubUpdate()}, nil
	}
	u, err := s.h.updater.Check(ctx)
	if err != nil {
		return nil, err
	}
	return &hubv1.CheckHubUpdateResponse{Update: u}, nil
}

func (s hubService) UpgradeHub(ctx context.Context, req *hubv1.UpgradeHubRequest) (*hubv1.UpgradeHubResponse, error) {
	if s.h.updater == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, embeddedUnsupportedReason)
	}
	if err := s.h.updater.Upgrade(req.Version); err != nil {
		return nil, err
	}
	return &hubv1.UpgradeHubResponse{}, nil
}

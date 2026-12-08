package fixture

import (
	"context"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
)

// EnrollmentCode is the code the sample node enrollment is approved with.
const EnrollmentCode = "246810"

// requests are the samples of what waits for the owner, as a hub lists them:
// a device that proved its key, a node, and the roster's entries.
func (a *actions) requests(now time.Time) {
	a.m.NodeEnrollments.Set([]*hubv1.NodeEnrollment{{
		Enrollment: "e1", Title: "build-box", Code: EnrollmentCode, RemoteAddr: "203.0.113.7:51234", Proven: true,
		ExpireTime: timestamppb.New(now.Add(5 * time.Minute)), KeyFingerprint: "SHA256:3f1c9a",
		Metadata: &hubv1.NodeIdentityMetadata{Hostname: "build-box", User: "ci", Os: "linux", Arch: "amd64"},
		Role:     hubv1.EnrollmentRole_ENROLLMENT_ROLE_NODE,
	}})
	a.m.Entries.Set([]*hubv1.Entry{
		{Name: "entries/mac-mini", Title: "Mac mini", Origin: "https://mac-mini.example.net"},
		{Name: "entries/vps", Title: "VPS", Origin: "https://vps.example.com:8443"},
	})
}

// devices is the DeviceService of the sample hub: a decision takes the
// pairing off the list, as the hub's event does.
type devices struct {
	hubv1connect.DeviceServiceClient
	a *actions
}

func (d devices) DecidePairing(_ context.Context, req *hubv1.DecidePairingRequest) (*hubv1.DecidePairingResponse, error) {
	rest := slices.DeleteFunc(slices.Clone(d.a.m.Pairings.Peek()), func(p *hubv1.Pairing) bool { return p.GetPairing() == req.GetPairing() })
	d.a.m.Pairings.Set(rest)
	return &hubv1.DecidePairingResponse{}, nil
}

// hubNodes is the NodeService of the sample hub, which decides enrollments.
type hubNodes struct {
	hubv1connect.NodeServiceClient
	a *actions
}

func (n hubNodes) DecideNodeEnrollment(_ context.Context, req *hubv1.DecideNodeEnrollmentRequest) (*hubv1.DecideNodeEnrollmentResponse, error) {
	list := n.a.m.NodeEnrollments.Peek()
	i := slices.IndexFunc(list, func(e *hubv1.NodeEnrollment) bool { return e.GetEnrollment() == req.GetEnrollment() })
	if req.GetApprove() && req.GetCode() != list[i].GetCode() {
		return nil, connect.NewError(connect.CodeInvalidArgument, "验证码不正确")
	}
	n.a.m.NodeEnrollments.Set(slices.Delete(slices.Clone(list), i, i+1))
	return &hubv1.DecideNodeEnrollmentResponse{}, nil
}

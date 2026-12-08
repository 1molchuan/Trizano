package fixture

import (
	"context"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
)

// EnrollmentCode is the code the sample node enrollment is approved with.
const EnrollmentCode = "246810"

// Requests adds to the samples what waits for the owner, as a hub lists it:
// a device that proved its key, and a node. Call it as the samples arrived,
// outside a view's body.
func Requests(m *state.App, now time.Time) {
	m.Pairings.Set([]*hubv1.Pairing{{
		Pairing: "p1", Title: "Safari · iPad", Kind: hubv1.DeviceKind_DEVICE_KIND_PASSKEY, Code: "482913", RemoteAddr: "192.0.2.14:49822", Proven: true,
		ExpireTime: timestamppb.New(now.Add(5 * time.Minute)),
	}})
	m.NodeEnrollments.Set([]*hubv1.NodeEnrollment{{
		Enrollment: "e1", Title: "build-box", Code: EnrollmentCode, RemoteAddr: "203.0.113.7:51234", Proven: true,
		ExpireTime: timestamppb.New(now.Add(5 * time.Minute)), KeyFingerprint: "SHA256:3f1c9a",
		Metadata: &hubv1.NodeIdentityMetadata{Hostname: "build-box", User: "ci", Os: "linux", Arch: "amd64"},
		Role:     hubv1.EnrollmentRole_ENROLLMENT_ROLE_NODE,
	}})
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

// hubNodes is the NodeService of the sample hub, which decides enrollments
// and adds and removes machines (machines.go).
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
	e := list[i]
	n.a.m.NodeEnrollments.Set(slices.Delete(slices.Clone(list), i, i+1))
	if !req.GetApprove() {
		return &hubv1.DecideNodeEnrollmentResponse{}, nil
	}
	// The node approved is known, offline until it connects back.
	info := &hubv1.Node{Name: "nodes/" + e.GetTitle(), Title: e.GetTitle(), State: hubv1.NodeState_NODE_STATE_OFFLINE, Kind: hubv1.NodeKind_NODE_KIND_REVERSE, KeyFingerprint: e.GetKeyFingerprint()}
	n.a.m.Nodes.Set(append(slices.Clip(n.a.m.Nodes.Peek()), state.NewNode(e.GetTitle(), info)))
	return &hubv1.DecideNodeEnrollmentResponse{Node: info}, nil
}

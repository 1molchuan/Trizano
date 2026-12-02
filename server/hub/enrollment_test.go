package hub

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/hub/auth"
)

func newTestKey(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return priv, spki
}

func signMsg(t *testing.T, priv *ecdsa.PrivateKey, msg string) []byte {
	t.Helper()
	sum := sha256.Sum256([]byte(msg))
	sig, err := ecdsa.SignASN1(rand.Reader, priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func newBareHub(t *testing.T) (*Hub, *httptest.Server, *httptest.Server) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	h, err := New(ctx, Config{
		DataDir: t.TempDir(),
		Origins: []string{"http://localhost:47900"},
	})
	if err != nil {
		t.Fatalf("hub.New: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	pub := httptest.NewServer(h.Handler())
	t.Cleanup(pub.Close)
	adm := httptest.NewServer(h.AdminHandler())
	t.Cleanup(adm.Close)
	return h, pub, adm
}

func TestEnrollmentHandshakeReplayRevokeAndIsolation(t *testing.T) {
	h, pubSrv, admSrv := newBareHub(t)

	pubClient := connect.NewClient(connecthttp.NewTransport(pubSrv.Client(), pubSrv.URL))
	enrollClient := hubv1connect.NewNodeEnrollmentServiceClient(pubClient)
	admClient := connect.NewClient(connecthttp.NewTransport(admSrv.Client(), admSrv.URL))
	admNodes := hubv1connect.NewNodeServiceClient(admClient)
	admDevices := hubv1connect.NewDeviceServiceClient(admClient)

	nodeKey, nodeSPKI := newTestKey(t)
	nonce := randomBytes(24)

	// 1. Self-join of the hub's own local node is rejected.
	if _, err := enrollClient.StartNodeEnrollment(t.Context(), &hubv1.StartNodeEnrollmentRequest{
		Title:       "self",
		PublicKey:   nodeSPKI,
		ClientNonce: nonce,
		Metadata:    &hubv1.NodeIdentityMetadata{Hostname: "self", InstanceHash: h.localInstanceHash},
	}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("self-join code = %v, want FailedPrecondition (err=%v)", connect.CodeOf(err), err)
	}

	// 2. Start interactive enrollment.
	startRes, err := enrollClient.StartNodeEnrollment(t.Context(), &hubv1.StartNodeEnrollmentRequest{
		Title:       "Home Box",
		PublicKey:   nodeSPKI,
		ClientNonce: nonce,
		Metadata: &hubv1.NodeIdentityMetadata{
			Hostname:     "home-box",
			Os:           "linux",
			Arch:         "amd64",
			User:         "alice",
			Version:      "0.5.3",
			InstanceHash: "other-machine-hash",
		},
	})
	if err != nil {
		t.Fatalf("StartNodeEnrollment: %v", err)
	}
	// Verify hub identity proof in StartNodeEnrollmentResponse.
	hubPub, err := auth.ParseP256PublicKey(startRes.HubPublicKey)
	if err != nil {
		t.Fatalf("ParseP256PublicKey(hub): %v", err)
	}
	helloMsg := fmt.Sprintf("molchuan-hello-v1\n%s\n%d", b64(nonce), startRes.HubTimestamp)
	if !auth.VerifySignature(hubPub, helloMsg, startRes.HubSignature) {
		t.Fatal("hub identity signature in StartNodeEnrollmentResponse failed verification")
	}

	// Approving before proof fails with FailedPrecondition.
	if _, err := admNodes.DecideNodeEnrollment(t.Context(), &hubv1.DecideNodeEnrollmentRequest{
		Enrollment: startRes.Code,
		Approve:    true,
	}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("approve unproven code = %v, want FailedPrecondition", connect.CodeOf(err))
	}

	// 3. Finish enrollment with valid node key signature.
	enrollMsg := fmt.Sprintf("molchuan-node-enroll-v1\n%s\n%s", startRes.Enrollment, b64(startRes.Challenge))
	finRes, err := enrollClient.FinishNodeEnrollment(t.Context(), &hubv1.FinishNodeEnrollmentRequest{
		Enrollment: startRes.Enrollment,
		Signature:  signMsg(t, nodeKey, enrollMsg),
	})
	if err != nil {
		t.Fatalf("FinishNodeEnrollment: %v", err)
	}
	if finRes.State != hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_PENDING {
		t.Fatalf("FinishNodeEnrollment state = %v, want PENDING", finRes.State)
	}

	// Admin socket sees the proven pending enrollment.
	listRes, err := admNodes.ListNodeEnrollments(t.Context(), &hubv1.ListNodeEnrollmentsRequest{})
	if err != nil || len(listRes.Enrollments) != 1 || !listRes.Enrollments[0].Proven {
		t.Fatalf("ListNodeEnrollments = %+v, err=%v", listRes, err)
	}

	// 4. Approve via admin socket using 6-digit code, while AwaitNodeEnrollment waits.
	awaitCh := make(chan *hubv1.AwaitNodeEnrollmentResponse, 1)
	go func() {
		res, err := enrollClient.AwaitNodeEnrollment(t.Context(), &hubv1.AwaitNodeEnrollmentRequest{
			Enrollment: startRes.Enrollment,
		})
		if err == nil {
			awaitCh <- res
		}
	}()
	time.Sleep(30 * time.Millisecond)

	decRes, err := admNodes.DecideNodeEnrollment(t.Context(), &hubv1.DecideNodeEnrollmentRequest{
		Enrollment: startRes.Code,
		Approve:    true,
	})
	if err != nil {
		t.Fatalf("DecideNodeEnrollment: %v", err)
	}
	if decRes.Node == nil || decRes.Node.Kind != hubv1.NodeKind_NODE_KIND_REVERSE {
		t.Fatalf("approved node = %+v", decRes.Node)
	}

	var nodeID string
	select {
	case awaitRes := <-awaitCh:
		if awaitRes.State != hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED || awaitRes.NodeId == "" {
			t.Fatalf("AwaitNodeEnrollment = %+v", awaitRes)
		}
		nodeID = awaitRes.NodeId
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for AwaitNodeEnrollment")
	}

	// Identity isolation: no Device was created in store.Devices, and public NodeService still rejects unauthenticated callers.
	devs, err := admDevices.ListDevices(t.Context(), &hubv1.ListDevicesRequest{})
	if err != nil || len(devs.Devices) != 0 {
		t.Fatalf("expected 0 devices after node enrollment, got %+v (err=%v)", devs, err)
	}
	unauthNodes := hubv1connect.NewNodeServiceClient(pubClient)
	if _, err := unauthNodes.ListNodes(t.Context(), &hubv1.ListNodesRequest{}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("unauthenticated ListNodes code = %v, want Unauthenticated", connect.CodeOf(err))
	}

	// Idempotent re-enrollment with the same key returns the existing node_id immediately.
	reStart, err := enrollClient.StartNodeEnrollment(t.Context(), &hubv1.StartNodeEnrollmentRequest{
		Title:       "Home Box",
		PublicKey:   nodeSPKI,
		ClientNonce: randomBytes(24),
		Metadata:    &hubv1.NodeIdentityMetadata{Hostname: "home-box"},
	})
	if err != nil {
		t.Fatalf("re-enroll Start: %v", err)
	}
	reFin, err := enrollClient.FinishNodeEnrollment(t.Context(), &hubv1.FinishNodeEnrollmentRequest{
		Enrollment: reStart.Enrollment,
		Signature:  signMsg(t, nodeKey, fmt.Sprintf("molchuan-node-enroll-v1\n%s\n%s", reStart.Enrollment, b64(reStart.Challenge))),
	})
	if err != nil || reFin.State != hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED || reFin.NodeId != nodeID {
		t.Fatalf("idempotent re-enroll = %+v, err=%v (want APPROVED, %q)", reFin, err, nodeID)
	}

	// 5. Connect handshake, anti-replay, and invalid signature rejection BEFORE WS upgrade.
	wsURL := "ws" + strings.TrimPrefix(pubSrv.URL, "http") + "/nodes-connect"

	// Missing headers -> 401 before upgrade.
	if _, resp, err := websocket.Dial(t.Context(), wsURL, nil); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing headers: resp=%v err=%v, want 401", resp, err)
	}

	// Bad signature -> 403 before upgrade, AND consumes challenge so replay gets 401.
	badConnStart, err := enrollClient.StartNodeConnect(t.Context(), &hubv1.StartNodeConnectRequest{
		NodeId:      nodeID,
		ClientNonce: randomBytes(24),
	})
	if err != nil {
		t.Fatalf("StartNodeConnect(bad): %v", err)
	}
	badHdr := http.Header{
		HeaderConnectID:     {badConnStart.ConnectId},
		HeaderNodeSignature: {base64.RawURLEncoding.EncodeToString([]byte("invalid-sig"))},
	}
	if _, resp, err := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: badHdr}); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("bad sig: resp=%v err=%v, want 403", resp, err)
	}
	// Replay of the same connect_id with a valid signature MUST fail with 401 because challenge was atomically consumed!
	validSigOfConsumed := signMsg(t, nodeKey, fmt.Sprintf("molchuan-connect-node-v1\n%s\n%s\n%s", nodeID, badConnStart.ConnectId, b64(badConnStart.Challenge)))
	replayHdr := http.Header{
		HeaderConnectID:     {badConnStart.ConnectId},
		HeaderNodeSignature: {base64.RawURLEncoding.EncodeToString(validSigOfConsumed)},
	}
	if _, resp, err := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: replayHdr}); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replayed challenge: resp=%v err=%v, want 401", resp, err)
	}

	// Valid handshake succeeds and upgrades, then replaying that connect_id is rejected with 401.
	cNonce := randomBytes(24)
	connStart, err := enrollClient.StartNodeConnect(t.Context(), &hubv1.StartNodeConnectRequest{
		NodeId:      nodeID,
		ClientNonce: cNonce,
	})
	if err != nil {
		t.Fatalf("StartNodeConnect(ok): %v", err)
	}
	hubConnectMsg := fmt.Sprintf("molchuan-connect-hub-v1\n%s\n%s\n%s", connStart.ConnectId, b64(cNonce), b64(connStart.Challenge))
	if !auth.VerifySignature(hubPub, hubConnectMsg, connStart.HubSignature) {
		t.Fatal("hub connect signature failed verification")
	}
	nodeSig := signMsg(t, nodeKey, fmt.Sprintf("molchuan-connect-node-v1\n%s\n%s\n%s", nodeID, connStart.ConnectId, b64(connStart.Challenge)))
	okHdr := http.Header{
		HeaderConnectID:     {connStart.ConnectId},
		HeaderNodeSignature: {base64.RawURLEncoding.EncodeToString(nodeSig)},
	}
	ws, resp, err := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: okHdr})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("valid WS dial failed: resp=%v err=%v", resp, err)
	}
	// Replay of the used connect_id is rejected with 401.
	if _, resp, err := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: okHdr}); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replay after successful upgrade: resp=%v err=%v, want 401", resp, err)
	}
	ws.CloseNow()

	// 6. RemoveNode clears unused challenges and rejects future StartNodeConnect with NotFound.
	pendingStart, err := enrollClient.StartNodeConnect(t.Context(), &hubv1.StartNodeConnectRequest{
		NodeId:      nodeID,
		ClientNonce: randomBytes(24),
	})
	if err != nil {
		t.Fatalf("StartNodeConnect(before remove): %v", err)
	}
	if _, err := admNodes.RemoveNode(t.Context(), &hubv1.RemoveNodeRequest{Name: "nodes/" + nodeID}); err != nil {
		t.Fatalf("RemoveNode: %v", err)
	}
	pendingSig := signMsg(t, nodeKey, fmt.Sprintf("molchuan-connect-node-v1\n%s\n%s\n%s", nodeID, pendingStart.ConnectId, b64(pendingStart.Challenge)))
	if _, resp, err := websocket.Dial(t.Context(), wsURL, &websocket.DialOptions{HTTPHeader: http.Header{
		HeaderConnectID:     {pendingStart.ConnectId},
		HeaderNodeSignature: {base64.RawURLEncoding.EncodeToString(pendingSig)},
	}}); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("challenge minted before RemoveNode was not cleared: resp=%v err=%v", resp, err)
	}
	if _, err := enrollClient.StartNodeConnect(t.Context(), &hubv1.StartNodeConnectRequest{
		NodeId:      nodeID,
		ClientNonce: randomBytes(24),
	}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("StartNodeConnect after RemoveNode code = %v, want NotFound", connect.CodeOf(err))
	}
}

func TestEnrollmentRateLimits(t *testing.T) {
	_, pubSrv, admSrv := newBareHub(t)

	// Custom RoundTripper to control X-Forwarded-For per IP.
	var currentIP string
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			r2 := r.Clone(r.Context())
			if currentIP != "" {
				r2.Header.Set("X-Forwarded-For", currentIP)
			}
			return pubSrv.Client().Transport.RoundTrip(r2)
		}),
	}
	enrollClient := hubv1connect.NewNodeEnrollmentServiceClient(connect.NewClient(connecthttp.NewTransport(httpClient, pubSrv.URL)))
	admNodes := hubv1connect.NewNodeServiceClient(connect.NewClient(connecthttp.NewTransport(admSrv.Client(), admSrv.URL)))

	startOne := func(ip string) (*hubv1.StartNodeEnrollmentResponse, error) {
		currentIP = ip
		_, spki := newTestKey(t)
		return enrollClient.StartNodeEnrollment(t.Context(), &hubv1.StartNodeEnrollmentRequest{
			Title:       "box",
			PublicKey:   spki,
			ClientNonce: randomBytes(24),
			Metadata:    &hubv1.NodeIdentityMetadata{Hostname: "box"},
		})
	}

	// 1. Max pending cap = 5.
	var ids []string
	for i := range maxPendingEnrollments {
		res, err := startOne("10.0.0.1")
		if err != nil {
			t.Fatalf("pending #%d failed: %v", i, err)
		}
		ids = append(ids, res.Enrollment)
	}
	if _, err := startOne("10.0.0.2"); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("6th pending enrollment code = %v, want ResourceExhausted", connect.CodeOf(err))
	}

	// Deny all 5 pending so pending count drops to 0.
	for _, id := range ids {
		if _, err := admNodes.DecideNodeEnrollment(t.Context(), &hubv1.DecideNodeEnrollmentRequest{Enrollment: id, Approve: false}); err != nil {
			t.Fatalf("deny %s: %v", id, err)
		}
	}

	// 2. Per-IP sliding window cap = 10 (10.0.0.1 already used 5, so 5 more succeed, 11th fails).
	for i := range maxPerIPEnrollStarts - maxPendingEnrollments {
		res, err := startOne("10.0.0.1")
		if err != nil {
			t.Fatalf("ip1 start #%d failed: %v", i, err)
		}
		if _, err := admNodes.DecideNodeEnrollment(t.Context(), &hubv1.DecideNodeEnrollmentRequest{Enrollment: res.Enrollment, Approve: false}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := startOne("10.0.0.1"); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("11th start from same IP code = %v, want ResourceExhausted", connect.CodeOf(err))
	}

	// 3. Different IP still works until global sliding window cap = 20 is reached.
	for i := range maxGlobalEnrollStarts - maxPerIPEnrollStarts {
		res, err := startOne("10.0.0.2")
		if err != nil {
			t.Fatalf("ip2 start #%d failed: %v", i, err)
		}
		if _, err := admNodes.DecideNodeEnrollment(t.Context(), &hubv1.DecideNodeEnrollmentRequest{Enrollment: res.Enrollment, Approve: false}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := startOne("10.0.0.3"); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("21st global start code = %v, want ResourceExhausted", connect.CodeOf(err))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

package hub

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/hub/store"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
	"github.com/1molchuan/1molchuan-code/server/internal/roster"
	"github.com/1molchuan/1molchuan-code/server/internal/version"
)

// JoinEntry has the entry on dataDir join the roster of the entry at
// entryURL (decentralization-spec S9.1): it enrolls its identity key as an
// entry reached at origin, which may be empty, waits for the owner to
// approve the code it prints to out, and stores the roster's root and
// statements, so the hub starting on dataDir loads that roster instead of
// starting its own. dataDir must hold no roster yet.
func JoinEntry(ctx context.Context, dataDir, entryURL, origin string, out io.Writer) error {
	target, err := nodeauth.NormalizeOrigin(entryURL, false)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(dataDir, "hub.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if root, err := st.Meta(rosterRootKey); err != nil {
		return err
	} else if root != nil {
		return fmt.Errorf("%s 已有名册，入口只能从新的数据目录加入", dataDir)
	}
	// The identity key, in the format auth.New loads.
	key, spki, err := nodeauth.LoadOrCreateKey(filepath.Join(dataDir, "identity.pem"))
	if err != nil {
		return err
	}
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}

	client := hubv1connect.NewNodeEnrollmentServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Timeout: 40 * time.Second}, target)))
	nonce := nodeauth.RandomBytes(32)
	start, err := client.StartNodeEnrollment(ctx, &hubv1.StartNodeEnrollmentRequest{
		Title:       hostname,
		PublicKey:   spki,
		ClientNonce: nonce,
		Metadata:    &hubv1.NodeIdentityMetadata{Hostname: hostname, Os: runtime.GOOS, Arch: runtime.GOARCH, Version: version.Version},
		Role:        hubv1.EnrollmentRole_ENROLLMENT_ROLE_ENTRY,
		Origin:      origin,
	})
	if err != nil {
		return err
	}
	entryKey, err := nodeauth.ParseP256PublicKey(start.HubPublicKey)
	if err != nil {
		return fmt.Errorf("入口公钥无效: %w", err)
	}
	if !nodeauth.Verify(entryKey, nodeauth.HelloMessage(nonce, start.HubTimestamp), start.HubSignature) {
		return errors.New("入口身份签名验证失败，拒绝加入")
	}
	sig, err := nodeauth.Sign(key, nodeauth.EnrollNodeMessage(start.Enrollment, start.Challenge, start.HubPublicKey))
	if err != nil {
		return err
	}
	if _, err := client.FinishNodeEnrollment(ctx, &hubv1.FinishNodeEnrollmentRequest{Enrollment: start.Enrollment, Signature: sig}); err != nil {
		return err
	}
	fmt.Fprintf(out, "正在等待入口批准本机加入…\n")
	fmt.Fprintf(out, "  入口:     %s\n", target)
	fmt.Fprintf(out, "  入口指纹: %s\n", nodeauth.KeyFingerprint(start.HubPublicKey))
	fmt.Fprintf(out, "  本入口:   %s\n", hostname)
	fmt.Fprintf(out, "  验证码:   %s\n", start.Code)
	fmt.Fprintf(out, "请在已登录的 Web / 安卓端输入此 6 位验证码批准，或在该入口的机器上运行：\n  trizano-carbon approve %s\n", start.Code)

	var res *hubv1.AwaitNodeEnrollmentResponse
	for res == nil || res.State == hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_PENDING {
		if res, err = client.AwaitNodeEnrollment(ctx, &hubv1.AwaitNodeEnrollmentRequest{Enrollment: start.Enrollment}); err != nil {
			return err
		}
	}
	switch res.State {
	case hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_DENIED:
		return errors.New("加入请求已被拒绝")
	case hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_EXPIRED:
		return errors.New("加入请求已过期，请重新运行 trizano-carbon entry join")
	}

	set := roster.NewSet()
	for _, s := range res.Statements {
		v, err := roster.Verify(s)
		if err != nil {
			return err
		}
		set.Add(v)
	}
	me := roster.Evaluate(res.Root, set).FindKey(rosterv1.Role_ROLE_ENTRY, spki)
	if me == nil {
		return fmt.Errorf("%s 发来的名册里没有本入口", target)
	}
	for _, v := range set.All() {
		if err := st.AddRosterStatement(v.ID[:], v.Signed); err != nil {
			return err
		}
	}
	// The root goes last, so a join stopped halfway can run again.
	if err := st.SetMeta(rosterRootKey, res.Root); err != nil {
		return err
	}
	fmt.Fprintf(out, "已加入，本入口在名册里的 ID 是 %s。运行 trizano-carbon 启动本入口。\n", me.ID)
	return nil
}

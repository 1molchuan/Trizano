package node

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
	"github.com/1molchuan/1molchuan-code/server/internal/version"
)

// HubConfig is persisted in <root>/hub.json (0600) after `molchuan-node join`
// succeeds and is read by `molchuan-node serve --connect`.
type HubConfig struct {
	Origin       string `json:"origin"`
	HubPublicKey []byte `json:"hub_public_key"`
	NodeID       string `json:"node_id"`
}

// JoinOptions configures interactive enrollment against a hub.
type JoinOptions struct {
	HubURL            string
	Title             string
	AllowInsecureHTTP bool
	HTTPClient        *http.Client
	Out               io.Writer
	// OnCode is invoked once the 6-digit code and hub fingerprint are known.
	OnCode func(code, hubFingerprint string)
}

// ValidateHubURL normalizes a hub URL to its canonical origin and enforces
// https everywhere except loopback, unless allowInsecureHTTP is set.
func ValidateHubURL(raw string, allowInsecureHTTP bool) (string, error) {
	return nodeauth.NormalizeOrigin(raw, allowInsecureHTTP)
}

// LoadOrCreateNodeKey loads the node's P-256 private key from path, generating
// a new one (0600) if it does not exist yet.
func LoadOrCreateNodeKey(path string) (*ecdsa.PrivateKey, []byte, error) {
	return nodeauth.LoadOrCreateKey(path)
}

// LoadHubConfig reads hub.json from path.
func LoadHubConfig(path string) (HubConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return HubConfig{}, err
	}
	var cfg HubConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return HubConfig{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.Origin == "" || len(cfg.HubPublicKey) == 0 || cfg.NodeID == "" {
		return HubConfig{}, fmt.Errorf("%s is incomplete", path)
	}
	return cfg, nil
}

// SaveHubConfig writes hub.json atomically (with file + dir fsync) and 0600 permissions.
func SaveHubConfig(path string, cfg HubConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return nodeauth.WriteFileAtomic(path, data, 0o600)
}

// Join enrolls this node with the hub interactively and saves hub.json (0600).
func Join(ctx context.Context, layout Layout, opts JoinOptions) (HubConfig, error) {
	origin, err := nodeauth.NormalizeOrigin(opts.HubURL, opts.AllowInsecureHTTP)
	if err != nil {
		return HubConfig{}, err
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 40 * time.Second}
	}

	if err := os.MkdirAll(layout.Root, 0o700); err != nil {
		return HubConfig{}, err
	}

	// Never ignore non-NotExist errors from hub.json (e.g. corrupt file or EACCES).
	var prevCfg *HubConfig
	if loaded, err := LoadHubConfig(layout.HubConfig()); err == nil {
		prevCfg = &loaded
	} else if !errors.Is(err, os.ErrNotExist) {
		return HubConfig{}, fmt.Errorf("读取已有 Hub 配置 %s 失败: %w", layout.HubConfig(), err)
	}

	key, spki, err := nodeauth.LoadOrCreateKey(layout.Key())
	if err != nil {
		return HubConfig{}, err
	}

	hostname, err := os.Hostname()
	if err != nil {
		return HubConfig{}, fmt.Errorf("获取主机名失败: %w", err)
	}
	instHash, err := nodeauth.InstanceHash(hostname, layout.Root)
	if err != nil {
		return HubConfig{}, fmt.Errorf("计算本机节点标识失败: %w", err)
	}
	username := ""
	if u, err := user.Current(); err == nil {
		username = u.Username
	}
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = hostname
	}

	client := hubv1connect.NewNodeEnrollmentServiceClient(
		connect.NewClient(connecthttp.NewTransport(httpClient, origin)),
	)
	clientNonce := nodeauth.RandomBytes(32)
	startRes, err := client.StartNodeEnrollment(ctx, &hubv1.StartNodeEnrollmentRequest{
		Title:       title,
		PublicKey:   spki,
		ClientNonce: clientNonce,
		Metadata: &hubv1.NodeIdentityMetadata{
			Hostname:     hostname,
			Os:           runtime.GOOS,
			Arch:         runtime.GOARCH,
			User:         username,
			Version:      version.Version,
			InstanceHash: instHash,
		},
	})
	if err != nil {
		return HubConfig{}, err
	}

	hubPub, err := nodeauth.ParseP256PublicKey(startRes.HubPublicKey)
	if err != nil {
		return HubConfig{}, fmt.Errorf("hub 公钥无效: %w", err)
	}
	if !nodeauth.Verify(hubPub, nodeauth.HelloMessage(clientNonce, startRes.HubTimestamp), startRes.HubSignature) {
		return HubConfig{}, errors.New("Hub 身份签名验证失败，拒绝注册")
	}

	hubFP := nodeauth.KeyFingerprint(startRes.HubPublicKey)
	// Pin strictly by hub public key regardless of origin string: switching to
	// a different hub requires explicitly removing hub.json first.
	if prevCfg != nil && !bytes.Equal(prevCfg.HubPublicKey, startRes.HubPublicKey) {
		return HubConfig{}, fmt.Errorf(
			"本地 %s 已钉住另一个 Hub（指纹 %s，地址 %s），当前目标 Hub 指纹为 %s；如确认更换 Hub，请先删除 %s 后再重新运行 join",
			layout.HubConfig(), nodeauth.KeyFingerprint(prevCfg.HubPublicKey), prevCfg.Origin, hubFP, layout.HubConfig(),
		)
	}

	enrollMsg := nodeauth.EnrollNodeMessage(startRes.Enrollment, startRes.Challenge, startRes.HubPublicKey)
	sig, err := nodeauth.Sign(key, enrollMsg)
	if err != nil {
		return HubConfig{}, err
	}
	finRes, err := client.FinishNodeEnrollment(ctx, &hubv1.FinishNodeEnrollmentRequest{
		Enrollment: startRes.Enrollment,
		Signature:  sig,
	})
	if err != nil {
		return HubConfig{}, err
	}

	var nodeID string
	if finRes.State == hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED && finRes.NodeId != "" {
		nodeID = finRes.NodeId
		fmt.Fprintf(out, "已识别为已注册节点 %s（Hub 指纹: %s）\n", nodeID, hubFP)
	} else {
		fmt.Fprintf(out, "正在等待 Hub 批准节点接入…\n")
		fmt.Fprintf(out, "  Hub:      %s\n", origin)
		fmt.Fprintf(out, "  Hub 指纹: %s\n", hubFP)
		fmt.Fprintf(out, "  节点名:   %s\n", title)
		fmt.Fprintf(out, "  系统:     %s/%s (%s@%s)\n", runtime.GOOS, runtime.GOARCH, username, hostname)
		fmt.Fprintf(out, "  验证码:   %s\n", startRes.Code)
		fmt.Fprintf(out, "请在 Web / 安卓端输入此 6 位验证码批准，或在 Hub 机器上运行：\n  molchuan approve %s\n", startRes.Code)
		if opts.OnCode != nil {
			opts.OnCode(startRes.Code, hubFP)
		}

		for {
			res, err := client.AwaitNodeEnrollment(ctx, &hubv1.AwaitNodeEnrollmentRequest{
				Enrollment: startRes.Enrollment,
			})
			if err != nil {
				return HubConfig{}, err
			}
			switch res.State {
			case hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_APPROVED:
				nodeID = res.NodeId
			case hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_DENIED:
				return HubConfig{}, errors.New("节点注册请求已被拒绝")
			case hubv1.NodeEnrollmentState_NODE_ENROLLMENT_STATE_EXPIRED:
				return HubConfig{}, errors.New("节点注册请求已过期，请重新运行 molchuan-node join")
			default:
				continue
			}
			break
		}
	}

	cfg := HubConfig{
		Origin:       origin,
		HubPublicKey: startRes.HubPublicKey,
		NodeID:       nodeID,
	}
	if err := SaveHubConfig(layout.HubConfig(), cfg); err != nil {
		return HubConfig{}, err
	}
	fmt.Fprintf(out, "注册成功！节点 ID: %s\n配置已写入: %s\n", cfg.NodeID, layout.HubConfig())
	if def, err := DefaultLayout(); err == nil && def.Root == layout.Root {
		fmt.Fprintf(out, "运行以下命令启动节点并连接到 Hub：\n  molchuan-node serve --connect\n")
	} else {
		fmt.Fprintf(out, "运行以下命令启动节点并连接到 Hub：\n  molchuan-node serve --connect --root %s\n", layout.Root)
	}
	return cfg, nil
}

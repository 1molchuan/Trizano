package node

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

// ValidateHubURL normalizes a hub URL to its origin ("scheme://host") and
// enforces https everywhere except loopback, unless allowInsecureHTTP is set.
func ValidateHubURL(raw string, allowInsecureHTTP bool) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("无效的 hub 地址 %q: %w", raw, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("hub 地址必须以 https:// 或 http:// 开头（收到 %q）", raw)
	}
	if u.Host == "" {
		return "", fmt.Errorf("hub 地址缺少主机名: %q", raw)
	}
	if u.Fragment != "" || u.RawQuery != "" {
		return "", fmt.Errorf("hub 地址不能包含查询参数或片段: %q", raw)
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("hub 地址只应包含协议和主机（如 https://hub.example），收到路径 %q", u.Path)
	}
	if scheme == "http" && !isLoopbackHost(u.Hostname()) && !allowInsecureHTTP {
		return "", errors.New("默认只允许 https 连接（仅 loopback 例外）；局域网明文 http 请显式加上 --allow-insecure-http")
	}
	return scheme + "://" + u.Host, nil
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

// LoadOrCreateNodeKey loads the node's P-256 private key from path, generating
// a new one (0600) if it does not exist yet.
func LoadOrCreateNodeKey(path string) (*ecdsa.PrivateKey, []byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, nil, err
		}
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, nil, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, nil, err
		}
		pemData := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		if err := writeFileAtomic(path, pemData, 0o600); err != nil {
			return nil, nil, err
		}
		spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		return key, spki, err
	}
	if err != nil {
		return nil, nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, nil, fmt.Errorf("%s holds no PEM block", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, nil, fmt.Errorf("%s holds no P-256 ECDSA key", path)
	}
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	return key, spki, err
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

// SaveHubConfig writes hub.json atomically with 0600 permissions.
func SaveHubConfig(path string, cfg HubConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0o600)
}

// Join enrolls this node with the hub interactively and saves hub.json (0600).
func Join(ctx context.Context, layout Layout, opts JoinOptions) (HubConfig, error) {
	origin, err := ValidateHubURL(opts.HubURL, opts.AllowInsecureHTTP)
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
	key, spki, err := LoadOrCreateNodeKey(layout.Key())
	if err != nil {
		return HubConfig{}, err
	}
	prevCfg, prevErr := LoadHubConfig(layout.HubConfig())

	hostname, _ := os.Hostname()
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
	clientNonce := randomBytes(32)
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
			InstanceHash: computeInstanceHash(hostname, layout.Root),
		},
	})
	if err != nil {
		return HubConfig{}, err
	}

	hubPub, err := parseP256PublicKey(startRes.HubPublicKey)
	if err != nil {
		return HubConfig{}, fmt.Errorf("hub 公钥无效: %w", err)
	}
	helloMsg := fmt.Sprintf("molchuan-hello-v1\n%s\n%d", b64(clientNonce), startRes.HubTimestamp)
	if !verifySignature(hubPub, helloMsg, startRes.HubSignature) {
		return HubConfig{}, errors.New("Hub 身份签名验证失败，拒绝注册")
	}
	if prevErr == nil && prevCfg.Origin == origin && !bytes.Equal(prevCfg.HubPublicKey, startRes.HubPublicKey) {
		return HubConfig{}, fmt.Errorf("Hub (%s) 的身份公钥与本地已钉住的 hub.json 不一致，拒绝注册；如确认更换了 Hub，请先删除 %s", origin, layout.HubConfig())
	}

	hubFP := keyFingerprint(startRes.HubPublicKey)
	enrollMsg := fmt.Sprintf("molchuan-node-enroll-v1\n%s\n%s", startRes.Enrollment, b64(startRes.Challenge))
	sig, err := signMessage(key, enrollMsg)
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
		fmt.Fprintf(out, "请在 Web / 安卓端核对验证码并批准，或在 Hub 机器上运行：\n  molchuan approve %s\n", startRes.Code)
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

func computeInstanceHash(hostname, root string) string {
	if root == "" {
		return ""
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	sum := sha256.Sum256([]byte(hostname + "\n" + filepath.ToSlash(filepath.Clean(abs))))
	return hex.EncodeToString(sum[:])
}

func parseP256PublicKey(spki []byte) (*ecdsa.PublicKey, error) {
	parsed, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return nil, err
	}
	pub, ok := parsed.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, errors.New("key must be P-256")
	}
	return pub, nil
}

func signMessage(key *ecdsa.PrivateKey, msg string) ([]byte, error) {
	sum := sha256.Sum256([]byte(msg))
	return ecdsa.SignASN1(rand.Reader, key, sum[:])
}

func verifySignature(pub *ecdsa.PublicKey, msg string, sig []byte) bool {
	sum := sha256.Sum256([]byte(msg))
	return ecdsa.VerifyASN1(pub, sum[:], sig)
}

func keyFingerprint(spki []byte) string {
	sum := sha256.Sum256(spki)
	return "sha256:" + hex.EncodeToString(sum[:])[:16]
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

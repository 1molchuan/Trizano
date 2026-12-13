//go:build !js

package client

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
)

// maxSkew is how far the hub's clock may be from ours, as the Android app
// and the desktop app allow, so that an old Hello cannot be replayed.
const maxSkew = 5 * time.Minute

// Pair pairs this device with the hub at addr, as the Android app does: it
// pins the identity key the hub proves with Hello, proves the vault's device
// key under the title, shows the code the owner compares through code, and
// waits for the owner to approve. It has the vault save what it got and
// returns the hub signed in.
func Pair(ctx context.Context, v Vault, addr, title string, code func(string)) (*Hub, error) {
	base := strings.TrimRight(strings.TrimSpace(addr), "/")
	if u, err := url.Parse(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%q 不是 hub 的地址：要以 http:// 或 https:// 开头", addr)
	}
	g, err := newGroup(v)
	if err != nil {
		return nil, err
	}
	auth := hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(g.http, base)))
	hubKey, err := hello(ctx, g.http, base, "")
	if err != nil {
		return nil, err
	}
	start, err := auth.StartPairing(ctx, &hubv1.StartPairingRequest{
		Title:      title,
		Credential: &hubv1.StartPairingRequest_DeviceKey{DeviceKey: v.PublicKeySPKIDER()},
	})
	if err != nil {
		return nil, err
	}
	sig, err := sign(v, "trizano-pair-v1", start.Pairing, start.GetChallenge())
	if err != nil {
		return nil, err
	}
	if _, err := auth.FinishPairing(ctx, &hubv1.FinishPairingRequest{
		Pairing: start.Pairing,
		Proof:   &hubv1.FinishPairingRequest_Signature{Signature: sig},
	}); err != nil {
		return nil, err
	}
	// Shown once the device proved its key, the code can be approved at once.
	code(start.Code)
	for {
		res, err := auth.AwaitPairing(ctx, &hubv1.AwaitPairingRequest{Pairing: start.Pairing})
		if err != nil {
			return nil, err
		}
		switch res.State {
		case hubv1.PairingState_PAIRING_STATE_APPROVED:
			if err := v.SavePairing(base, hubKey, res.SignIn.Token, res.SignIn.Device.Name); err != nil {
				return nil, err
			}
			return open(v, true)
		case hubv1.PairingState_PAIRING_STATE_DENIED:
			return nil, errors.New("这次配对被拒绝了")
		case hubv1.PairingState_PAIRING_STATE_EXPIRED:
			return nil, errors.New("配对已过期，请重新开始")
		}
	}
}

// hello asks the entry at base to sign a fresh 32-byte nonce and verifies its
// identity key (matching pinned when non-empty), clock skew (<= 5 min), and
// ECDSA-SHA256 signature. Returns the canonical base64 SPKI public key.
func hello(ctx context.Context, c *http.Client, base, pinned string) (string, error) {
	nonce := make([]byte, 32)
	rand.Read(nonce)
	payload, err := protojson.Marshal(&hubv1.HelloRequest{Nonce: nonce})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/trizano.hub.v1.AuthService/Hello", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	res := new(hubv1.HelloResponse)
	if err := readProtoJSON(resp, res); err != nil {
		return "", err
	}
	pubKey := base64.StdEncoding.EncodeToString(res.PublicKey)
	if pinned != "" && pinned != pubKey {
		return "", errors.New("这个地址上的入口不是配对时的那一台")
	}
	if time.Since(time.UnixMilli(res.Timestamp)).Abs() > maxSkew {
		return "", errors.New("入口的时钟与本机相差超过 5 分钟")
	}
	pub, err := x509.ParsePKIXPublicKey(res.PublicKey)
	if err != nil {
		return "", fmt.Errorf("Hello 的公钥不对：%w", err)
	}
	key, ok := pub.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return "", errors.New("Hello 的公钥不是 P-256 ECDSA")
	}
	digest := sha256.Sum256(fmt.Appendf(nil, "trizano-hello-v1\n%s\n%d", b64(nonce), res.Timestamp))
	if !ecdsa.VerifyASN1(key, digest[:], res.Signature) {
		return "", errors.New("Hello 的签名不对")
	}
	return pubKey, nil
}

func readProtoJSON(resp *http.Response, dst proto.Message) error {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s：%s", resp.Status, string(raw))
	}
	return protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(raw, dst)
}

// login signs the device in again with its key and returns the new ticket.
func login(ctx context.Context, auth hubv1connect.AuthServiceClient, v Vault, device string) (string, error) {
	start, err := auth.StartLogin(ctx, &hubv1.StartLoginRequest{Credential: &hubv1.StartLoginRequest_Device{Device: device}})
	if err != nil {
		return "", err
	}
	sig, err := sign(v, "trizano-login-v1", start.Login, start.GetChallenge())
	if err != nil {
		return "", err
	}
	res, err := auth.FinishLogin(ctx, &hubv1.FinishLoginRequest{
		Login: start.Login,
		Proof: &hubv1.FinishLoginRequest_Signature{Signature: sig},
	})
	if err != nil {
		return "", err
	}
	return res.SignIn.Token, nil
}

// sign signs "{kind}\n{id}\n{base64url challenge}" with the device key, the
// proof the hub checks of a pairing and of a sign-in.
func sign(v Vault, kind, id string, challenge []byte) ([]byte, error) {
	return v.SignASN1DER([]byte(kind + "\n" + id + "\n" + b64(challenge)))
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

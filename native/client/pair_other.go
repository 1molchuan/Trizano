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
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
)

// maxSkew is how far the hub's clock may be from ours, as the Android app
// and the desktop app allow, so that an old Hello cannot be replayed.
const maxSkew = 5 * time.Minute

// Pair pairs this device with the hub at addr, as the Android app does: it
// pins the identity key the hub proves with Hello, proves a new device key,
// shows the code the owner compares through code, and waits for the owner to
// approve. It saves what it got and returns the hub signed in.
func Pair(ctx context.Context, addr string, code func(string)) (*Hub, error) {
	base := strings.TrimRight(strings.TrimSpace(addr), "/")
	if u, err := url.Parse(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%q 不是 hub 的地址：要以 http:// 或 https:// 开头", addr)
	}
	auth := authAt(base)
	hubKey, err := hello(ctx, auth, nil)
	if err != nil {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	start, err := auth.StartPairing(ctx, &hubv1.StartPairingRequest{
		Title:      "Trizano Native · " + host,
		Credential: &hubv1.StartPairingRequest_DeviceKey{DeviceKey: spki},
	})
	if err != nil {
		return nil, err
	}
	sig, err := sign(key, "trizano-pair-v1", start.Pairing, start.GetChallenge())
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
			der, err := x509.MarshalPKCS8PrivateKey(key)
			if err != nil {
				return nil, err
			}
			c := &creds{URL: base, HubKey: hubKey, DeviceKey: der, Device: res.SignIn.Device.Name, Token: res.SignIn.Token}
			if err := c.save(); err != nil {
				return nil, err
			}
			return c.hub(key, true), nil
		case hubv1.PairingState_PAIRING_STATE_DENIED:
			return nil, errors.New("这次配对被拒绝了")
		case hubv1.PairingState_PAIRING_STATE_EXPIRED:
			return nil, errors.New("配对已过期，请重新开始")
		}
	}
}

// authAt is the AuthService at base, called without a ticket.
func authAt(base string) hubv1connect.AuthServiceClient {
	return hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(http.DefaultClient, base)))
}

// hello has the hub sign a fresh nonce, and returns the identity key it
// signed with once that is the key pinned, if one is, the signature checks,
// and the hub's clock is near ours.
func hello(ctx context.Context, auth hubv1connect.AuthServiceClient, pinned []byte) ([]byte, error) {
	nonce := make([]byte, 32)
	rand.Read(nonce)
	res, err := auth.Hello(ctx, &hubv1.HelloRequest{Nonce: nonce})
	if err != nil {
		return nil, err
	}
	if pinned != nil && !bytes.Equal(pinned, res.PublicKey) {
		return nil, errors.New("这个地址上的 hub 不是配对时的那一台")
	}
	pub, err := x509.ParsePKIXPublicKey(res.PublicKey)
	if err != nil {
		return nil, err
	}
	key, ok := pub.(*ecdsa.PublicKey)
	digest := sha256.Sum256(fmt.Appendf(nil, "trizano-hello-v1\n%s\n%d", b64(nonce), res.Timestamp))
	if !ok || !ecdsa.VerifyASN1(key, digest[:], res.Signature) {
		return nil, errors.New("hub 的身份签名不对")
	}
	if time.Since(time.UnixMilli(res.Timestamp)).Abs() > maxSkew {
		return nil, errors.New("hub 的时钟与本机相差超过 5 分钟")
	}
	return res.PublicKey, nil
}

// login signs the device in again with its key and returns the new ticket.
func login(ctx context.Context, auth hubv1connect.AuthServiceClient, key *ecdsa.PrivateKey, device string) (string, error) {
	start, err := auth.StartLogin(ctx, &hubv1.StartLoginRequest{Credential: &hubv1.StartLoginRequest_Device{Device: device}})
	if err != nil {
		return "", err
	}
	sig, err := sign(key, "trizano-login-v1", start.Login, start.GetChallenge())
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
func sign(key *ecdsa.PrivateKey, kind, id string, challenge []byte) ([]byte, error) {
	digest := sha256.Sum256([]byte(kind + "\n" + id + "\n" + b64(challenge)))
	return ecdsa.SignASN1(rand.Reader, key, digest[:])
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

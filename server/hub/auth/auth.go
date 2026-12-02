// Package auth decides who may use the hub: it proves the hub's identity,
// pairs new devices with the owner's approval, signs devices in with
// passkeys or device keys, and checks every request's token.
package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/go-webauthn/webauthn/webauthn"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/hub/store"
)

const (
	tokenTTL   = 30 * 24 * time.Hour
	renewEvery = time.Hour
	CookieName = "molchuan_session"
)

var errUnauthenticated = connect.NewError(connect.CodeUnauthenticated, "需要登录")

type Auth struct {
	key      *ecdsa.PrivateKey
	spki     []byte
	instance string
	store    *store.Store
	parties  map[string]*webauthn.WebAuthn
	publish  func(*hubv1.Event)

	mu       sync.Mutex
	pairings map[string]*pairing
	logins   map[string]*login
	starts   []time.Time
	active   map[string]map[*activeRequest]struct{}
}

// New loads the hub's identity key from keyPath, creating it on first use.
// origins are the web origins passkeys may be used from.
func New(keyPath string, st *store.Store, origins []string, publish func(*hubv1.Event)) (*Auth, error) {
	key, err := loadOrCreateKey(keyPath)
	if err != nil {
		return nil, err
	}
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	parties := make(map[string]*webauthn.WebAuthn)
	for _, origin := range origins {
		if parties[origin], err = newParty(origin); err != nil {
			return nil, fmt.Errorf("origin %q: %w", origin, err)
		}
	}
	sum := sha256.Sum256(spki)
	return &Auth{
		key:      key,
		spki:     spki,
		instance: hex.EncodeToString(sum[:])[:16],
		store:    st,
		parties:  parties,
		publish:  publish,
		pairings: make(map[string]*pairing),
		logins:   make(map[string]*login),
		active:   make(map[string]map[*activeRequest]struct{}),
	}, nil
}

func loadOrCreateKey(path string) (*ecdsa.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, err
		}
		pemData := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		return key, os.WriteFile(path, pemData, 0o600)
	}
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s holds no PEM block", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s holds no ECDSA key", path)
	}
	return key, nil
}

// Hello signs the caller's nonce with the hub's identity key.
func (a *Auth) Hello(nonce []byte) (*hubv1.HelloResponse, error) {
	ts := time.Now().UnixMilli()
	msg := fmt.Sprintf("molchuan-hello-v1\n%s\n%d", b64(nonce), ts)
	sig, err := a.Sign(msg)
	if err != nil {
		return nil, err
	}
	return &hubv1.HelloResponse{InstanceId: a.instance, PublicKey: a.spki, Timestamp: ts, Signature: sig}, nil
}

// PublicKeySPKI returns the hub's P-256 identity public key in SPKI DER form.
func (a *Auth) PublicKeySPKI() []byte { return a.spki }

// Sign signs sha256(msg) with the hub's P-256 identity key.
func (a *Auth) Sign(msg string) ([]byte, error) {
	digest := sha256.Sum256([]byte(msg))
	return ecdsa.SignASN1(rand.Reader, a.key, digest[:])
}

// ClientAddr returns the caller's address recorded by Auth.Wrap.
func ClientAddr(ctx context.Context) string { return infoOf(ctx).remoteAddr }

// ParseP256PublicKey parses a SubjectPublicKeyInfo DER P-256 public key.
func ParseP256PublicKey(spki []byte) (*ecdsa.PublicKey, error) { return parseDeviceKey(spki) }

// VerifySignature checks an ASN.1 ECDSA signature over sha256(msg).
func VerifySignature(pub *ecdsa.PublicKey, msg string, sig []byte) bool { return verify(pub, msg, sig) }

// KeyFingerprint returns a compact SHA-256 fingerprint for a SPKI DER public key.
func KeyFingerprint(spki []byte) string {
	sum := sha256.Sum256(spki)
	return "sha256:" + hex.EncodeToString(sum[:])[:16]
}

// issue creates a token for the device.
func (a *Auth) issue(device store.Device) (*hubv1.SignIn, error) {
	raw := make([]byte, 32)
	rand.Read(raw)
	token := b64(raw)
	expires := time.Now().Add(tokenTTL)
	if err := a.store.AddToken(hashToken(token), device.ID, expires); err != nil {
		return nil, err
	}
	return &hubv1.SignIn{Token: token, Device: deviceProto(device), ExpireTime: timestamppb.New(expires)}, nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// tokenOf reads the token of a request: the bearer token, else the cookie.
func tokenOf(authorization, cookies string) string {
	if t, ok := strings.CutPrefix(authorization, "Bearer "); ok {
		return t
	}
	parsed, err := http.ParseCookie(cookies)
	if err != nil {
		return ""
	}
	for _, c := range parsed {
		if c.Name == CookieName {
			return c.Value
		}
	}
	return ""
}

// device returns the device a token belongs to, renewing the token at most
// once an hour.
func (a *Auth) device(token string) (store.Device, error) {
	if token == "" {
		return store.Device{}, errUnauthenticated
	}
	hash := hashToken(token)
	id, _, renewed, err := a.store.Token(hash)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Device{}, errUnauthenticated
	}
	if err != nil {
		return store.Device{}, err
	}
	if time.Since(renewed) > renewEvery {
		if err := a.store.RenewToken(hash, id, time.Now().Add(tokenTTL)); err != nil {
			return store.Device{}, err
		}
	}
	return a.store.Device(id)
}

type deviceKey struct{}

// DeviceOf returns the signed-in device of a request that passed Wrap.
func DeviceOf(ctx context.Context) (store.Device, bool) {
	d, ok := ctx.Value(deviceKey{}).(store.Device)
	return d, ok
}

type requestKey struct{}

// requestInfo is what handlers need from the HTTP request.
type requestInfo struct {
	remoteAddr string
	origin     string
	secure     bool
	token      string
}

func infoOf(ctx context.Context) requestInfo {
	info, _ := ctx.Value(requestKey{}).(requestInfo)
	return info
}

// activeRequest is a running request of a device, ended when it is revoked.
type activeRequest struct{ cancel context.CancelFunc }

// Wrap lets public paths through and requires a signed-in device on the
// others. Requests of a device are canceled when the device is revoked.
func (a *Auth) Wrap(next http.Handler, public func(path string) bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := requestInfo{
			remoteAddr: clientAddr(r),
			origin:     r.Header.Get("Origin"),
			secure:     r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
			token:      tokenOf(r.Header.Get("Authorization"), r.Header.Get("Cookie")),
		}
		ctx := context.WithValue(r.Context(), requestKey{}, info)
		if public(r.URL.Path) {
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		device, err := a.device(info.token)
		if err != nil {
			writeError(w, r, err)
			return
		}
		ctx, cancel := context.WithCancel(context.WithValue(ctx, deviceKey{}, device))
		defer cancel()
		req := &activeRequest{cancel: cancel}
		a.track(device.ID, req)
		defer a.untrack(device.ID, req)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *Auth) track(deviceID string, r *activeRequest) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active[deviceID] == nil {
		a.active[deviceID] = make(map[*activeRequest]struct{})
	}
	a.active[deviceID][r] = struct{}{}
}

func (a *Auth) untrack(deviceID string, r *activeRequest) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.active[deviceID], r)
	if len(a.active[deviceID]) == 0 {
		delete(a.active, deviceID)
	}
}

// Revoke deletes a device with its tokens and ends its running requests.
func (a *Auth) Revoke(deviceID string) error {
	if _, err := a.store.Device(deviceID); errors.Is(err, sql.ErrNoRows) {
		return connect.Errorf(connect.CodeNotFound, "devices/%s not found", deviceID)
	}
	if err := a.store.DeleteDevice(deviceID); err != nil {
		return err
	}
	a.mu.Lock()
	running := a.active[deviceID]
	delete(a.active, deviceID)
	a.mu.Unlock()
	for r := range running {
		r.cancel()
	}
	return nil
}

// clientAddr is the address a request came from; behind a tunnel or proxy
// on the same machine, the forwarded address it names.
func clientAddr(r *http.Request) string {
	for _, h := range []string{"CF-Connecting-IP", "X-Real-IP", "X-Forwarded-For"} {
		if v := r.Header.Get(h); v != "" {
			first, _, _ := strings.Cut(v, ",")
			return strings.TrimSpace(first)
		}
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

var rpcErrors = connecthttp.NewErrorWriter()

// writeError answers an RPC in its protocol's error format, so a streaming
// call ends with an end-stream message a client reads as such, and anything
// else with a plain status.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	if rpcErrors.IsSupported(r) {
		rpcErrors.Write(w, r, err)
		return
	}
	status := http.StatusInternalServerError
	if connect.CodeOf(err) == connect.CodeUnauthenticated {
		status = http.StatusUnauthorized
	}
	http.Error(w, err.Error(), status)
}

// SessionCookie keeps a token in the browser; an empty token clears it.
func SessionCookie(token string, secure bool) string {
	c := &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(tokenTTL.Seconds()),
	}
	if token == "" {
		c.MaxAge = -1
	}
	return c.String()
}

func deviceProto(d store.Device) *hubv1.Device {
	return &hubv1.Device{
		Name:         "devices/" + d.ID,
		Title:        d.Title,
		Kind:         hubv1.DeviceKind(d.Kind),
		CreateTime:   timestamppb.New(d.Created),
		LastSeenTime: timestamppb.New(d.LastSeen),
	}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

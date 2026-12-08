//go:build !js

package client

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// ticketHeader carries the ticket the hub renews the one sent with.
const ticketHeader = "X-Trizano-Token"

// creds is what pairing leaves, kept in a file only this user can read, as
// the desktop app keeps its device key: where the hub is, the identity key
// it proved, and this device's key, name and ticket.
type creds struct {
	URL    string `json:"url"`
	HubKey []byte `json:"hubKey"`
	// DeviceKey is the device's P-256 key, PKCS#8 DER.
	DeviceKey []byte `json:"deviceKey"`
	// Device is the device's resource name, which signs in again.
	Device string `json:"device"`
	Token  string `json:"token"`
}

// credsPath is this client's own, apart from the desktop app's data.
func credsPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "top.onemolchuan.code.native", "hub.json"), err
}

func (c *creds) save() error {
	path, err := credsPath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// A file made by CreateTemp is 0600; renaming it replaces the old one whole.
	f, err := os.CreateTemp(filepath.Dir(path), ".hub-*.json")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return err
	}
	return os.Rename(f.Name(), path)
}

// Saved returns the hub this device is paired with, or nil before it paired.
func Saved() *Hub {
	path, err := credsPath()
	if err != nil {
		panic(err)
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	c := new(creds)
	if err == nil {
		err = json.Unmarshal(data, c)
	}
	if err != nil {
		panic(fmt.Errorf("读取配对信息 %s：%w", path, err))
	}
	key, err := x509.ParsePKCS8PrivateKey(c.DeviceKey)
	if err != nil {
		panic(fmt.Errorf("读取设备密钥 %s：%w", path, err))
	}
	return c.hub(key.(*ecdsa.PrivateKey), false)
}

func (c *creds) hub(key *ecdsa.PrivateKey, proven bool) *Hub {
	return &Hub{BaseURL: c.URL, HTTP: &http.Client{Transport: &signer{creds: c, key: key, proven: proven}}}
}

// signer signs requests in as this device. Before the first one goes, the
// hub proves with Hello that it holds the key pinned at pairing, and the
// device signs in again with its key if the hub no longer takes the ticket.
// Every request carries the ticket; one the hub renews replaces it, and the
// response that brought it goes on without it.
type signer struct {
	mu     sync.Mutex
	creds  *creds
	key    *ecdsa.PrivateKey
	proven bool
}

func (s *signer) RoundTrip(req *http.Request) (*http.Response, error) {
	token, err := s.ticket(req.Context())
	if err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if renewed := res.Header.Get(ticketHeader); renewed != "" {
		res.Header.Del(ticketHeader)
		if err := s.keep(renewed); err != nil {
			res.Body.Close()
			return nil, err
		}
	}
	return res, nil
}

// ticket returns the ticket to send, proving the hub first if it has not.
func (s *signer) ticket(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proven {
		return s.creds.Token, nil
	}
	auth := authAt(s.creds.URL)
	if _, err := hello(ctx, auth, s.creds.HubKey); err != nil {
		return "", err
	}
	meCtx, call := connect.NewClientContext(ctx)
	call.RequestHeader().Set("Authorization", "Bearer "+s.creds.Token)
	_, err := auth.Me(meCtx, &hubv1.MeRequest{})
	if connect.CodeOf(err) == connect.CodeUnauthenticated {
		// The ticket expired, or was logged out.
		if s.creds.Token, err = login(ctx, auth, s.key, s.creds.Device); err == nil {
			err = s.creds.save()
		}
	}
	if err != nil {
		return "", err
	}
	s.proven = true
	return s.creds.Token, nil
}

func (s *signer) keep(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creds.Token = token
	return s.creds.save()
}

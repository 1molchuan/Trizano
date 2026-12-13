//go:build !js

package client_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/1molchuan/trizano/native/client"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	"github.com/1molchuan/trizano/server/hub"
)

// startHub serves a real hub with no node of its own, in a home of the
// test's, and returns its address and the owner's DeviceService.
func startHub(t *testing.T) (string, hubv1connect.DeviceServiceClient) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	ctx, cancel := context.WithCancel(context.Background())
	h, err := hub.New(ctx, hub.Config{DataDir: t.TempDir(), NoLocalNode: true})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h.Handler())
	admin := httptest.NewServer(h.AdminHandler())
	t.Cleanup(func() {
		cancel()
		admin.Close()
		srv.Close()
		h.Close()
	})
	return srv.URL, hubv1connect.NewDeviceServiceClient(connect.NewClient(connecthttp.NewTransport(admin.Client(), admin.URL)))
}

// pair pairs with the hub at url, approving as its owner once the code shows.
func pair(t *testing.T, url string, admin hubv1connect.DeviceServiceClient) *client.Hub {
	h, err := client.Pair(t.Context(), client.DefaultVault(), url, "Trizano Native test", func(code string) {
		if _, err := admin.DecidePairing(t.Context(), &hubv1.DecidePairingRequest{Pairing: code, Approve: true}); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func me(t *testing.T, h *client.Hub) *hubv1.Device {
	t.Helper()
	res, err := hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(h.HTTP, h.BaseURL))).Me(t.Context(), &hubv1.MeRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return res.Device
}

// TestPairAndSignIn pairs as the Android app does, and signs in again with
// what pairing saved, as the next start does.
func TestPairAndSignIn(t *testing.T) {
	url, admin := startHub(t)
	device := me(t, pair(t, url, admin))
	if again := me(t, client.Saved()); again.Name != device.Name {
		t.Errorf("signed in as %s after pairing as %s", again.Name, device.Name)
	}
}

// keyedVault is a vault whose device key comes from outside, as the desktop
// app's does from its device_key.pem.
type keyedVault struct {
	*client.FileVault
	key *ecdsa.PrivateKey
}

func (v keyedVault) PublicKeySPKIDER() []byte {
	der, _ := x509.MarshalPKIXPublicKey(&v.key.PublicKey)
	return der
}

func (v keyedVault) SignASN1DER(message []byte) ([]byte, error) {
	digest := sha256.Sum256(message)
	return ecdsa.SignASN1(rand.Reader, v.key, digest[:])
}

// TestPairWithGivenKey pairs under a title with a key the vault was given,
// and signs in again with that key once the ticket is no good.
func TestPairWithGivenKey(t *testing.T) {
	url, admin := startHub(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	file, err := client.OpenFileVault(filepath.Join(t.TempDir(), "hub.json"))
	if err != nil {
		t.Fatal(err)
	}
	v := keyedVault{file, key}
	h, err := client.Pair(t.Context(), v, url, "Trizano 桌面端", func(code string) {
		if _, err := admin.DecidePairing(t.Context(), &hubv1.DecidePairingRequest{Pairing: code, Approve: true}); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if device := me(t, h); device.Title != "Trizano 桌面端" {
		t.Fatalf("paired as %q", device.Title)
	}
	if err := v.SetTicket("tt1.expired"); err != nil {
		t.Fatal(err)
	}
	again, err := client.Open(v)
	if err != nil {
		t.Fatal(err)
	}
	if device := me(t, again); device.Title != "Trizano 桌面端" {
		t.Fatalf("signed in again as %q", device.Title)
	}
	if ticket, _, _ := v.Ticket(); ticket == "tt1.expired" {
		t.Fatal("the new ticket was not kept")
	}
}

// TestServeWebProxies has the page's calls reach the hub signed in, and its
// files served from the directory.
func TestServeWebProxies(t *testing.T) {
	url, admin := startHub(t)
	pair(t, url, admin)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>trizano</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler, err := client.WebHandler(client.Saved(), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	me(t, &client.Hub{BaseURL: web.URL, HTTP: web.Client()})
	res, err := web.Client().Get(web.URL + "/index.html")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if body, err := io.ReadAll(res.Body); err != nil || string(body) != "<p>trizano</p>" {
		t.Errorf("index.html: %q %v", body, err)
	}
	// A name pointed at this machine by another site is refused.
	req, _ := http.NewRequest("GET", web.URL+"/index.html", nil)
	req.Host = "rebound.example"
	refused, err := web.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	refused.Body.Close()
	if refused.StatusCode != http.StatusForbidden {
		t.Errorf("a foreign host got %d", refused.StatusCode)
	}
}

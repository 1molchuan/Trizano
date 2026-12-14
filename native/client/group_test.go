//go:build !js

package client_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/1molchuan/trizano/native/client"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// identity is the key an entry proves itself with in Hello.
type identity struct {
	key  *ecdsa.PrivateKey
	spki []byte
}

func newIdentity(t *testing.T) identity {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return identity{key, spki}
}

func (i identity) b64() string { return base64.StdEncoding.EncodeToString(i.spki) }

// hello answers Hello as an entry holding the key, after delay.
func (i identity) hello(delay time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		req := new(hubv1.HelloRequest)
		if err := protojson.Unmarshal(raw, req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ts := time.Now().UnixMilli()
		digest := sha256.Sum256(fmt.Appendf(nil, "trizano-hello-v1\n%s\n%s", base64.RawURLEncoding.EncodeToString(req.Nonce), strconv.FormatInt(ts, 10)))
		sig, err := ecdsa.SignASN1(rand.Reader, i.key, digest[:])
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out, _ := protojson.Marshal(&hubv1.HelloResponse{PublicKey: i.spki, Timestamp: ts, Signature: sig})
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}
}

// entry is a fake entry: it proves itself as id() says, takes Me from any
// ticket, and answers the paths the tests call, tagged with tag.
type entry struct {
	*httptest.Server
	// me counts the Me calls that carried a ticket.
	me atomic.Int32
	// down makes /echo answer as a tunnel with nothing behind it.
	down atomic.Bool
	// echoes counts the calls of /echo.
	echoes atomic.Int32
	// firstChunk is closed once /upload has read something.
	firstChunk chan struct{}
	once       sync.Once
}

func newEntry(t *testing.T, tag string, id func() identity, helloDelay time.Duration) *entry {
	e := &entry{firstChunk: make(chan struct{})}
	e.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/trizano.hub.v1.AuthService/Hello":
			id().hello(helloDelay)(w, r)
		case "/trizano.hub.v1.AuthService/Me":
			if r.Header.Get("Authorization") != "" {
				e.me.Add(1)
			}
			w.Header().Set("Content-Type", "application/proto")
		case "/probe":
			fmt.Fprintf(w, "%s|%s", tag, r.Header.Get("Authorization"))
		case "/renew":
			w.Header().Set("X-Trizano-Token", "tt1.renewed")
		case "/echo":
			raw, _ := io.ReadAll(r.Body)
			e.echoes.Add(1)
			if e.down.Load() {
				w.Header().Set("Content-Type", "text/plain")
				w.WriteHeader(http.StatusBadGateway)
				w.Write([]byte("upstream down"))
				return
			}
			fmt.Fprintf(w, "%s|%s", tag, raw)
		case "/upload":
			h := sha256.New()
			buf := make([]byte, 32<<10)
			var total int64
			for {
				n, err := r.Body.Read(buf)
				if n > 0 {
					e.once.Do(func() { close(e.firstChunk) })
					total += int64(n)
					h.Write(buf[:n])
				}
				if err != nil {
					break
				}
			}
			fmt.Fprintf(w, "%s|%d|%x", tag, total, h.Sum(nil))
		case "/ws":
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer ws.CloseNow()
			typ, msg, err := ws.Read(r.Context())
			if err != nil {
				return
			}
			ws.Write(r.Context(), typ, append([]byte(tag+":"), msg...))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(e.Close)
	return e
}

func fixed(i identity) func() identity { return func() identity { return i } }

// vaultOf is a vault with the hub at url, and the other entries of its group.
func vaultOf(t *testing.T, url, key, ticket string, others ...*hubv1.Entry) *client.FileVault {
	t.Helper()
	v, err := client.OpenFileVault(filepath.Join(t.TempDir(), "hub.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SavePairing(url, key, ticket, "devices/d1"); err != nil {
		t.Fatal(err)
	}
	if len(others) > 0 {
		if err := v.SetEntries(others); err != nil {
			t.Fatal(err)
		}
	}
	return v
}

func open(t *testing.T, v client.Vault) *client.Hub {
	t.Helper()
	h, err := client.Open(v)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// get reads path of the hub through its client.
func get(t *testing.T, h *client.Hub, path string) (int, string, http.Header) {
	t.Helper()
	res, err := h.HTTP.(*http.Client).Get(h.BaseURL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res.Header
}

func post(t *testing.T, h *client.Hub, path string, body io.Reader, length int64) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, h.BaseURL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if length >= 0 {
		req.ContentLength = length
	}
	res, err := h.HTTP.(*http.Client).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(out)
}

// group reads what the vault holds of the group and the ticket.
func group(t *testing.T, v *client.FileVault) (key string, others []*hubv1.Entry, current int, ticket string) {
	t.Helper()
	_, key, others, current, _, err := v.Group()
	if err != nil {
		t.Fatal(err)
	}
	ticket, _, err = v.Ticket()
	if err != nil {
		t.Fatal(err)
	}
	return
}

// TestHelloVerifyAndPin has an entry prove itself before it gets the ticket:
// the first connection pins its key, and an impostor at the pinned address is
// refused without ever seeing the ticket.
func TestHelloVerifyAndPin(t *testing.T) {
	real, impostor := newIdentity(t), newIdentity(t)
	var current atomic.Pointer[identity]
	current.Store(&real)
	e := newEntry(t, "R", func() identity { return *current.Load() }, 0)

	v := vaultOf(t, e.URL, "", "tt1.secret")
	if code, body, _ := get(t, open(t, v), "/probe"); code != http.StatusOK || body != "R|Bearer tt1.secret" {
		t.Fatalf("first request = (%d, %q)", code, body)
	}
	if key, _, _, _ := group(t, v); key != real.b64() {
		t.Fatalf("pinned %q, want the key the entry proved", key)
	}

	// The pin holds for the next start: the address now has another key.
	current.Store(&impostor)
	e.me.Store(0)
	h := open(t, v)
	_, err := h.HTTP.(*http.Client).Get(h.BaseURL + "/probe")
	if err == nil || !strings.Contains(err.Error(), "不是配对时的那一台") {
		t.Fatalf("impostor answered: %v", err)
	}
	if e.me.Load() != 0 {
		t.Fatal("the ticket was sent to an impostor")
	}
}

// TestMultiEntryFailover has the group stay on its current entry, move to the
// next when it goes down and remember that, follow it with a WebSocket, and,
// when the current entry stalls on Hello, race to the next within the delay.
func TestMultiEntryFailover(t *testing.T) {
	idA, idB := newIdentity(t), newIdentity(t)
	a, b := newEntry(t, "A", fixed(idA), 0), newEntry(t, "B", fixed(idB), 0)
	listed := &hubv1.Entry{Name: "entries/e-b", Title: "Entry B", Origin: b.URL, PublicKey: idB.spki}

	v := vaultOf(t, a.URL, idA.b64(), "tt1.tok", listed)
	h := open(t, v)
	if code, body, _ := get(t, h, "/probe"); code != http.StatusOK || body != "A|Bearer tt1.tok" {
		t.Fatalf("first request = (%d, %q)", code, body)
	}

	a.Close()
	if code, body, _ := get(t, h, "/probe"); code != http.StatusOK || body != "B|Bearer tt1.tok" {
		t.Fatalf("failover = (%d, %q)", code, body)
	}
	if _, _, current, _ := group(t, v); current != 1 {
		t.Fatalf("current entry %d, want 1 (B)", current)
	}

	ws, err := h.DialWS(t.Context(), "/ws")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	if err := ws.Write(t.Context(), websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	if _, msg, err := ws.Read(t.Context()); err != nil || string(msg) != "B:ping" {
		t.Fatalf("WebSocket reply (%q, %v), want B:ping", msg, err)
	}

	slow := newEntry(t, "Slow", fixed(idA), 3*time.Second)
	raced := vaultOf(t, slow.URL, idA.b64(), "tt1.race", listed)
	start := time.Now()
	if code, body, _ := get(t, open(t, raced), "/probe"); code != http.StatusOK || body != "B|Bearer tt1.race" {
		t.Fatalf("race = (%d, %q)", code, body)
	}
	if took := time.Since(start); took >= 1500*time.Millisecond {
		t.Fatalf("the race took %v, want under 1.5s", took)
	}
}

// TestTicketRenewalPersisted has the ticket an entry renews kept in the vault
// and out of the response, and sent from then on.
func TestTicketRenewalPersisted(t *testing.T) {
	id := newIdentity(t)
	e := newEntry(t, "R", fixed(id), 0)
	path := filepath.Join(t.TempDir(), "hub.json")
	v, err := client.OpenFileVault(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SavePairing(e.URL, id.b64(), "tt1.initial", "devices/d1"); err != nil {
		t.Fatal(err)
	}
	h := open(t, v)
	if _, _, header := get(t, h, "/renew"); header.Get("X-Trizano-Token") != "" {
		t.Fatal("the renewed ticket reached the caller")
	}
	reloaded, err := client.OpenFileVault(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, ticket := group(t, reloaded); ticket != "tt1.renewed" {
		t.Fatalf("saved ticket %q, want tt1.renewed", ticket)
	}
	if _, body, _ := get(t, h, "/probe"); body != "R|Bearer tt1.renewed" {
		t.Fatalf("next request carried %q", body)
	}
}

// TestRequestBodyStreamingAndReplay has a body over the replay limit stream to
// the one entry, and a small one replay to the next entry when the first is
// a tunnel with nothing behind it.
func TestRequestBodyStreamingAndReplay(t *testing.T) {
	idA, idB := newIdentity(t), newIdentity(t)
	a, b := newEntry(t, "A", fixed(idA), 0), newEntry(t, "B", fixed(idB), 0)
	v := vaultOf(t, a.URL, idA.b64(), "tt1.tok", &hubv1.Entry{Name: "entries/e-b", Origin: b.URL, PublicKey: idB.spki})
	h := open(t, v)

	// The writer waits for the entry to read the first chunk: a client that
	// buffered the whole body first would never get it to.
	large := make([]byte, 5<<20)
	for i := range large {
		large[i] = byte(i*31 + 7)
	}
	pr, pw := io.Pipe()
	written := make(chan error, 1)
	go func() {
		const first = 64 << 10
		if _, err := pw.Write(large[:first]); err != nil {
			written <- err
			return
		}
		select {
		case <-a.firstChunk:
		case <-time.After(5 * time.Second):
			err := errors.New("the entry read nothing before the rest was written")
			pw.CloseWithError(err)
			written <- err
			return
		}
		if _, err := pw.Write(large[first:]); err != nil {
			written <- err
			return
		}
		written <- pw.Close()
	}()
	code, body := post(t, h, "/upload", pr, int64(len(large)))
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("A|%d|%x", len(large), sha256.Sum256(large)); code != http.StatusOK || body != want {
		t.Fatalf("large upload = (%d, %q), want (200, %q)", code, body, want)
	}

	a.down.Store(true)
	if code, body := post(t, h, "/echo", strings.NewReader("small-replay-body"), -1); code != http.StatusOK || body != "B|small-replay-body" {
		t.Fatalf("small failover = (%d, %q)", code, body)
	}
	if a.echoes.Load() != 1 {
		t.Fatalf("the first entry was called %d times, want 1", a.echoes.Load())
	}
}

// TestFilesGoOverConnectionsOfTheirOwn reads a node's files from a hub that
// speaks HTTP/2, as one behind Tailscale Serve: the calls share its one
// connection, and each file comes over an HTTP/1.1 connection of its own,
// so that its megabytes never stand before a call's answer.
func TestFilesGoOverConnectionsOfTheirOwn(t *testing.T) {
	id := newIdentity(t)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/trizano.hub.v1.AuthService/Hello":
			id.hello(0)(w, r)
		case "/trizano.hub.v1.AuthService/Me":
			w.Header().Set("Content-Type", "application/proto")
		default:
			fmt.Fprint(w, r.Proto)
		}
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	// The hub's client trusts what the default transport trusts.
	def := http.DefaultTransport.(*http.Transport)
	was := def.TLSClientConfig
	def.TLSClientConfig = &tls.Config{RootCAs: x509.NewCertPool()}
	def.TLSClientConfig.RootCAs.AddCert(srv.Certificate())
	t.Cleanup(func() { def.TLSClientConfig = was })

	h := open(t, vaultOf(t, srv.URL, id.b64(), "tt1.tok"))
	for path, want := range map[string]string{
		"/trizano.node.v1.FileService/ReadFile":                  "HTTP/2.0",
		"/nodes/n/trizano.node.v1.SessionService/GetSessionView": "HTTP/2.0",
		"/nodes/n/raw?path=a.pdf":                                "HTTP/1.1",
		"/nodes/n/media?path=/a.png":                             "HTTP/1.1",
		"/nodes/n/attachments/a":                                 "HTTP/1.1",
	} {
		if _, proto, _ := get(t, h, path); proto != want {
			t.Errorf("%s went over %s, want %s", path, proto, want)
		}
	}
}

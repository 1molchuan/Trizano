package nodeauth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func genKey(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	spki, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return k, spki
}

func TestNormalizeOrigin(t *testing.T) {
	ok := []struct {
		raw      string
		insecure bool
		want     string
	}{
		{"HTTPS://Hub.Example.COM:443/", false, "https://hub.example.com"},
		{"https://hub.example.com:8443", false, "https://hub.example.com:8443"},
		{"http://LOCALHOST:80/", false, "http://localhost"},
		{"http://localhost:47900", false, "http://localhost:47900"},
		{"http://127.0.0.1:47900", false, "http://127.0.0.1:47900"},
		{"http://[::1]:47900", false, "http://[::1]:47900"},
		{"http://192.168.1.10:80", true, "http://192.168.1.10"},
	}
	for _, tc := range ok {
		got, err := NormalizeOrigin(tc.raw, tc.insecure)
		if err != nil || got != tc.want {
			t.Errorf("NormalizeOrigin(%q, %v) = (%q, %v), want (%q, nil)", tc.raw, tc.insecure, got, err, tc.want)
		}
	}
	for _, bad := range []string{
		"http://192.168.1.10:47900",
		"https://user:pass@hub.example.com",
		"https://hub.example.com/path",
		"https://hub.example.com?q=1",
		"https://hub.example.com#frag",
		"ws://hub.example.com",
	} {
		if got, err := NormalizeOrigin(bad, false); err == nil {
			t.Errorf("NormalizeOrigin(%q) = %q, want error", bad, got)
		}
	}
}

func TestHubBoundSignaturesDifferAcrossHubs(t *testing.T) {
	_, hubA := genKey(t)
	_, hubB := genKey(t)
	nodeKey, nodeSPKI := genKey(t)
	pub, err := ParseP256PublicKey(nodeSPKI)
	if err != nil {
		t.Fatal(err)
	}
	ch := RandomBytes(32)

	enrollSig, err := Sign(nodeKey, EnrollNodeMessage("e1", ch, hubA))
	if err != nil {
		t.Fatal(err)
	}
	if !Verify(pub, EnrollNodeMessage("e1", ch, hubA), enrollSig) {
		t.Fatal("valid enroll signature rejected")
	}
	if Verify(pub, EnrollNodeMessage("e1", ch, hubB), enrollSig) {
		t.Fatal("enroll signature verified against a different hub public key")
	}

	connSig, err := Sign(nodeKey, ConnectNodeMessage("n1", "c1", ch, hubA))
	if err != nil {
		t.Fatal(err)
	}
	if !Verify(pub, ConnectNodeMessage("n1", "c1", ch, hubA), connSig) {
		t.Fatal("valid connect signature rejected")
	}
	if Verify(pub, ConnectNodeMessage("n1", "c1", ch, hubB), connSig) {
		t.Fatal("connect signature verified against a different hub public key")
	}
}

func tcpPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	srvCh := make(chan net.Conn, 1)
	go func() {
		c, _ := ln.Accept()
		srvCh <- c
	}()
	cli, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	srv := <-srvCh
	t.Cleanup(func() {
		_ = cli.Close()
		_ = srv.Close()
	})
	return srv, cli
}

func TestPinnedMutualTLSHandshakeAndMITMRejection(t *testing.T) {
	hubKey, hubSPKI := genKey(t)
	nodeKey, nodeSPKI := genKey(t)
	mitmKey, _ := genKey(t)

	hubCert, err := SelfSignedCert(hubKey, "hub")
	if err != nil {
		t.Fatal(err)
	}
	nodeCert, err := SelfSignedCert(nodeKey, "node")
	if err != nil {
		t.Fatal(err)
	}
	mitmCert, err := SelfSignedCert(mitmKey, "mitm")
	if err != nil {
		t.Fatal(err)
	}

	// Happy path: pinned hub <-> pinned node succeeds over TLS 1.3.
	c1, c2 := tcpPair(t)
	errCh := make(chan error, 1)
	go func() {
		srv := tls.Server(c1, ServerTLSConfig(hubCert, nodeSPKI))
		errCh <- srv.Handshake()
		_ = srv.Close()
	}()
	cli := tls.Client(c2, ClientTLSConfig(nodeCert, hubSPKI))
	if err := cli.Handshake(); err != nil {
		t.Fatalf("client TLS handshake failed: %v", err)
	}
	if cli.ConnectionState().Version != tls.VersionTLS13 {
		t.Fatalf("TLS version = %x, want TLS 1.3", cli.ConnectionState().Version)
	}
	if cli.ConnectionState().NegotiatedProtocol != ALPN {
		t.Fatalf("ALPN = %q, want %q", cli.ConnectionState().NegotiatedProtocol, ALPN)
	}
	_ = cli.Close()
	if err := <-errCh; err != nil {
		t.Fatalf("server TLS handshake failed: %v", err)
	}

	// MITM pretending to be hub (does not hold hubKey) is rejected by node.
	m1, m2 := tcpPair(t)
	go func() {
		srv := tls.Server(m1, ServerTLSConfig(mitmCert, nodeSPKI))
		_ = srv.Handshake()
		_ = srv.Close()
	}()
	cli2 := tls.Client(m2, ClientTLSConfig(nodeCert, hubSPKI))
	if err := cli2.Handshake(); err == nil {
		_ = cli2.Close()
		t.Fatal("client accepted MITM server certificate with wrong public key")
	}
	_ = cli2.Close()

	// MITM pretending to be node (does not hold nodeKey) is rejected by hub.
	n1, n2 := tcpPair(t)
	srvErr := make(chan error, 1)
	go func() {
		srv := tls.Server(n1, ServerTLSConfig(hubCert, nodeSPKI))
		srvErr <- srv.Handshake()
		_ = srv.Close()
	}()
	cli3 := tls.Client(n2, ClientTLSConfig(mitmCert, hubSPKI))
	_ = cli3.Handshake()
	_ = cli3.Close()
	if err := <-srvErr; err == nil {
		t.Fatal("server accepted MITM client certificate with wrong public key")
	}
}

func TestLoadKeyDoesNotAutoCreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.pem")
	if _, _, err := LoadKey(path); !os.IsNotExist(err) {
		t.Fatalf("LoadKey on missing file = %v, want os.ErrNotExist", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("LoadKey unexpectedly created %s", path)
	}
}

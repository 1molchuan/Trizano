package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientAddrTrustedProxy(t *testing.T) {
	// 1. Direct non-loopback peer (e.g. LAN standalone hub): forwarded headers
	// are completely untrusted and must be ignored.
	r := httptest.NewRequest(http.MethodPost, "http://hub/", nil)
	r.RemoteAddr = "192.168.1.50:54321"
	r.Header.Set("CF-Connecting-IP", "1.2.3.4")
	r.Header.Set("X-Real-IP", "5.6.7.8")
	r.Header.Set("X-Forwarded-For", "9.9.9.9")
	if got := clientAddr(r); got != "192.168.1.50" {
		t.Errorf("non-loopback peer spoofed IP: got %q, want 192.168.1.50", got)
	}

	// 2. Loopback peer (behind local Tailscale Serve / Cloudflare Tunnel / reverse proxy):
	// take the rightmost valid IP appended by the local proxy, ignoring spoofed
	// CF-Connecting-IP, X-Real-IP, and client-prepended left XFF entries.
	r2 := httptest.NewRequest(http.MethodPost, "http://hub/", nil)
	r2.RemoteAddr = "127.0.0.1:43210"
	r2.Header.Set("CF-Connecting-IP", "9.9.9.9")
	r2.Header.Set("X-Real-IP", "8.8.8.8")
	r2.Header.Add("X-Forwarded-For", "1.1.1.1, 203.0.113.5")
	if got := clientAddr(r2); got != "203.0.113.5" {
		t.Errorf("loopback proxy XFF rightmost: got %q, want 203.0.113.5", got)
	}

	// 3. Multiple X-Forwarded-For headers: proxy appends to the last header.
	r3 := httptest.NewRequest(http.MethodPost, "http://hub/", nil)
	r3.RemoteAddr = "[::1]:43210"
	r3.Header.Add("X-Forwarded-For", "1.1.1.1")
	r3.Header.Add("X-Forwarded-For", "198.51.100.42")
	if got := clientAddr(r3); got != "198.51.100.42" {
		t.Errorf("multi-header XFF: got %q, want 198.51.100.42", got)
	}

	// 4. Loopback peer without XFF (local process or spoofed CF-Connecting-IP alone):
	// ignore CF-Connecting-IP and fall back to loopback peer IP.
	r4 := httptest.NewRequest(http.MethodPost, "http://hub/", nil)
	r4.RemoteAddr = "127.0.0.1:43210"
	r4.Header.Set("CF-Connecting-IP", "9.9.9.9")
	if got := clientAddr(r4); got != "127.0.0.1" {
		t.Errorf("loopback without XFF: got %q, want 127.0.0.1", got)
	}
}

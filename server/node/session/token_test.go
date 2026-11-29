package session

import "testing"

func TestTokenIssuer(t *testing.T) {
	issuer := NewTokenIssuer()
	tok := issuer.Issue("sessions/abc123", 1)
	claims, ok := issuer.Verify(tok)
	if !ok {
		t.Fatalf("Verify failed for valid token %q", tok)
	}
	if claims.Session != "sessions/abc123" || claims.HopCount != 1 {
		t.Fatalf("claims = %+v", claims)
	}
	// Tampering with signature or payload must fail.
	if _, ok := issuer.Verify(tok + "x"); ok {
		t.Fatalf("tampered token accepted")
	}
	if _, ok := NewTokenIssuer().Verify(tok); ok {
		t.Fatalf("token accepted by different issuer")
	}
	if _, ok := issuer.Verify(""); ok {
		t.Fatalf("empty token accepted")
	}
}

package session

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

// TokenIssuer mints and verifies per-session HMAC-bound tokens injected into
// agent subprocesses so delegated CLI calls cannot spoof their caller session
// or cross-node hop count.
type TokenIssuer struct {
	secret []byte
}

func NewTokenIssuer() *TokenIssuer {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		panic(err)
	}
	return &TokenIssuer{secret: secret}
}

// CallerClaims is the verified identity of a session-initiated orchestration call.
type CallerClaims struct {
	Session  string
	HopCount int
}

// Issue returns a signed token bound to sessionName and hopCount.
func (t *TokenIssuer) Issue(sessionName string, hopCount int) string {
	payload := fmt.Sprintf("%s|%d", sessionName, hopCount)
	enc := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := t.sign(enc)
	return "mc_" + enc + "." + mac
}

// Verify parses and validates token in constant time.
func (t *TokenIssuer) Verify(token string) (CallerClaims, bool) {
	raw, ok := strings.CutPrefix(strings.TrimSpace(token), "mc_")
	if !ok {
		return CallerClaims{}, false
	}
	enc, sig, ok := strings.Cut(raw, ".")
	if !ok || enc == "" || sig == "" {
		return CallerClaims{}, false
	}
	want := t.sign(enc)
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return CallerClaims{}, false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return CallerClaims{}, false
	}
	sess, hopStr, ok := strings.Cut(string(decoded), "|")
	if !ok || sess == "" {
		return CallerClaims{}, false
	}
	hop, err := strconv.Atoi(hopStr)
	if err != nil || hop < 0 {
		return CallerClaims{}, false
	}
	return CallerClaims{Session: sess, HopCount: hop}, true
}

func (t *TokenIssuer) sign(enc string) string {
	h := hmac.New(sha256.New, t.secret)
	h.Write([]byte(enc))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

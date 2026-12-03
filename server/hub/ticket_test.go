package hub

import (
	"crypto/ecdsa"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/hub/auth"
	"github.com/1molchuan/1molchuan-code/server/internal/roster"
)

// TestTicketCheck has requests bring tickets to the entry
// (decentralization-spec S10.3): one another entry on the roster issued
// passes, and one with a wrong signature, from an entry off the roster, of a
// removed device, expired or logged out here is Unauthenticated.
func TestTicketCheck(t *testing.T) {
	h, url := ticketHub(t, "phone", "tablet")
	vpsKey, vpsSPKI := newTestKey(t)
	if err := h.roster.Admit(&rosterv1.Member{Role: rosterv1.Role_ROLE_ENTRY, Id: "vps", PublicKey: vpsSPKI}); err != nil {
		t.Fatal(err)
	}
	strangerKey, _ := newTestKey(t)
	now := time.Now()

	if res := call(t, url, hubv1connect.DeviceServiceListDevicesProcedure, issueTicket(t, vpsKey, "phone", now), false); res.StatusCode != http.StatusOK {
		t.Errorf("ticket of another entry: %d", res.StatusCode)
	}

	body, _, _ := strings.Cut(strings.TrimPrefix(issueTicket(t, h.auth.Key(), "phone", now), roster.TicketPrefix), ".")
	_, otherSig, _ := strings.Cut(strings.TrimPrefix(issueTicket(t, h.auth.Key(), "tablet", now), roster.TicketPrefix), ".")
	tablet := issueTicket(t, h.auth.Key(), "tablet", now)
	if err := h.roster.Remove(rosterv1.Role_ROLE_DEVICE, "tablet"); err != nil {
		t.Fatal(err)
	}
	loggedOut := issueTicket(t, h.auth.Key(), "phone", now)
	if res := call(t, url, hubv1connect.AuthServiceLogoutProcedure, loggedOut, false); res.StatusCode != http.StatusOK {
		t.Fatalf("logout: %d", res.StatusCode)
	}
	for name, ticket := range map[string]string{
		"wrong signature":       roster.TicketPrefix + body + "." + otherSig,
		"issuer off the roster": issueTicket(t, strangerKey, "phone", now),
		"removed device":        tablet,
		"expired":               issueTicket(t, h.auth.Key(), "phone", now.Add(-roster.TicketTTL)),
		"logged out":            loggedOut,
	} {
		if res := call(t, url, hubv1connect.DeviceServiceListDevicesProcedure, ticket, false); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
}

// ticketHub serves an entry without a local node whose roster lists the
// devices, and returns it with its URL.
func ticketHub(t *testing.T, devices ...string) (*Hub, string) {
	t.Helper()
	h := rosterHub(t, Config{DataDir: t.TempDir(), NoLocalNode: true})
	for _, id := range devices {
		_, spki := newTestKey(t)
		if err := h.roster.Admit(&rosterv1.Member{Role: rosterv1.Role_ROLE_DEVICE, Id: id, PublicKey: spki}); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(h.Handler())
	t.Cleanup(srv.Close)
	return h, srv.URL
}

func issueTicket(t *testing.T, key *ecdsa.PrivateKey, device string, now time.Time) string {
	t.Helper()
	ticket, _, err := roster.IssueTicket(key, device, now)
	if err != nil {
		t.Fatal(err)
	}
	return ticket
}

// call makes a bare Connect JSON call of procedure with token, as a bearer
// token or in the session cookie, and returns the response.
func call(t *testing.T, url, procedure, token string, cookie bool) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url+procedure, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie {
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return res
}

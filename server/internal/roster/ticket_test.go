package roster

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	rosterv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/roster/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/nodeauth"
)

func issue(t *testing.T, k testKey, device string) (string, *rosterv1.Ticket) {
	t.Helper()
	s, tk, err := IssueTicket(k.priv, device, t0)
	if err != nil {
		t.Fatal(err)
	}
	return s, tk
}

func parse(t *testing.T, s string) *rosterv1.Ticket {
	t.Helper()
	tk, err := ParseTicket(s)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestTicketRoundTrip(t *testing.T) {
	x := newKey(t)
	f := newFixture(t, entry("vps", x), device("d1", newKey(t)))
	s, issued := issue(t, x, "d1")
	if !strings.HasPrefix(s, "mt1.") || strings.Contains(s, "=") || strings.Count(s, ".") != 2 {
		t.Fatalf("ticket string %q", s)
	}
	tk := parse(t, s)
	if !proto.Equal(tk, issued) || tk.Device != "d1" || string(tk.Issuer) != string(x.spki) || len(tk.Id) != 16 ||
		!tk.IssueTime.AsTime().Equal(t0) || !tk.ExpireTime.AsTime().Equal(t0.Add(30*24*time.Hour)) {
		t.Fatalf("parsed %v", tk)
	}
	if err := f.r.CheckTicket(tk, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// Any entry's ticket is good at every entry, the root included.
	if err := f.r.CheckTicket(parse(t, must(issue(t, f.root, "d1"))), t0); err != nil {
		t.Fatal(err)
	}
	if _, other := issue(t, x, "d1"); string(other.Id) == string(tk.Id) {
		t.Fatal("ticket ids repeat")
	}
}

func must(s string, _ *rosterv1.Ticket) string { return s }

// ticketString encodes body and sig the way IssueTicket does.
func ticketString(body, sig []byte) string {
	return "mt1." + base64.RawURLEncoding.EncodeToString(body) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestTicketRejectsBadSignature(t *testing.T) {
	x, other := newKey(t), newKey(t)
	s, tk := issue(t, x, "d1")
	parts := strings.Split(s, ".")
	body, err := proto.Marshal(tk)
	if err != nil {
		t.Fatal(err)
	}
	tampered := proto.Clone(tk).(*rosterv1.Ticket)
	tampered.ExpireTime = timestamppb.New(t0.Add(365 * 24 * time.Hour))
	tamperedBody, err := proto.Marshal(tampered)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(k testKey, input string) []byte {
		sig, err := nodeauth.Sign(k.priv, input)
		if err != nil {
			t.Fatal(err)
		}
		return sig
	}
	for name, s := range map[string]string{
		"tampered body":    "mt1." + base64.RawURLEncoding.EncodeToString(tamperedBody) + "." + parts[2],
		"other key":        ticketString(body, sign(other, "molchuan-ticket-v1\n"+string(body))),
		"roster context":   ticketString(body, sign(x, "molchuan-roster-v1\n"+string(body))),
		"no context":       ticketString(body, sign(x, string(body))),
		"no signature":     "mt1." + parts[1] + ".",
		"wrong prefix":     "mt2." + parts[1] + "." + parts[2],
		"legacy token":     parts[1],
		"no separator":     "mt1." + parts[1] + parts[2],
		"padded base64":    "mt1." + parts[1] + "=." + parts[2],
		"extra part":       s + ".x",
		"body not a proto": ticketString([]byte("\xff\xff"), sign(x, "molchuan-ticket-v1\n\xff\xff")),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseTicket(s)
			wantCode(t, err, connect.CodeUnauthenticated)
		})
	}
}

func TestTicketIssuerNotInRoster(t *testing.T) {
	x, stranger, d1 := newKey(t), newKey(t), newKey(t)
	f := newFixture(t, device("d1", d1))
	f.admit(f.root, entry("vps", x))
	wantCode(t, f.r.CheckTicket(parse(t, must(issue(t, stranger, "d1"))), t0), connect.CodeUnauthenticated)
	// A device is no entry, whatever it signs.
	wantCode(t, f.r.CheckTicket(parse(t, must(issue(t, d1, "d1"))), t0), connect.CodeUnauthenticated)

	fromX := parse(t, must(issue(t, x, "d1")))
	if err := f.r.CheckTicket(fromX, t0); err != nil {
		t.Fatal(err)
	}
	f.removeMembers(f.root, f.find(roleEntry, x))
	wantCode(t, f.r.CheckTicket(fromX, t0), connect.CodeUnauthenticated)
}

func TestTicketDeviceRemoved(t *testing.T) {
	d1 := newKey(t)
	f := newFixture(t, device("d1", d1))
	tk := parse(t, must(issue(t, f.root, "d1")))
	if err := f.r.CheckTicket(tk, t0); err != nil {
		t.Fatal(err)
	}
	f.removeMembers(f.root, f.find(roleDevice, d1))
	wantCode(t, f.r.CheckTicket(tk, t0), connect.CodeUnauthenticated)
	wantCode(t, f.r.CheckTicket(parse(t, must(issue(t, f.root, "nobody"))), t0), connect.CodeUnauthenticated)
}

func TestTicketExpired(t *testing.T) {
	f := newFixture(t, device("d1", newKey(t)))
	tk := parse(t, must(issue(t, f.root, "d1")))
	expiry := t0.Add(TicketTTL)
	if err := f.r.CheckTicket(tk, expiry.Add(-time.Nanosecond)); err != nil {
		t.Fatal(err)
	}
	wantCode(t, f.r.CheckTicket(tk, expiry), connect.CodeUnauthenticated)
	wantCode(t, f.r.CheckTicket(tk, expiry.Add(time.Hour)), connect.CodeUnauthenticated)
}

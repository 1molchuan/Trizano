package acp

import (
	"encoding/base64"
	"math"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestParseAntigravityUsage(t *testing.T) {
	const sample = `{"status":"SUCCESS","response":"...","command":{"name":"usage","data":{"description":"...","groups":[
 {"name":"Gemini Models","description":"Models within this group: ...","buckets":[
   {"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.458,"reset_time":"2026-12-08T06:05:29Z"},
   {"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":0.917,"reset_time":"2026-12-05T07:46:34Z"}]},
 {"name":"Claude and GPT models","buckets":[
   {"id":"3p-weekly","window":"weekly","remaining_fraction":0.97,"reset_time":"2026-12-08T13:52:21Z"},
   {"id":"3p-5h","window":"5h","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}]},
 {"name":"Exhausted models","buckets":[
   {"id":"x-weekly","window":"weekly","remaining_fraction":0,"reset_time":"2026-12-08T13:52:21Z"},
   {"id":"x-5h","window":"5h","disabled":true,"remaining_fraction":0.069}]}]}}}`

	now := time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC)
	got, err := parseAntigravityUsage([]byte(sample), now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Agent != "antigravity" || got.Status != nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK ||
		got.AccountKey != "" || got.AccountLabel != "" || got.Plan != "" ||
		!got.UpdateTime.AsTime().Equal(now) {
		t.Fatalf("unexpected header: %+v", got)
	}

	want := []struct {
		id    string
		name  string
		mins  int32
		used  float64
		reset string // empty means nil
	}{
		{"gemini-weekly", "Gemini Models", 10080, 54.2, "2026-12-08T06:05:29Z"},
		{"gemini-5h", "Gemini Models", 300, 8.3, "2026-12-05T07:46:34Z"},
		{"3p-weekly", "Claude and GPT models", 10080, 3.0, "2026-12-08T13:52:21Z"},
		{"3p-5h", "Claude and GPT models", 300, 0.0, ""},
		{"x-weekly", "Exhausted models", 10080, 100.0, "2026-12-08T13:52:21Z"},
	}
	if len(got.Windows) != len(want) {
		t.Fatalf("got %d windows, want %d", len(got.Windows), len(want))
	}
	for i, w := range want {
		gw := got.Windows[i]
		if gw.Id != w.id || gw.Name != w.name || gw.WindowMinutes != w.mins || math.Abs(gw.UsedPercent-w.used) > 1e-9 {
			t.Errorf("window[%d] = %+v, want %+v", i, gw, w)
		}
		if w.reset == "" {
			if gw.ResetTime != nil {
				t.Errorf("window[%d].ResetTime = %v, want nil", i, gw.ResetTime.AsTime())
			}
			continue
		}
		wantTime, _ := time.Parse(time.RFC3339, w.reset)
		if gw.ResetTime == nil || !gw.ResetTime.AsTime().Equal(wantTime) {
			t.Errorf("window[%d].ResetTime = %v, want %v", i, gw.ResetTime, wantTime)
		}
	}
}

func TestParseAntigravityEmail(t *testing.T) {
	plainJSON := `{"auth_method":"oauth","id_token_email":"alice@example.com","token":{"access_token":"tok"}}`
	jwtHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256"}`))
	jwtPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"123","email":"bob@example.com"}`))
	jwtOnlyJSON := `{"auth_method":"oauth","id_token":"` + jwtHeader + `.` + jwtPayload + `.sig","token":{"access_token":"tok"}}`

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "plain JSON with id_token_email",
			raw:  plainJSON,
			want: "alice@example.com",
		},
		{
			name: "go-keyring-base64 prefixed JSON",
			raw:  "go-keyring-base64:" + base64.StdEncoding.EncodeToString([]byte(plainJSON)),
			want: "alice@example.com",
		},
		{
			name: "JWT id_token only",
			raw:  jwtOnlyJSON,
			want: "bob@example.com",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseAntigravityEmail([]byte(tc.raw)); got != tc.want {
				t.Fatalf("parseAntigravityEmail() = %q, want %q", got, tc.want)
			}
		})
	}
}

// The cases are those of web/src/lib/rateLimits.test.ts, one test each.
package limits

import (
	"reflect"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var now = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

const (
	minute = time.Minute
	hour   = time.Hour
	day    = 24 * time.Hour
)

func at(d time.Duration) *timestamppb.Timestamp { return timestamppb.New(now.Add(d)) }

// w makes a window of 300 minutes, id "w", as the web's tests do, unless
// the options say otherwise.
func w(used float64, opts ...func(*nodev1.RateLimitWindow)) *nodev1.RateLimitWindow {
	r := &nodev1.RateLimitWindow{Id: "w", WindowMinutes: 300, UsedPercent: used}
	for _, o := range opts {
		o(r)
	}
	return r
}

func id(v string) func(*nodev1.RateLimitWindow) { return func(r *nodev1.RateLimitWindow) { r.Id = v } }
func name(v string) func(*nodev1.RateLimitWindow) {
	return func(r *nodev1.RateLimitWindow) { r.Name = v }
}
func minutes(v int32) func(*nodev1.RateLimitWindow) {
	return func(r *nodev1.RateLimitWindow) { r.WindowMinutes = v }
}
func reset(v *timestamppb.Timestamp) func(*nodev1.RateLimitWindow) {
	return func(r *nodev1.RateLimitWindow) { r.ResetTime = v }
}

// lim makes an agent's limits told five minutes ago and fine, unless the
// edit says otherwise.
func lim(agent string, edit func(*nodev1.AgentRateLimits)) *nodev1.AgentRateLimits {
	l := &nodev1.AgentRateLimits{Agent: agent, Status: nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK, UpdateTime: at(-5 * minute)}
	edit(l)
	return l
}

func node(id, title string, entries ...*nodev1.AgentRateLimits) Node {
	n := Node{ID: id, Title: title, Limits: map[string]*nodev1.AgentRateLimits{}}
	for _, e := range entries {
		n.Limits[e.Agent] = e
	}
	return n
}

func TestMergeDeduplicatesByAccountKeepingLatestAndDropsStale(t *testing.T) {
	nodes := []Node{
		node("mac", "MacBook",
			lim("claude", func(l *nodev1.AgentRateLimits) {
				l.AccountKey, l.AccountLabel, l.UpdateTime, l.Windows = "me@example.com", "me@example.com", at(-2*hour), []*nodev1.RateLimitWindow{w(30)}
			}),
			lim("codex", func(l *nodev1.AgentRateLimits) {
				l.AccountLabel, l.UpdateTime, l.Windows = "pro", at(-10*minute), []*nodev1.RateLimitWindow{w(20)}
			})),
		node("vps", "VPS",
			lim("claude", func(l *nodev1.AgentRateLimits) {
				l.AccountKey, l.AccountLabel, l.UpdateTime, l.Windows = "me@example.com", "me@example.com", at(-10*minute), []*nodev1.RateLimitWindow{w(55)}
			}),
			lim("codex", func(l *nodev1.AgentRateLimits) {
				l.AccountLabel, l.UpdateTime, l.Windows = "pro", at(-5*minute), []*nodev1.RateLimitWindow{w(40)}
			})),
		node("old", "OldBox",
			lim("claude", func(l *nodev1.AgentRateLimits) {
				l.AccountKey, l.AccountLabel, l.UpdateTime, l.Windows = "stale@example.com", "stale@example.com", at(-73*hour), []*nodev1.RateLimitWindow{w(90)}
			})),
	}
	type row struct {
		Agent, Node string
		Used        float64
	}
	var got []row
	for _, a := range Merge(nodes, now) {
		got = append(got, row{a.Limits.Agent, a.NodeID, a.Limits.Windows[0].UsedPercent})
	}
	want := []row{{"claude", "vps", 55}, {"codex", "mac", 20}, {"codex", "vps", 40}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMergeDropsBilledAndWindowlessAndKeepsErrorsWithHistory(t *testing.T) {
	nodes := []Node{
		node("n1", "N1",
			lim("claude", func(l *nodev1.AgentRateLimits) {
				l.AccountKey, l.Status, l.Windows = "api@x", nodev1.RateLimitStatus_RATE_LIMIT_STATUS_USAGE_BILLED, []*nodev1.RateLimitWindow{w(10)}
			}),
			lim("codex", func(l *nodev1.AgentRateLimits) { l.AccountKey = "empty@x" }),
			lim("antigravity", func(l *nodev1.AgentRateLimits) {
				l.AccountKey, l.Status, l.Error = "err-empty@x", nodev1.RateLimitStatus_RATE_LIMIT_STATUS_ERROR, "not logged in"
			})),
		node("n2", "N2",
			lim("claude", func(l *nodev1.AgentRateLimits) {
				l.AccountKey, l.Status, l.Error, l.Windows = "err-hist@x", nodev1.RateLimitStatus_RATE_LIMIT_STATUS_ERROR, "timeout", []*nodev1.RateLimitWindow{w(65)}
			}),
			lim("codex", func(l *nodev1.AgentRateLimits) { l.AccountKey, l.Windows = "ok@x", []*nodev1.RateLimitWindow{w(25)} })),
	}
	type row struct {
		Agent, Key string
		Status     nodev1.RateLimitStatus
	}
	var got []row
	for _, a := range Merge(nodes, now) {
		got = append(got, row{a.Limits.Agent, a.Limits.AccountKey, a.Limits.Status})
	}
	want := []row{
		{"claude", "err-hist@x", nodev1.RateLimitStatus_RATE_LIMIT_STATUS_ERROR},
		{"codex", "ok@x", nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// groups is what a test compares of a ring's groups: name, deciding window
// and its usage.
func groups(r *Ring) [][3]any {
	var out [][3]any
	for _, g := range r.Groups {
		out = append(out, [3]any{g.Name, g.Window.Id, g.Window.UsedPercent})
	}
	return out
}

func TestRingOfGroupsAntigravityModelsAndFlagsPartialExhaustion(t *testing.T) {
	r := RingOf([]*nodev1.RateLimitWindow{
		w(40.7, id("gemini-weekly"), name("Gemini Models"), minutes(10080)),
		w(2.8, id("gemini-5h"), name("Gemini Models"), minutes(300)),
		w(100, id("claude-weekly"), name("Claude and GPT models"), minutes(10080)),
	})
	want := [][3]any{{"Gemini Models", "gemini-weekly", 40.7}, {"Claude and GPT models", "claude-weekly", 100.0}}
	if !reflect.DeepEqual(groups(r), want) || r.UsedPercent != 40.7 || r.AllExhausted || !r.PartialExhausted {
		t.Fatalf("%v %+v", groups(r), r)
	}
}

func TestRingOfKeepsClaudeSharedAndModelGroupsAndIgnoresZeroMinuteSpend(t *testing.T) {
	r := RingOf([]*nodev1.RateLimitWindow{
		w(30, id("five_hour"), minutes(300)),
		w(20, id("seven_day"), minutes(10080)),
		w(100, id("seven_day_fable"), name("Fable"), minutes(10080)),
		w(100, id("monthly_spend"), name("每月额外用量"), minutes(0)),
	})
	want := [][3]any{{"", "five_hour", 30.0}, {"Fable", "seven_day_fable", 100.0}}
	if !reflect.DeepEqual(groups(r), want) || r.UsedPercent != 30 || r.AllExhausted || !r.PartialExhausted {
		t.Fatalf("%v %+v", groups(r), r)
	}
}

func TestRingOfPropagatesSharedExhaustionToNamedGroups(t *testing.T) {
	r := RingOf([]*nodev1.RateLimitWindow{
		w(96, id("five_hour"), minutes(300)),
		w(50, id("seven_day_fable"), name("Fable"), minutes(10080)),
	})
	want := [][3]any{{"", "five_hour", 96.0}, {"Fable", "five_hour", 96.0}}
	if !reflect.DeepEqual(groups(r), want) || r.UsedPercent != 96 || !r.AllExhausted || r.PartialExhausted {
		t.Fatalf("%v %+v", groups(r), r)
	}
}

func TestRingOfReducesCodexWindowsToOneSharedGroup(t *testing.T) {
	r := RingOf([]*nodev1.RateLimitWindow{
		w(10, id("primary"), minutes(300)),
		w(60, id("secondary"), minutes(10080)),
	})
	want := [][3]any{{"", "secondary", 60.0}}
	if !reflect.DeepEqual(groups(r), want) || r.UsedPercent != 60 || r.AllExhausted || r.PartialExhausted {
		t.Fatalf("%v %+v", groups(r), r)
	}
}

func TestRingAccountsPicksThreeTightestInFixedOrder(t *testing.T) {
	acct := func(agent, key string, windows ...*nodev1.RateLimitWindow) func(*nodev1.AgentRateLimits) {
		return func(l *nodev1.AgentRateLimits) { l.AccountKey, l.AccountLabel, l.Windows = key, key, windows }
	}
	nodes := []Node{
		node("n1", "N1",
			lim("claude", acct("claude", "a@x", w(40), w(95, id("m"), name("Sonnet")))),
			lim("codex", acct("codex", "b@x", w(75))),
			lim("antigravity", acct("antigravity", "d@x", w(85, id("g"), name("Gemini"))))),
		node("n2", "N2",
			lim("claude", acct("claude", "c@x", w(60))),
			lim("codex", acct("codex", "e@x", w(20)))),
	}
	// The tightest three are antigravity d@x (85%), codex b@x (75%) and
	// claude c@x (60%): claude a@x is 40% (the least of shared 40% and
	// Sonnet 95%), codex e@x 20%. The fixed order puts Claude, Codex, then
	// Antigravity whatever the usage.
	var got [][2]string
	for _, a := range RingAccounts(Merge(nodes, now), 3) {
		got = append(got, [2]string{a.Limits.Agent, a.Limits.AccountKey})
	}
	want := [][2]string{{"claude", "c@x"}, {"codex", "b@x"}, {"antigravity", "d@x"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPaceOfUnderOnOverEarlyAndWarn(t *testing.T) {
	// A 5 hour window, half elapsed: 50% expected.
	half := reset(at(150 * minute))
	for _, c := range []struct {
		used   float64
		status PaceStatus
		warn   bool
	}{{40, Under, false}, {53, On, false}, {80, Over, true}} {
		p := PaceOf(w(c.used, half), now)
		if p.ExpectedPercent != 50 || p.Status != c.status || p.Warn != c.warn {
			t.Errorf("%v%% used: %+v", c.used, p)
		}
	}
	// 3% of it elapsed (9 minutes gone, 291 left): 20% used is not over.
	p := PaceOf(w(20, reset(at(291*minute))), now)
	if p.ExpectedPercent != 3 || p.Status != On || p.Warn {
		t.Errorf("early: %+v", p)
	}
}

func TestResetsIn(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want string
	}{
		{3*day + 4*hour, "3d 4h"}, {2 * day, "2d"}, {2*hour + 48*minute, "2h 48m"}, {2 * hour, "2h"}, {35 * minute, "35m"}, {20 * time.Second, "1m"},
	} {
		if got := ResetsIn(at(c.d), now); got != c.want {
			t.Errorf("%v: got %q, want %q", c.d, got, c.want)
		}
	}
	// A reset past shows its local time.
	past := time.Date(2026, 12, 4, 9, 5, 0, 0, time.Local)
	if got := ResetsIn(timestamppb.New(past), past.Add(time.Minute)); got != "09:05" {
		t.Errorf("past: got %q", got)
	}
}

func TestWindowLabel(t *testing.T) {
	for _, c := range []struct {
		w    *nodev1.RateLimitWindow
		want string
	}{
		{w(10, id("gemini-5h"), name("Gemini Models"), minutes(300)), "Gemini Models · 5 小时"},
		{w(50, id("gemini-weekly"), name("Gemini Models"), minutes(10080)), "Gemini Models · 每周"},
		{w(20, id("monthly_spend"), name("每月额外用量"), minutes(0)), "每月额外用量"},
		{w(20, id("codex/individual"), name("Monthly credit limit"), minutes(0)), "Monthly credit limit"},
		{w(10, id("five_hour"), minutes(300)), "5 小时"},
		{w(10, id("custom"), minutes(0)), "custom"},
	} {
		if got := WindowLabel(c.w); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestAntigravityLabelAndOrder(t *testing.T) {
	if Label("antigravity") != "Antigravity" {
		t.Errorf("label %q", Label("antigravity"))
	}
	one := func(agent string, used float64) *nodev1.AgentRateLimits {
		return lim(agent, func(l *nodev1.AgentRateLimits) { l.Windows = []*nodev1.RateLimitWindow{w(used)} })
	}
	var got []string
	for _, a := range Merge([]Node{node("n1", "N1", one("other", 10), one("antigravity", 20), one("codex", 30), one("claude", 40))}, now) {
		got = append(got, a.Limits.Agent)
	}
	if want := []string{"claude", "codex", "antigravity", "other"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

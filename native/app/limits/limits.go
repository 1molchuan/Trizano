// Package limits is what the web client does with the account rate limits the
// nodes tell (web/src/lib/rateLimits.ts): merging them across nodes into one
// account each, the groups of windows that decide the quota ring, the pace of
// a window, and the words for a window and for the time to its reset. It
// knows nothing of the views, which the usage page and the quota ring share.
package limits

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// staleAfter is how old a snapshot may be and still show: a day's limits
	// say nothing of a window that has rolled over since, and 72 hours keeps
	// the weekly windows of an account that is only used now and then.
	staleAfter = 72 * time.Hour
	// warnPercent is the usage from which a window warns.
	warnPercent = 80
	// exhaustedPercent is the usage from which a group counts as used up: the
	// agents refuse before 100, and rounding shows 95 as nearly all.
	exhaustedPercent = 95
	// paceTolerance is how many points ahead or behind the elapsed share of its
	// window the usage may be and still be on pace.
	paceTolerance = 5
	// earlyWindowPercent is the share of a window before which being ahead
	// proves nothing, as a burst at its start is rounding of a small elapsed
	// share.
	earlyWindowPercent = 5
)

var (
	agentOrder  = map[string]int{"claude": 0, "codex": 1, "antigravity": 2}
	agentLabels = map[string]string{"claude": "Claude", "codex": "Codex", "antigravity": "Antigravity"}
)

// Account is one account's rate limits, deduplicated across nodes. It is
// comparable: one a row of a list shows stays equal while its limits are not
// told again.
type Account struct {
	// Key is stable across nodes: the agent and the account, or the agent and
	// its node while it tells no account.
	Key       string
	NodeID    string
	NodeTitle string
	Limits    *nodev1.AgentRateLimits
	// UpdatedAt is when Limits were told, the zero time when they say not.
	UpdatedAt time.Time
}

// Node is what the merge needs of a node: its id, its title (empty for none),
// and the limits its agents last told, by agent.
type Node struct {
	ID     string
	Title  string
	Limits map[string]*nodev1.AgentRateLimits
}

// PaceStatus is how the usage of a window stands to the share of it elapsed.
type PaceStatus int

const (
	// NoPace is for a window whose timing is not known.
	NoPace PaceStatus = iota
	Under
	On
	Over
)

// Pace is the elapsed share and the standing of one rolling window.
type Pace struct {
	UsedPercent float64
	// ExpectedPercent is the share of the window already elapsed, 0 to 100;
	// Timed says whether it is known.
	ExpectedPercent float64
	Timed           bool
	Status          PaceStatus
	Warn            bool
}

// Rank is where an agent stands in the display order: the known agents in
// theirs, then the others.
func Rank(agent string) int {
	if r, ok := agentOrder[agent]; ok {
		return r
	}
	return 99
}

// Label is an agent's name: the known ones' own, else its id capitalized.
func Label(agent string) string {
	if l, ok := agentLabels[agent]; ok {
		return l
	}
	r, n := utf8.DecodeRuneInString(agent)
	return strings.ToUpper(string(r)) + agent[n:]
}

// localeCompare orders as the web's String.localeCompare does for the ids and
// labels of accounts: by letters ignoring case, a lowercase letter before its
// capital.
func localeCompare(a, b string) int {
	if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	return -strings.Compare(a, b)
}

func clamp(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }

// Sort puts accounts in their stable display order: by agent, then by the
// account's label or plan, then by key.
func Sort(accounts []Account) {
	slices.SortStableFunc(accounts, func(a, b Account) int {
		return cmp.Or(
			cmp.Compare(Rank(a.Limits.Agent), Rank(b.Limits.Agent)),
			localeCompare(a.Limits.Agent, b.Limits.Agent),
			localeCompare(cmp.Or(a.Limits.AccountLabel, a.Limits.Plan), cmp.Or(b.Limits.AccountLabel, b.Limits.Plan)),
			localeCompare(a.Key, b.Key),
		)
	})
}

// Merge merges agent rate limits across nodes, in the order nodes are given:
// it drops usage-billed entries, windowless snapshots and snapshots older
// than 72 hours; keeps error entries that still carry historical windows;
// deduplicates by agent and account key, keeping the latest update time (or
// keeps one per node where the key is empty); and sorts into display order.
func Merge(nodes []Node, now time.Time) []Account {
	merged := map[string]Account{}
	var order []string
	for _, n := range nodes {
		for _, l := range n.Limits {
			if l.Status == nodev1.RateLimitStatus_RATE_LIMIT_STATUS_USAGE_BILLED || len(l.Windows) == 0 {
				continue
			}
			var updated time.Time
			if l.UpdateTime != nil {
				updated = l.UpdateTime.AsTime()
			}
			if !updated.IsZero() && now.Sub(updated) > staleAfter {
				continue
			}
			key := l.Agent + "\x00node:" + n.ID
			if l.AccountKey != "" {
				key = l.Agent + "\x00" + l.AccountKey
			}
			prev, seen := merged[key]
			if !seen || updated.After(prev.UpdatedAt) {
				if !seen {
					order = append(order, key)
				}
				merged[key] = Account{Key: key, NodeID: n.ID, NodeTitle: cmp.Or(n.Title, n.ID), Limits: l, UpdatedAt: updated}
			}
		}
	}
	out := make([]Account, 0, len(order))
	for _, k := range order {
		out = append(out, merged[k])
	}
	Sort(out)
	return out
}

// Group is the deciding rolling window of one group of an account's windows.
type Group struct {
	// Name is the group's name, empty for the shared (unnamed) group.
	Name string
	// Window is the window with the highest usage among the group's own and
	// the shared ones.
	Window *nodev1.RateLimitWindow
}

// Ring is what the quota ring shows of an account.
type Ring struct {
	Groups []Group
	// UsedPercent is the least usage among the groups: the most available one.
	UsedPercent float64
	// AllExhausted is whether every group is at 95% or more.
	AllExhausted bool
	// PartialExhausted is whether some groups are at 95% or more and others
	// are not.
	PartialExhausted bool
}

// RingOf groups an account's rolling windows (those with minutes) for the
// concentric quota ring: unnamed windows apply to every group and also form a
// shared group of their own, named ones group by name; a group's usage is the
// highest of its own windows and the shared ones, and the ring's the least
// across groups. It returns nil where there is no rolling window.
func RingOf(windows []*nodev1.RateLimitWindow) *Ring {
	var names []string
	byGroup := map[string]*nodev1.RateLimitWindow{}
	for _, w := range windows {
		if w.WindowMinutes <= 0 {
			continue
		}
		prev, ok := byGroup[w.Name]
		if !ok {
			names = append(names, w.Name)
		}
		if !ok || w.UsedPercent > prev.UsedPercent {
			byGroup[w.Name] = w
		}
	}
	if len(byGroup) == 0 {
		return nil
	}
	shared, hasShared := byGroup[""]
	r := &Ring{}
	lo, hi := 1e308, -1e308
	for _, name := range names {
		w := byGroup[name]
		deciding := w
		if name != "" && hasShared && shared.UsedPercent > w.UsedPercent {
			deciding = shared
		}
		r.Groups = append(r.Groups, Group{name, deciding})
		lo, hi = min(lo, deciding.UsedPercent), max(hi, deciding.UsedPercent)
	}
	r.UsedPercent = lo
	r.AllExhausted = lo >= exhaustedPercent
	r.PartialExhausted = lo < exhaustedPercent && hi >= exhaustedPercent
	return r
}

// Tightest picks the main window with the highest usage, falling back to all
// the windows where only named ones exist; nil for no windows.
func Tightest(windows []*nodev1.RateLimitWindow) *nodev1.RateLimitWindow {
	if len(windows) == 0 {
		return nil
	}
	pool := slices.DeleteFunc(slices.Clone(windows), func(w *nodev1.RateLimitWindow) bool { return w.Name != "" })
	if len(pool) == 0 {
		pool = windows
	}
	best := pool[0]
	for _, w := range pool[1:] {
		if w.UsedPercent > best.UsedPercent {
			best = w
		}
	}
	return best
}

// RingAccounts picks at most limit accounts for the quota ring: it drops
// accounts without rolling windows, takes those with the highest ring usage
// first, then puts them in display order so that rings do not jump around.
func RingAccounts(accounts []Account, limit int) []Account {
	type scored struct {
		a    Account
		used float64
	}
	var all []scored
	for _, a := range accounts {
		if r := RingOf(a.Limits.Windows); r != nil {
			all = append(all, scored{a, r.UsedPercent})
		}
	}
	slices.SortStableFunc(all, func(x, y scored) int {
		return cmp.Or(cmp.Compare(y.used, x.used), cmp.Compare(Rank(x.a.Limits.Agent), Rank(y.a.Limits.Agent)))
	})
	var out []Account
	for _, s := range all[:min(limit, len(all))] {
		out = append(out, s.a)
	}
	Sort(out)
	return out
}

// PaceOf computes the elapsed share and the standing of one rolling window.
func PaceOf(w *nodev1.RateLimitWindow, now time.Time) Pace {
	used := clamp(w.UsedPercent, 0, 100)
	warn := used >= warnPercent
	if w.WindowMinutes <= 0 || w.ResetTime == nil {
		return Pace{UsedPercent: used, Warn: warn}
	}
	window := float64(w.WindowMinutes) * 60_000
	remaining := float64(w.ResetTime.AsTime().UnixMilli() - now.UnixMilli())
	expected := clamp(window-remaining, 0, window) / window * 100
	delta := used - expected
	status := On
	switch {
	case delta > paceTolerance && expected < earlyWindowPercent:
		// Ahead of a window that has barely begun is on pace.
	case delta > paceTolerance:
		status = Over
	case delta < -paceTolerance:
		status = Under
	}
	return Pace{UsedPercent: used, ExpectedPercent: expected, Timed: true, Status: status, Warn: warn}
}

// ResetsIn is the time until a reset ("3d 4h", "2h 48m", "35m"), or the local
// "HH:MM" of it once passed; empty for none.
func ResetsIn(reset *timestamppb.Timestamp, now time.Time) string {
	if reset == nil {
		return ""
	}
	diff := reset.AsTime().Sub(now).Milliseconds()
	if diff <= 0 {
		return reset.AsTime().In(time.Local).Format("15:04")
	}
	total := max(1, diff/60_000)
	days, hours, mins := total/1440, total%1440/60, total%60
	switch {
	case days >= 1 && hours > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case days >= 1:
		return fmt.Sprintf("%dd", days)
	case hours >= 1 && mins > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	case hours >= 1:
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dm", mins)
}

func windowDuration(mins int32) string {
	switch {
	case mins <= 0:
		return ""
	case mins >= 299 && mins <= 301:
		return "5 小时"
	case mins >= 10079 && mins <= 10081:
		return "每周"
	case mins == 1440:
		return "每日"
	case mins >= 1440 && mins%1440 == 0:
		return fmt.Sprintf("%d 天", mins/1440)
	case mins >= 60 && mins%60 == 0:
		return fmt.Sprintf("%d 小时", mins/60)
	}
	return fmt.Sprintf("%d 分钟", mins)
}

// WindowLabel is the words for a rate-limit window: its name and its
// duration where both are set, else whichever is, else its id.
func WindowLabel(w *nodev1.RateLimitWindow) string {
	d := windowDuration(w.WindowMinutes)
	if w.Name != "" && d != "" {
		return w.Name + " · " + d
	}
	return cmp.Or(w.Name, d, w.Id)
}

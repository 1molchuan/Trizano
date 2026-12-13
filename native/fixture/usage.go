package fixture

import (
	"cmp"
	"context"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"

	"github.com/1molchuan/trizano/native/state"
)

// usedTurns are the agents' turns the sample hub totals: a node, an agent, a
// model, how many days ago (as a day's bucket), and what the turns used and
// cost.
var usedTurns = []struct {
	node, agent, model string
	daysAgo            int
	turns              int64
	in, out, read, wr  int64
	cost, tps          float64
}{
	{"mac-mini", "claude", "claude-opus-5-5", 0, 6, 41_000, 6_200, 120_000, 8_000, 1.84, 62.5},
	{"mac-mini", "claude", "claude-sonnet-5-5", 0, 4, 18_000, 3_400, 64_000, 2_000, 0.31, 88.2},
	{"mac-mini", "codex", "gpt-5.5", 1, 5, 52_000, 9_100, 20_000, 0, 0.92, 71.0},
	{"mac-mini", "claude", "claude-opus-5-5", 2, 9, 77_000, 12_800, 210_000, 11_000, 3.27, 58.3},
	{"vps", "opencode", "gpt-5.5", 2, 3, 9_500, 2_100, 0, 0, 0.004, 44.0},
	{"vps", "claude", "claude-sonnet-5-5", 3, 7, 33_000, 5_900, 98_000, 4_500, 0.58, 91.7},
	{"mac-mini", "antigravity", "gemini-3-pro", 5, 2, 1_200_000, 31_000, 0, 0, 0, 0},
	{"vps", "codex", "gpt-5.5-mini", 6, 12, 880_000, 40_000, 300_000, 0, 6.5, 120.4},
}

// day is the date a turn of daysAgo days ago is bucketed by, in the local
// time zone.
func day(now time.Time, daysAgo int) string {
	return now.AddDate(0, 0, -daysAgo).Format("2006-01-02")
}

// usage is the hub's UsageService over the sample turns and a price list of
// its own.
type usage struct {
	hubv1connect.UsageServiceClient
	a      *actions
	prices *[]*hubv1.ModelPrice
}

// builtinPrices are the sample hub's built-in prices.
var builtinPrices = []*hubv1.ModelPrice{
	{ModelPattern: "claude-opus", InputPerMillion: 15, OutputPerMillion: 75, CacheReadPerMillion: 1.5, CacheWritePerMillion: 18.75},
	{ModelPattern: "claude-sonnet", InputPerMillion: 3, OutputPerMillion: 15, CacheReadPerMillion: 0.3, CacheWritePerMillion: 3.75},
	{ModelPattern: "gpt-5", InputPerMillion: 1.25, OutputPerMillion: 10, CacheReadPerMillion: 0.125, CacheWritePerMillion: 0},
}

func (u usage) GetUsageSummary(_ context.Context, req *hubv1.GetUsageSummaryRequest) (*hubv1.GetUsageSummaryResponse, error) {
	now := time.Now()
	res := &hubv1.GetUsageSummaryResponse{}
	type sum struct {
		b   *hubv1.UsageBucket
		tps float64
	}
	buckets := map[string]*sum{}
	add := func(dim, key, label string, t int64, in, out, read, wr int64, cost, tps float64) {
		k := dim + "/" + key
		b, ok := buckets[k]
		if !ok {
			b = &sum{b: &hubv1.UsageBucket{Key: key, Label: label}}
			buckets[k] = b
		}
		b.b.Turns += t
		b.b.InputTokens += in
		b.b.OutputTokens += out
		b.b.CacheReadTokens += read
		b.b.CacheWriteTokens += wr
		b.b.CostUsd += cost
		b.tps += tps * float64(t)
	}
	titles := map[string]string{"mac-mini": "Mac mini", "vps": "VPS", "home": "家里电脑"}
	agents := map[string]string{"claude": "Claude Code", "codex": "Codex", "antigravity": "Antigravity", "opencode": "OpenCode"}
	byDay := map[string]*hubv1.DailyUsage{}
	var tpsSum float64
	for _, t := range usedTurns {
		// An hour before the day's start, so that a day does not fall in the
		// range a day short of it.
		at := now.Add(-time.Duration(t.daysAgo)*24*time.Hour - time.Hour)
		if req.GetSince() != nil && at.Before(req.GetSince().AsTime()) || req.GetNodeId() != "" && req.GetNodeId() != t.node || req.GetAgent() != "" && req.GetAgent() != t.agent {
			continue
		}
		res.TotalTurns += t.turns
		res.TotalInputTokens += t.in
		res.TotalOutputTokens += t.out
		res.TotalCacheReadTokens += t.read
		res.TotalCacheWriteTokens += t.wr
		res.TotalCostUsd += t.cost
		tpsSum += t.tps * float64(t.turns)
		add("agent", t.agent, agents[t.agent], t.turns, t.in, t.out, t.read, t.wr, t.cost, t.tps)
		add("model", t.model, t.model, t.turns, t.in, t.out, t.read, t.wr, t.cost, t.tps)
		add("node", t.node, titles[t.node], t.turns, t.in, t.out, t.read, t.wr, t.cost, t.tps)
		d := day(now, t.daysAgo)
		if byDay[d] == nil {
			byDay[d] = &hubv1.DailyUsage{Date: d}
		}
		byDay[d].Turns += t.turns
		byDay[d].InputTokens += t.in
		byDay[d].OutputTokens += t.out
		byDay[d].CacheReadTokens += t.read
		byDay[d].CostUsd += t.cost
	}
	if res.TotalInputTokens > 0 {
		res.CacheHitRate = min(float64(res.TotalCacheReadTokens)/float64(res.TotalInputTokens), 1)
	}
	if res.TotalTurns > 0 {
		res.AvgTokensPerSec = tpsSum / float64(res.TotalTurns)
	}
	for _, dim := range []struct {
		name string
		into *[]*hubv1.UsageBucket
	}{{"agent", &res.ByAgent}, {"model", &res.ByModel}, {"node", &res.ByNode}} {
		for k, b := range buckets {
			if len(k) > len(dim.name) && k[:len(dim.name)+1] == dim.name+"/" {
				b.b.AvgTokensPerSec = b.tps / float64(b.b.Turns)
				*dim.into = append(*dim.into, b.b)
			}
		}
		slices.SortFunc(*dim.into, func(x, y *hubv1.UsageBucket) int { return cmp.Compare(y.CostUsd, x.CostUsd) })
	}
	for _, d := range byDay {
		res.ByDay = append(res.ByDay, d)
	}
	slices.SortFunc(res.ByDay, func(x, y *hubv1.DailyUsage) int { return cmp.Compare(x.Date, y.Date) })
	for _, n := range u.a.m.Nodes.Peek() {
		if n.Info.Peek().State == hubv1.NodeState_NODE_STATE_OFFLINE && (req.GetNodeId() == "" || req.GetNodeId() == n.ID) {
			res.UnavailableNodes = append(res.UnavailableNodes, n.Info.Peek().Title)
		}
	}
	return res, nil
}

func (u usage) GetPricing(context.Context, *hubv1.GetPricingRequest) (*hubv1.GetPricingResponse, error) {
	return &hubv1.GetPricingResponse{Prices: *u.prices}, nil
}

// SetPricing keeps the custom prices, after the built-in ones.
func (u usage) SetPricing(_ context.Context, req *hubv1.SetPricingRequest) (*hubv1.SetPricingResponse, error) {
	prices := slices.Clone(builtinPrices)
	prices = append(prices, req.GetCustomPrices()...)
	*u.prices = prices
	return &hubv1.SetPricingResponse{Prices: prices}, nil
}

// nodeUsage is a node's UsageService: its agents' limits, told again as
// refresh asks.
type nodeUsage struct {
	nodev1connect.UsageServiceClient
	n *state.Node
}

func (u nodeUsage) GetRateLimits(_ context.Context, req *nodev1.GetRateLimitsRequest) (*nodev1.GetRateLimitsResponse, error) {
	res := &nodev1.GetRateLimitsResponse{}
	for _, l := range u.n.RateLimits.Peek() {
		if req.GetRefresh() {
			l = proto.Clone(l).(*nodev1.AgentRateLimits)
			l.UpdateTime = timestamppb.Now()
		}
		res.Agents = append(res.Agents, l)
	}
	slices.SortFunc(res.Agents, func(x, y *nodev1.AgentRateLimits) int { return cmp.Compare(x.Agent, y.Agent) })
	return res, nil
}

// limit makes a rate-limit window.
func limit(now time.Time, id, name string, minutes int32, used float64, reset time.Duration) *nodev1.RateLimitWindow {
	return &nodev1.RateLimitWindow{Id: id, Name: name, WindowMinutes: minutes, UsedPercent: used, ResetTime: timestamppb.New(now.Add(reset))}
}

// macLimits are the limits mac-mini's agents tell: Claude and Codex as the
// web's sample, and Antigravity's, which has a group of models used up.
func macLimits(now time.Time) map[string]*nodev1.AgentRateLimits {
	ok := nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK
	return map[string]*nodev1.AgentRateLimits{
		"claude": {Agent: "claude", Plan: "Max", Status: ok, UpdateTime: timestamppb.New(now),
			Windows: []*nodev1.RateLimitWindow{limit(now, "five_hour", "", 300, 42, 2*time.Hour), limit(now, "weekly", "", 7*24*60, 18, 4*24*time.Hour+3*time.Hour)}},
		"codex": {Agent: "codex", Plan: "Pro", Status: ok, UpdateTime: timestamppb.New(now),
			Windows: []*nodev1.RateLimitWindow{limit(now, "five_hour", "", 300, 12, 3*time.Hour)}},
		"antigravity": {Agent: "antigravity", AccountKey: "dev@example.com", AccountLabel: "dev@example.com", Status: ok, UpdateTime: timestamppb.New(now.Add(-26 * time.Minute)),
			Windows: []*nodev1.RateLimitWindow{limit(now, "gemini-weekly", "Gemini Models", 7*24*60, 40.7, 2*24*time.Hour), limit(now, "claude-weekly", "Claude and GPT models", 7*24*60, 100, 5*24*time.Hour)}},
	}
}

// vpsLimits are the limits the VPS's agents tell: a Claude account near its
// limit, with credits, and a Codex whose last ask failed.
func vpsLimits(now time.Time) map[string]*nodev1.AgentRateLimits {
	return map[string]*nodev1.AgentRateLimits{
		"claude": {Agent: "claude", AccountKey: "me@example.com", AccountLabel: "me@example.com", Plan: "Max", Status: nodev1.RateLimitStatus_RATE_LIMIT_STATUS_OK, UpdateTime: timestamppb.New(now.Add(-3 * time.Hour)),
			Windows: []*nodev1.RateLimitWindow{limit(now, "five_hour", "", 300, 86, 40*time.Minute), limit(now, "weekly", "", 7*24*60, 64, 2*24*time.Hour)},
			Credits: &nodev1.RateLimitCredits{HasCredits: true, Balance: "$12.40"}},
		"codex": {Agent: "codex", AccountKey: "team@example.com", AccountLabel: "team@example.com", Status: nodev1.RateLimitStatus_RATE_LIMIT_STATUS_ERROR, Error: "登录已过期，请重新登录", UpdateTime: timestamppb.New(now.Add(-30 * time.Hour)),
			Windows: []*nodev1.RateLimitWindow{limit(now, "five_hour", "", 300, 3, -2*time.Hour)}},
	}
}

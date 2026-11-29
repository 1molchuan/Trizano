package hub

import (
	"math"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/pricing"
)

func TestAggregateUsage(t *testing.T) {
	t1 := timestamppb.New(time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))
	t2 := timestamppb.New(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))
	batches := []nodeUsageBatch{
		{
			nodeID:    "local",
			nodeTitle: "Mac mini",
			records: []*nodev1.UsageRecord{
				{
					Id: "r1", Agent: "claude", Model: "claude-sonnet-4",
					InputTokens: 100_000, OutputTokens: 10_000, CacheReadTokens: 80_000,
					CostUsd: 0.25, OutputTokensPerSec: 60, CreateTime: t1,
				},
				{
					Id: "r2", Agent: "codex", Model: "gpt-5-codex",
					InputTokens: 200_000, OutputTokens: 20_000, CacheReadTokens: 100_000,
					CostUsd: 0, OutputTokensPerSec: 100, CreateTime: t2,
				},
			},
		},
		{nodeID: "vps-offline", nodeTitle: "VPS Offline", offline: true},
	}

	got := aggregateUsage(batches, nil)
	if got.TotalTurns != 2 {
		t.Fatalf("TotalTurns = %d, want 2", got.TotalTurns)
	}
	if len(got.UnavailableNodes) != 1 || got.UnavailableNodes[0] != "VPS Offline" {
		t.Fatalf("UnavailableNodes = %v", got.UnavailableNodes)
	}
	if math.Abs(got.CacheHitRate-0.6) > 1e-6 {
		t.Fatalf("CacheHitRate = %v, want 0.6", got.CacheHitRate)
	}
	if math.Abs(got.AvgTokensPerSec-80) > 1e-6 {
		t.Fatalf("AvgTokensPerSec = %v, want 80", got.AvgTokensPerSec)
	}
	// r2 had CostUsd == 0 so fallback pricing for gpt-5-codex must kick in:
	// uncached 100k ($0.125) + cacheRead 100k ($0.0125) + output 20k ($0.20) = $0.3375
	if math.Abs(got.TotalCostUsd-(0.25+0.3375)) > 1e-6 {
		t.Fatalf("TotalCostUsd = %.6f, want 0.5875", got.TotalCostUsd)
	}
	if len(got.ByAgent) != 2 || len(got.ByDay) != 2 {
		t.Fatalf("ByAgent=%d ByDay=%d", len(got.ByAgent), len(got.ByDay))
	}

	// Custom price override should recompute matching models.
	custom := []pricing.Price{{
		ModelPattern:     "claude-sonnet-4",
		InputPerMillion:  10.0,
		OutputPerMillion: 10.0,
		Custom:           true,
	}}
	gotCustom := aggregateUsage(batches[:1], custom)
	// r1: uncached 20k * 10/1M ($0.20) + cacheRead 80k * 0 + output 10k * 10/1M ($0.10) = $0.30
	if math.Abs(gotCustom.TotalCostUsd-(0.30+0.3375)) > 1e-6 {
		t.Fatalf("custom TotalCostUsd = %.6f, want 0.6375", gotCustom.TotalCostUsd)
	}
}

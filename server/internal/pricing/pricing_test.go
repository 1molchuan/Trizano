package pricing

import (
	"math"
	"testing"
)

func TestLookupAndEstimate(t *testing.T) {
	// Longer built-in pattern beats shorter fallback.
	cost := EstimateUSD("claude-sonnet-4-20250514", 1_000_000, 100_000, 800_000, 100_000, nil)
	// uncached=100k ($0.30) + cacheRead=800k ($0.24) + cacheWrite=100k ($0.375) + output=100k ($1.50) = $2.415
	if math.Abs(cost-2.415) > 1e-6 {
		t.Fatalf("got %.6f, want 2.415", cost)
	}

	// Custom override wins over built-in.
	custom := []Price{{
		ModelPattern:         "claude-sonnet-4",
		InputPerMillion:      1.0,
		OutputPerMillion:     5.0,
		CacheReadPerMillion:  0.1,
		CacheWritePerMillion: 1.0,
		Custom:               true,
	}}
	customCost := EstimateUSD("claude-sonnet-4-20250514", 1_000_000, 200_000, 0, 0, custom)
	// 1M * 1.0 + 200k * 5.0 = 2.0
	if math.Abs(customCost-2.0) > 1e-6 {
		t.Fatalf("custom got %.6f, want 2.0", customCost)
	}

	// Unknown model returns 0 cleanly.
	if got := EstimateUSD("unknown-local-llm", 100_000, 10_000, 0, 0, nil); got != 0 {
		t.Fatalf("unknown model got %v, want 0", got)
	}
}

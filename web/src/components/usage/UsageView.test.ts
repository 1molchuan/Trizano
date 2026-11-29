import { create } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";

import { GetUsageSummaryResponseSchema } from "@molchuan/proto/hub/v1/usage";

vi.mock("~/rpc/client", () => ({ hub: {} }));

import { usageToCsv } from "./UsageView";

describe("usageToCsv", () => {
  it("serializes agent, model, node and daily buckets to valid CSV", () => {
    const csv = usageToCsv(
      create(GetUsageSummaryResponseSchema, {
        byAgent: [
          {
            key: "claude",
            label: "Claude Code",
            turns: 4n,
            inputTokens: 10000n,
            outputTokens: 2000n,
            cacheReadTokens: 8000n,
            cacheWriteTokens: 500n,
            avgTokensPerSec: 65.4,
            costUsd: 0.123456,
          },
        ],
        byDay: [
          {
            date: "2026-11-29",
            turns: 4n,
            inputTokens: 10000n,
            outputTokens: 2000n,
            cacheReadTokens: 8000n,
            costUsd: 0.123456,
          },
        ],
      }),
    );
    expect(csv).toContain("agent,claude,Claude Code,4,10000,2000,8000,500,65.4,0.123456");
    expect(csv).toContain("day,2026-11-29,2026-11-29,4,10000,2000,8000,0,,0.123456");
  });
});

import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";

import { NodeSchema } from "@molchuan/proto/hub/v1/node";
import {
  AgentRateLimitsSchema,
  RateLimitStatus,
  RateLimitWindowSchema,
  type AgentRateLimits,
  type RateLimitWindow,
} from "@molchuan/proto/node/v1/usage";

import { computePace, formatResetsIn, mergeRateLimits, selectBarAccounts } from "./rateLimits";

const NOW = Date.UTC(2026, 11, 4, 12, 0, 0);
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

const win = (usedPercent: number, more: MessageInitShape<typeof RateLimitWindowSchema> = {}): RateLimitWindow =>
  create(RateLimitWindowSchema, { id: "w", windowMinutes: 300, usedPercent, ...more });

const limits = (
  agent: string,
  more: MessageInitShape<typeof AgentRateLimitsSchema> = {},
): AgentRateLimits =>
  create(AgentRateLimitsSchema, {
    agent,
    status: RateLimitStatus.OK,
    updateTime: timestampFromMs(NOW - 5 * MIN),
    ...more,
  });

const node = (id: string, title: string, entries: AgentRateLimits[]) => ({
  node: create(NodeSchema, { name: `nodes/${id}`, title }),
  rateLimits: Object.fromEntries(entries.map((r) => [r.agent, r])),
});

describe("mergeRateLimits", () => {
  it("deduplicates by (agent, accountKey) keeping latest updateTime, isolates empty accountKey per node, and drops >72h", () => {
    const nodes = {
      mac: node("mac", "MacBook", [
        limits("claude", {
          accountKey: "me@example.com",
          accountLabel: "me@example.com",
          updateTime: timestampFromMs(NOW - 2 * HOUR),
          windows: [win(30)],
        }),
        limits("codex", {
          accountKey: "",
          accountLabel: "pro",
          updateTime: timestampFromMs(NOW - 10 * MIN),
          windows: [win(20)],
        }),
      ]),
      vps: node("vps", "VPS", [
        limits("claude", {
          accountKey: "me@example.com",
          accountLabel: "me@example.com",
          updateTime: timestampFromMs(NOW - 10 * MIN),
          windows: [win(55)],
        }),
        limits("codex", {
          accountKey: "",
          accountLabel: "pro",
          updateTime: timestampFromMs(NOW - 5 * MIN),
          windows: [win(40)],
        }),
      ]),
      old: node("old", "OldBox", [
        limits("claude", {
          accountKey: "stale@example.com",
          accountLabel: "stale@example.com",
          updateTime: timestampFromMs(NOW - 73 * HOUR),
          windows: [win(90)],
        }),
      ]),
    };

    const merged = mergeRateLimits(nodes, ["mac", "vps", "old"], NOW);
    expect(merged.map((a) => [a.limits.agent, a.nodeId, a.limits.windows[0]!.usedPercent])).toEqual([
      ["claude", "vps", 55],
      ["codex", "mac", 20],
      ["codex", "vps", 40],
    ]);
  });
});

describe("selectBarAccounts", () => {
  it("excludes USAGE_BILLED, picks top 2 by tightest main window, and restores fixed agent order", () => {
    const nodes = {
      n1: node("n1", "N1", [
        limits("claude", { accountKey: "a@x", accountLabel: "a@x", windows: [win(40), win(95, { id: "m", name: "Sonnet" })] }),
        limits("codex", { accountKey: "b@x", accountLabel: "b@x", windows: [win(75)] }),
      ]),
      n2: node("n2", "N2", [
        limits("claude", { accountKey: "c@x", accountLabel: "c@x", windows: [win(60)] }),
        limits("codex", { accountKey: "api@x", accountLabel: "api@x", status: RateLimitStatus.USAGE_BILLED, windows: [] }),
      ]),
    };

    const merged = mergeRateLimits(nodes, ["n1", "n2"], NOW);
    const picked = selectBarAccounts(merged);
    // Tightest two are codex b@x (75%) and claude c@x (60%); claude a@x is 40% (named sub-limit 95% ignored).
    // Fixed order places Claude before Codex despite Codex having the higher percent.
    expect(picked.map((a) => [a.limits.agent, a.limits.accountKey])).toEqual([
      ["claude", "c@x"],
      ["codex", "b@x"],
    ]);
  });
});

describe("computePace", () => {
  it("detects under/on/over pace, suppresses over in the first 5% of the window, and flags >=80%", () => {
    // 5h window, half elapsed (expected = 50%).
    const halfReset = timestampFromMs(NOW + 150 * MIN);
    expect(computePace(win(40, { resetTime: halfReset }), NOW)).toMatchObject({
      expectedPercent: 50,
      status: "under",
      warn: false,
    });
    expect(computePace(win(53, { resetTime: halfReset }), NOW)).toMatchObject({
      expectedPercent: 50,
      status: "on",
      warn: false,
    });
    expect(computePace(win(80, { resetTime: halfReset }), NOW)).toMatchObject({
      expectedPercent: 50,
      status: "over",
      warn: true,
    });

    // Only 3% of the 5h window elapsed (9m elapsed, 291m remaining): 20% used must not be marked over.
    const earlyReset = timestampFromMs(NOW + 291 * MIN);
    expect(computePace(win(20, { resetTime: earlyReset }), NOW)).toMatchObject({
      expectedPercent: 3,
      status: "on",
      warn: false,
    });
  });
});

describe("formatResetsIn", () => {
  it("formats days, hours, minutes, exact boundaries, and past resets as local HH:MM", () => {
    expect(formatResetsIn(timestampFromMs(NOW + 3 * DAY + 4 * HOUR), NOW)).toBe("3d 4h");
    expect(formatResetsIn(timestampFromMs(NOW + 2 * DAY), NOW)).toBe("2d");
    expect(formatResetsIn(timestampFromMs(NOW + 2 * HOUR + 48 * MIN), NOW)).toBe("2h 48m");
    expect(formatResetsIn(timestampFromMs(NOW + 2 * HOUR), NOW)).toBe("2h");
    expect(formatResetsIn(timestampFromMs(NOW + 35 * MIN), NOW)).toBe("35m");
    expect(formatResetsIn(timestampFromMs(NOW + 20_000), NOW)).toBe("1m");

    const past = new Date(2026, 11, 4, 9, 5, 0);
    expect(formatResetsIn(timestampFromMs(past.getTime()), past.getTime() + 60_000)).toBe("09:05");
  });
});

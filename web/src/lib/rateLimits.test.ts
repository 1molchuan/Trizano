import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";

import { NodeSchema } from "@trizano/proto/hub/v1/node";
import {
  AgentRateLimitsSchema,
  RateLimitStatus,
  RateLimitWindowSchema,
  type AgentRateLimits,
  type RateLimitWindow,
} from "@trizano/proto/node/v1/usage";

import {
  agentLabel,
  computePace,
  formatResetsIn,
  formatWindowLabel,
  mergeRateLimits,
  ringQuota,
  selectRingAccounts,
} from "./rateLimits";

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

  it("drops USAGE_BILLED and windowless entries while retaining ERROR entries that have historical windows", () => {
    const nodes = {
      n1: node("n1", "N1", [
        limits("claude", { accountKey: "api@x", status: RateLimitStatus.USAGE_BILLED, windows: [win(10)] }),
        limits("codex", { accountKey: "empty@x", status: RateLimitStatus.OK, windows: [] }),
        limits("antigravity", { accountKey: "err-empty@x", status: RateLimitStatus.ERROR, error: "not logged in", windows: [] }),
      ]),
      n2: node("n2", "N2", [
        limits("claude", { accountKey: "err-hist@x", status: RateLimitStatus.ERROR, error: "timeout", windows: [win(65)] }),
        limits("codex", { accountKey: "ok@x", status: RateLimitStatus.OK, windows: [win(25)] }),
      ]),
    };

    const merged = mergeRateLimits(nodes, ["n1", "n2"], NOW);
    expect(merged.map((a) => [a.limits.agent, a.limits.accountKey, a.limits.status])).toEqual([
      ["claude", "err-hist@x", RateLimitStatus.ERROR],
      ["codex", "ok@x", RateLimitStatus.OK],
    ]);
  });
});

describe("ringQuota", () => {
  it("groups antigravity named models independently and flags partial exhaustion", () => {
    const q = ringQuota([
      win(40.7, { id: "gemini-weekly", name: "Gemini Models", windowMinutes: 10080 }),
      win(2.8, { id: "gemini-5h", name: "Gemini Models", windowMinutes: 300 }),
      win(100, { id: "claude-weekly", name: "Claude and GPT models", windowMinutes: 10080 }),
    ])!;
    expect(q.groups.map((g) => [g.name, g.window.id, g.window.usedPercent])).toEqual([
      ["Gemini Models", "gemini-weekly", 40.7],
      ["Claude and GPT models", "claude-weekly", 100],
    ]);
    expect(q.usedPercent).toBe(40.7);
    expect(q.allExhausted).toBe(false);
    expect(q.partialExhausted).toBe(true);
  });

  it("keeps Claude shared and model groups while ignoring zero-minute monthly spend", () => {
    const q = ringQuota([
      win(30, { id: "five_hour", windowMinutes: 300 }),
      win(20, { id: "seven_day", windowMinutes: 10080 }),
      win(100, { id: "seven_day_fable", name: "Fable", windowMinutes: 10080 }),
      win(100, { id: "monthly_spend", name: "每月额外用量", windowMinutes: 0 }),
    ])!;
    expect(q.groups.map((g) => [g.name, g.window.id, g.window.usedPercent])).toEqual([
      ["", "five_hour", 30],
      ["Fable", "seven_day_fable", 100],
    ]);
    expect(q.usedPercent).toBe(30);
    expect(q.allExhausted).toBe(false);
    expect(q.partialExhausted).toBe(true);
  });

  it("propagates shared Claude exhaustion to named groups and marks all exhausted", () => {
    const q = ringQuota([
      win(96, { id: "five_hour", windowMinutes: 300 }),
      win(50, { id: "seven_day_fable", name: "Fable", windowMinutes: 10080 }),
    ])!;
    expect(q.groups.map((g) => [g.name, g.window.id, g.window.usedPercent])).toEqual([
      ["", "five_hour", 96],
      ["Fable", "five_hour", 96],
    ]);
    expect(q.usedPercent).toBe(96);
    expect(q.allExhausted).toBe(true);
    expect(q.partialExhausted).toBe(false);
  });

  it("reduces Codex primary and secondary windows into one shared group", () => {
    const q = ringQuota([
      win(10, { id: "primary", windowMinutes: 300 }),
      win(60, { id: "secondary", windowMinutes: 10080 }),
    ])!;
    expect(q.groups.map((g) => [g.name, g.window.id, g.window.usedPercent])).toEqual([["", "secondary", 60]]);
    expect(q.usedPercent).toBe(60);
    expect(q.allExhausted).toBe(false);
    expect(q.partialExhausted).toBe(false);
  });
});

describe("selectRingAccounts", () => {
  it("picks at most 3 tightest accounts and restores fixed display order", () => {
    const nodes = {
      n1: node("n1", "N1", [
        limits("claude", { accountKey: "a@x", accountLabel: "a@x", windows: [win(40), win(95, { id: "m", name: "Sonnet" })] }),
        limits("codex", { accountKey: "b@x", accountLabel: "b@x", windows: [win(75)] }),
        limits("antigravity", { accountKey: "d@x", accountLabel: "d@x", windows: [win(85, { id: "g", name: "Gemini" })] }),
      ]),
      n2: node("n2", "N2", [
        limits("claude", { accountKey: "c@x", accountLabel: "c@x", windows: [win(60)] }),
        limits("codex", { accountKey: "e@x", accountLabel: "e@x", windows: [win(20)] }),
      ]),
    };

    const merged = mergeRateLimits(nodes, ["n1", "n2"], NOW);
    const picked = selectRingAccounts(merged);
    // Tightest three are antigravity d@x (85%), codex b@x (75%), and claude c@x (60%);
    // claude a@x is 40% (min across shared 40% and Sonnet 95%) and codex e@x is 20%.
    // Fixed order places Claude, then Codex, then Antigravity regardless of usage percent.
    expect(picked.map((a) => [a.limits.agent, a.limits.accountKey])).toEqual([
      ["claude", "c@x"],
      ["codex", "b@x"],
      ["antigravity", "d@x"],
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

describe("formatWindowLabel", () => {
  it("combines name with duration, preserves zero-minute named windows, and falls back to id", () => {
    expect(formatWindowLabel(win(10, { id: "gemini-5h", name: "Gemini Models", windowMinutes: 300 }))).toBe("Gemini Models · 5 小时");
    expect(formatWindowLabel(win(50, { id: "gemini-weekly", name: "Gemini Models", windowMinutes: 10080 }))).toBe("Gemini Models · 每周");
    expect(formatWindowLabel(win(20, { id: "monthly_spend", name: "每月额外用量", windowMinutes: 0 }))).toBe("每月额外用量");
    expect(formatWindowLabel(win(20, { id: "codex/individual", name: "Monthly credit limit", windowMinutes: 0 }))).toBe("Monthly credit limit");
    expect(formatWindowLabel(win(10, { id: "five_hour", windowMinutes: 300 }))).toBe("5 小时");
    expect(formatWindowLabel(win(10, { id: "custom", windowMinutes: 0 }))).toBe("custom");
  });
});

describe("antigravity ordering and label", () => {
  it("labels antigravity and orders it after claude and codex", () => {
    expect(agentLabel("antigravity")).toBe("Antigravity");
    const merged = mergeRateLimits(
      {
        n1: node("n1", "N1", [
          limits("other", { windows: [win(10)] }),
          limits("antigravity", { windows: [win(20, { id: "gemini-5h", name: "Gemini Models" })] }),
          limits("codex", { windows: [win(30)] }),
          limits("claude", { windows: [win(40)] }),
        ]),
      },
      ["n1"],
      NOW,
    );
    expect(merged.map((a) => a.limits.agent)).toEqual(["claude", "codex", "antigravity", "other"]);
  });
});

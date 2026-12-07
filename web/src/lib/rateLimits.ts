import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";

import { RateLimitStatus, type AgentRateLimits, type RateLimitWindow } from "@trizano/proto/node/v1/usage";

import type { NodeData } from "~/state/store";

const STALE_AFTER_MS = 72 * 3600_000;
const WARN_PERCENT = 80;
const EXHAUSTED_PERCENT = 95;
const PACE_TOLERANCE = 5;
const EARLY_WINDOW_PERCENT = 5;

const AGENT_ORDER: Record<string, number> = { claude: 0, codex: 1, antigravity: 2 };
const AGENT_LABELS: Record<string, string> = { claude: "Claude", codex: "Codex", antigravity: "Antigravity" };

export interface RateLimitAccount {
  /** Stable deduplication key across nodes. */
  key: string;
  nodeId: string;
  nodeTitle: string;
  limits: AgentRateLimits;
  /** Timestamp ms of limits.updateTime, or 0 when absent. */
  updatedAtMs: number;
}

export type PaceStatus = "under" | "on" | "over";

export interface Pace {
  usedPercent: number;
  /** Share of the rolling window already elapsed (0..100), or null when timing is unknown. */
  expectedPercent: number | null;
  status: PaceStatus | null;
  warn: boolean;
}

export function agentRank(agent: string): number {
  return AGENT_ORDER[agent] ?? 99;
}

export function agentLabel(agent: string): string {
  return AGENT_LABELS[agent] ?? (agent ? agent[0]!.toUpperCase() + agent.slice(1) : "");
}

function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, v));
}

const pad = (n: number) => String(n).padStart(2, "0");

export function sortRateLimitAccounts(accounts: readonly RateLimitAccount[]): RateLimitAccount[] {
  return [...accounts].sort((a, b) => {
    const rank = agentRank(a.limits.agent) - agentRank(b.limits.agent);
    if (rank !== 0) return rank;
    const agent = a.limits.agent.localeCompare(b.limits.agent);
    if (agent !== 0) return agent;
    const label = (a.limits.accountLabel || a.limits.plan).localeCompare(b.limits.accountLabel || b.limits.plan);
    if (label !== 0) return label;
    return a.key.localeCompare(b.key);
  });
}

/**
 * Merges agent rate limits across nodes: drops usage-billed entries, windowless
 * snapshots, and snapshots older than 72 hours; retains ERROR entries that still
 * carry historical windows; deduplicates by (agent, account_key) keeping the
 * latest update_time (or keeps per-node when account_key is empty); and sorts
 * into a stable display order.
 */
export function mergeRateLimits(
  nodes: Record<string, Pick<NodeData, "node" | "rateLimits">>,
  nodeOrder: readonly string[],
  nowMs = Date.now(),
): RateLimitAccount[] {
  const merged = new Map<string, RateLimitAccount>();
  for (const id of nodeOrder) {
    const data = nodes[id];
    if (!data) continue;
    for (const limits of Object.values(data.rateLimits)) {
      if (limits.status === RateLimitStatus.USAGE_BILLED || limits.windows.length === 0) continue;
      const updatedAtMs = limits.updateTime ? timestampMs(limits.updateTime) : 0;
      if (updatedAtMs > 0 && nowMs - updatedAtMs > STALE_AFTER_MS) continue;
      const key = limits.accountKey ? `${limits.agent}\0${limits.accountKey}` : `${limits.agent}\0node:${id}`;
      const prev = merged.get(key);
      if (!prev || updatedAtMs > prev.updatedAtMs) {
        merged.set(key, { key, nodeId: id, nodeTitle: data.node.title || id, limits, updatedAtMs });
      }
    }
  }
  return sortRateLimitAccounts([...merged.values()]);
}

export interface QuotaGroup {
  /** Group name, or empty string for the shared (unnamed) group. */
  name: string;
  /** Deciding rolling window (highest usedPercent among shared + group windows). */
  window: RateLimitWindow;
}

export interface RingQuota {
  groups: QuotaGroup[];
  /** Minimum usedPercent across groups (the most available group). */
  usedPercent: number;
  /** True when every group is >= 95%. */
  allExhausted: boolean;
  /** True when some groups are >= 95% and others are < 95%. */
  partialExhausted: boolean;
}

/**
 * Groups an account's rolling windows (`windowMinutes > 0`) for the concentric
 * quota ring. Unnamed windows apply to every group and also form a shared group;
 * named windows group by name. Each group's usage is the max of its own windows
 * and the shared windows; the ring value is the min across groups.
 */
export function ringQuota(windows: readonly RateLimitWindow[]): RingQuota | undefined {
  const byGroup = new Map<string, RateLimitWindow>();
  for (const w of windows) {
    if (w.windowMinutes <= 0) continue;
    const prev = byGroup.get(w.name);
    if (!prev || w.usedPercent > prev.usedPercent) {
      byGroup.set(w.name, w);
    }
  }
  if (byGroup.size === 0) return undefined;

  const shared = byGroup.get("");
  const groups: QuotaGroup[] = [];
  let minUsed = Infinity;
  let maxUsed = -Infinity;
  for (const [name, win] of byGroup) {
    const deciding = name && shared && shared.usedPercent > win.usedPercent ? shared : win;
    groups.push({ name, window: deciding });
    if (deciding.usedPercent < minUsed) minUsed = deciding.usedPercent;
    if (deciding.usedPercent > maxUsed) maxUsed = deciding.usedPercent;
  }

  return {
    groups,
    usedPercent: minUsed,
    allExhausted: minUsed >= EXHAUSTED_PERCENT,
    partialExhausted: minUsed < EXHAUSTED_PERCENT && maxUsed >= EXHAUSTED_PERCENT,
  };
}

/** Picks the tightest main window (falling back to all windows if only named ones exist). */
export function tightestWindow(windows: readonly RateLimitWindow[]): RateLimitWindow | undefined {
  if (windows.length === 0) return undefined;
  const main = windows.filter((w) => !w.name);
  const pool = main.length > 0 ? main : windows;
  let best = pool[0]!;
  for (let i = 1; i < pool.length; i++) {
    if (pool[i]!.usedPercent > best.usedPercent) best = pool[i]!;
  }
  return best;
}

/**
 * Picks up to `limit` accounts for the concentric quota ring: drops accounts
 * without rolling windows, selects the highest ring usage first, then re-sorts
 * them into fixed display order so rings do not jump around.
 */
export function selectRingAccounts(accounts: readonly RateLimitAccount[], limit = 3): RateLimitAccount[] {
  const scored: { account: RateLimitAccount; usedPercent: number }[] = [];
  for (const account of accounts) {
    const quota = ringQuota(account.limits.windows);
    if (quota) scored.push({ account, usedPercent: quota.usedPercent });
  }
  scored.sort((a, b) => {
    const diff = b.usedPercent - a.usedPercent;
    if (diff !== 0) return diff;
    return agentRank(a.account.limits.agent) - agentRank(b.account.limits.agent);
  });
  return sortRateLimitAccounts(scored.slice(0, limit).map((s) => s.account));
}

/** Computes elapsed pace and warning state for one rolling rate-limit window. */
export function computePace(window: RateLimitWindow, nowMs = Date.now()): Pace {
  const usedPercent = clamp(window.usedPercent, 0, 100);
  const warn = usedPercent >= WARN_PERCENT;
  if (window.windowMinutes <= 0 || !window.resetTime) {
    return { usedPercent, expectedPercent: null, status: null, warn };
  }
  const windowMs = window.windowMinutes * 60_000;
  const remainingMs = timestampMs(window.resetTime) - nowMs;
  const elapsedMs = clamp(windowMs - remainingMs, 0, windowMs);
  const expectedPercent = (elapsedMs / windowMs) * 100;
  const delta = usedPercent - expectedPercent;
  let status: PaceStatus;
  if (delta > PACE_TOLERANCE) status = expectedPercent < EARLY_WINDOW_PERCENT ? "on" : "over";
  else if (delta < -PACE_TOLERANCE) status = "under";
  else status = "on";
  return { usedPercent, expectedPercent, status, warn };
}

/** Formats time until reset (`3d 4h`, `2h 48m`, `35m`), or local `HH:MM` once passed. */
export function formatResetsIn(resetTime: Timestamp | undefined, nowMs = Date.now()): string {
  if (!resetTime) return "";
  const resetMs = timestampMs(resetTime);
  const diffMs = resetMs - nowMs;
  if (diffMs <= 0) {
    const d = new Date(resetMs);
    return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }
  const totalMins = Math.max(1, Math.floor(diffMs / 60_000));
  const days = Math.floor(totalMins / 1440);
  const hours = Math.floor((totalMins % 1440) / 60);
  const mins = totalMins % 60;
  if (days >= 1) return hours > 0 ? `${days}d ${hours}h` : `${days}d`;
  if (hours >= 1) return mins > 0 ? `${hours}h ${mins}m` : `${hours}h`;
  return `${mins}m`;
}

function formatWindowDuration(mins: number): string {
  if (mins <= 0) return "";
  if (Math.abs(mins - 300) <= 1) return "5 小时";
  if (Math.abs(mins - 10080) <= 1) return "每周";
  if (mins >= 1440 && mins % 1440 === 0) return mins === 1440 ? "每日" : `${mins / 1440} 天`;
  if (mins >= 60 && mins % 60 === 0) return `${mins / 60} 小时`;
  return `${mins} 分钟`;
}

/** Human label for a rate-limit window: combines name and duration when both are set. */
export function formatWindowLabel(window: RateLimitWindow): string {
  const duration = formatWindowDuration(window.windowMinutes);
  if (window.name && duration) return `${window.name} · ${duration}`;
  return window.name || duration || window.id;
}

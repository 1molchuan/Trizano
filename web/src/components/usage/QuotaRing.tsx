import { useMemo, useState } from "react";

import { RateLimitStatus } from "@trizano/proto/node/v1/usage";

import { agentBrandColor } from "~/components/AgentIcon";
import { PopoverTrigger } from "~/components/ui/popover";
import { Tooltip, TooltipPopup, TooltipTrigger } from "~/components/ui/tooltip";
import { RateLimitsPopover, useRateLimitsState } from "~/components/usage/RateLimits";
import {
  agentLabel,
  formatResetsIn,
  ringQuota,
  selectRingAccounts,
  type RateLimitAccount,
  type RingQuota,
} from "~/lib/rateLimits";
import { cn } from "~/lib/utils";

const RING_BG = "#1c1c1e";
const RING_MUTED = "#9ca3af";

const RING_LAYOUTS: Record<number, { radii: readonly number[]; strokeWidth: number }> = {
  1: { radii: [10.5], strokeWidth: 3.2 },
  2: { radii: [11.2, 7.2], strokeWidth: 2.8 },
  3: { radii: [12.0, 8.4, 4.8], strokeWidth: 2.6 },
};

function ringColor(agent: string): string {
  return agentBrandColor(agent) ?? RING_MUTED;
}

/** Concentric quota ring button showing up to 3 accounts with hover breakdown and popover details. */
export function QuotaRing({
  size = 26,
  side = "bottom",
  align = "end",
  className,
}: {
  size?: number;
  side?: "top" | "bottom";
  align?: "start" | "end";
  className?: string;
}) {
  const { accounts, nowMs, tickNow, refreshing, refresh } = useRateLimitsState();
  const [open, setOpen] = useState(false);
  const ringEntries = useMemo(() => {
    const out: { account: RateLimitAccount; quota: RingQuota }[] = [];
    for (const account of accounts) {
      const quota = ringQuota(account.limits.windows);
      if (quota) out.push({ account, quota });
    }
    return out;
  }, [accounts]);
  const rings = useMemo(() => selectRingAccounts(accounts, 3), [accounts]);

  if (ringEntries.length === 0) return null;

  const quotaByKey = new Map(ringEntries.map((e) => [e.account.key, e.quota]));
  const layout = RING_LAYOUTS[rings.length]!;
  const extraCount = ringEntries.length - rings.length;
  // Red takes precedence (rate-limit error or all groups >=95%); amber for partial group exhaustion (>=95%).
  let alertTone: "error" | "warn" | null = null;
  for (const { account: acc, quota } of ringEntries) {
    if (acc.limits.status === RateLimitStatus.ERROR || quota.allExhausted) {
      alertTone = "error";
      break;
    }
    if (quota.partialExhausted) alertTone = "warn";
  }
  const compact = size <= 18;

  return (
    <RateLimitsPopover
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) tickNow();
      }}
      side={side}
      align={align}
      accounts={accounts}
      nowMs={nowMs}
      refreshing={refreshing}
      onRefresh={() => void refresh()}
      trigger={
        <Tooltip disabled={open}>
          <TooltipTrigger
            render={
              <PopoverTrigger
                aria-label="查看账号额度"
                data-drag-region="false"
                className={cn(
                  "relative inline-flex shrink-0 cursor-pointer items-center justify-center rounded-full outline-none transition-opacity hover:opacity-90 focus-visible:ring-2 focus-visible:ring-ring data-popup-open:opacity-90",
                  className,
                )}
              />
            }
          >
            <span className="relative inline-flex shrink-0 items-center justify-center" style={{ width: size, height: size }}>
              <svg viewBox="0 0 32 32" width={size} height={size} aria-hidden="true">
                <circle cx="16" cy="16" r="16" fill={RING_BG} />
                <g transform="rotate(-90 16 16)">
                  {rings.map((acc, i) => {
                    const r = layout.radii[i]!;
                    const color = ringColor(acc.limits.agent);
                    const pct = Math.max(0, Math.min(100, quotaByKey.get(acc.key)!.usedPercent));
                    const circumference = 2 * Math.PI * r;
                    return (
                      <g key={acc.key}>
                        <circle
                          cx="16"
                          cy="16"
                          r={r}
                          fill="none"
                          stroke={color}
                          strokeOpacity={0.24}
                          strokeWidth={layout.strokeWidth}
                        />
                        {pct > 0 && (
                          <circle
                            cx="16"
                            cy="16"
                            r={r}
                            fill="none"
                            stroke={color}
                            strokeWidth={layout.strokeWidth}
                            strokeLinecap="round"
                            strokeDasharray={circumference}
                            strokeDashoffset={circumference * (1 - pct / 100)}
                          />
                        )}
                      </g>
                    );
                  })}
                </g>
              </svg>
              {alertTone && (
                <span
                  aria-label={alertTone === "error" ? "额度告警" : "部分模型额度用尽"}
                  className={cn(
                    "pointer-events-none absolute rounded-full ring-1 ring-background",
                    alertTone === "error" ? "bg-destructive" : "bg-amber-500 dark:bg-amber-300",
                    compact ? "-top-0.5 -right-0.5 size-1.5" : "-top-0.5 -right-0.5 size-2",
                  )}
                />
              )}
              {extraCount > 0 && (
                <span
                  className={cn(
                    "pointer-events-none absolute rounded-full bg-popover px-0.5 font-semibold text-popover-foreground leading-none tabular-nums ring-1 ring-border",
                    compact ? "-right-1 -bottom-0.5 text-[7px]" : "-right-1 -bottom-0.5 text-[8px]",
                  )}
                >
                  +{extraCount}
                </span>
              )}
            </span>
          </TooltipTrigger>
          <TooltipPopup side={side} className="max-w-80">
            <div className="flex flex-col gap-1 py-0.5">
              {ringEntries.flatMap(({ account: acc, quota }) => {
                const name = acc.limits.accountLabel || agentLabel(acc.limits.agent);
                return quota.groups.map((group) => {
                  const groupLabel = quota.groups.length > 1 ? group.name || "总额度" : "";
                  const label = groupLabel ? `${name} · ${groupLabel}` : name;
                  const pct = Math.round(group.window.usedPercent);
                  const reset = formatResetsIn(group.window.resetTime, nowMs);
                  return (
                    <div key={`${acc.key}\0${group.name}`} className="flex items-center gap-1.5 whitespace-nowrap tabular-nums">
                      <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: ringColor(acc.limits.agent) }} />
                      <span className="min-w-0 truncate text-popover-foreground">{label}</span>
                      <span
                        className={cn(
                          "ms-auto shrink-0 font-medium",
                          group.window.usedPercent >= 95 ? "text-destructive" : group.window.usedPercent >= 80 && "text-warning-foreground",
                        )}
                      >
                        {pct}%
                      </span>
                      {reset && <span className="shrink-0 text-muted-foreground">{reset}</span>}
                    </div>
                  );
                });
              })}
            </div>
          </TooltipPopup>
        </Tooltip>
      }
    />
  );
}

/** Mini quota ring for the IDE workbench status bar, opening the same popover. */
export function StatusBarRateLimits() {
  return (
    <QuotaRing
      size={16}
      side="top"
      align="end"
      className="h-full rounded-none px-1.5 hover:bg-accent hover:opacity-100 data-popup-open:bg-accent data-popup-open:opacity-100"
    />
  );
}

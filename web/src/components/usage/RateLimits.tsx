import { AlertTriangleIcon, RefreshCwIcon } from "lucide-react";
import { useEffect, useMemo, useState, type ReactElement } from "react";

import { RateLimitStatus, type RateLimitWindow } from "@molchuan/proto/node/v1/usage";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { Hint } from "~/components/ui/hint";
import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import { formatRelativeTime } from "~/lib/format";
import {
  agentLabel,
  computePace,
  formatResetsIn,
  formatWindowLabel,
  mergeRateLimits,
  selectBarAccounts,
  tightestWindow,
  type RateLimitAccount,
} from "~/lib/rateLimits";
import { cn } from "~/lib/utils";
import { useAppStore } from "~/state/store";
import { refreshRateLimits } from "~/state/sync";

function useRateLimitsState() {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    const id = setInterval(() => setNowMs(Date.now()), 60_000);
    return () => clearInterval(id);
  }, []);

  const accounts = useMemo(() => mergeRateLimits(nodes, nodeOrder, nowMs), [nodes, nodeOrder, nowMs]);
  const barAccounts = useMemo(() => selectBarAccounts(accounts), [accounts]);

  const refresh = async () => {
    if (refreshing) return;
    setRefreshing(true);
    try {
      await refreshRateLimits();
    } finally {
      setNowMs(Date.now());
      setRefreshing(false);
    }
  };

  return { accounts, barAccounts, nowMs, tickNow: () => setNowMs(Date.now()), refreshing, refresh };
}

/** Two-segment pace bar: splits the track with a 2px gap at the elapsed share of the window. */
export function PaceBar({
  window: win,
  nowMs,
  height = 4,
  className,
}: {
  window: RateLimitWindow;
  nowMs: number;
  height?: number;
  className?: string;
}) {
  const pace = computePace(win, nowMs);
  const fill = pace.warn ? "bg-warning" : "bg-foreground/60";
  const split = pace.expectedPercent !== null && pace.expectedPercent > 0 && pace.expectedPercent < 100;

  if (!split) {
    return (
      <div className={cn("w-full overflow-hidden rounded-full bg-foreground/[0.10]", className)} style={{ height }}>
        <div className={cn("h-full rounded-full", fill)} style={{ width: `${pace.usedPercent}%` }} />
      </div>
    );
  }

  const expected = pace.expectedPercent!;
  const leftFill = Math.min(100, (pace.usedPercent / expected) * 100);
  const rightFill = pace.usedPercent > expected ? Math.min(100, ((pace.usedPercent - expected) / (100 - expected)) * 100) : 0;

  return (
    <div className={cn("flex w-full gap-[2px] overflow-hidden rounded-full", className)} style={{ height }}>
      <div className="h-full overflow-hidden bg-foreground/[0.10]" style={{ flexGrow: expected, flexBasis: 0 }}>
        {leftFill > 0 && <div className={cn("h-full", fill)} style={{ width: `${leftFill}%` }} />}
      </div>
      <div className="h-full overflow-hidden bg-foreground/[0.03]" style={{ flexGrow: 100 - expected, flexBasis: 0 }}>
        {rightFill > 0 && <div className={cn("h-full", fill)} style={{ width: `${rightFill}%` }} />}
      </div>
    </div>
  );
}

/** Full quota card for one deduplicated account, shared by the popover and the usage page. */
export function RateLimitAccountCard({
  account,
  nowMs,
  className,
}: {
  account: RateLimitAccount;
  nowMs: number;
  className?: string;
}) {
  const { limits } = account;
  const title = limits.accountLabel || agentLabel(limits.agent);
  const credits = limits.credits;
  const showCredits = Boolean(credits && (credits.hasCredits || credits.unlimited || credits.balance));

  return (
    <div className={cn("flex flex-col gap-2.5 rounded-lg border border-border bg-card p-3", className)}>
      <div className="flex items-start gap-2">
        <AgentIcon agent={limits.agent} className="mt-0.5 size-4 shrink-0" />
        <div className="min-w-0 flex-1">
          <div className="truncate font-medium text-foreground text-xs" title={title}>
            {title}
          </div>
          <div className="truncate text-[11px] text-muted-foreground">
            {agentLabel(limits.agent)} · {account.nodeTitle}
          </div>
        </div>
        {account.updatedAtMs > 0 && (
          <span className="shrink-0 text-[11px] text-muted-foreground tabular-nums">
            {formatRelativeTime(new Date(account.updatedAtMs), new Date(nowMs))}
          </span>
        )}
      </div>

      {limits.status === RateLimitStatus.ERROR && (
        <div className="flex items-start gap-1.5 rounded-md bg-warning-surface px-2 py-1 text-[11px] text-warning-foreground">
          <AlertTriangleIcon className="mt-0.5 size-3 shrink-0" />
          <span className="min-w-0 break-words">{limits.error || "获取额度失败"}</span>
        </div>
      )}

      {limits.status === RateLimitStatus.USAGE_BILLED && (
        <div className="text-[11px] text-muted-foreground">按量计费</div>
      )}

      {limits.windows.length > 0 && (
        <div className="flex flex-col gap-2">
          {limits.windows.map((win) => {
            const label = formatWindowLabel(win);
            const reset = formatResetsIn(win.resetTime, nowMs);
            return (
              <div key={win.id} className="flex flex-col gap-1">
                <div className="flex items-center gap-2 text-xs">
                  <span className="min-w-0 flex-1 truncate text-muted-foreground" title={label}>
                    {label}
                  </span>
                  <span className={cn("shrink-0 font-medium tabular-nums", win.usedPercent >= 80 ? "text-warning-foreground" : "text-foreground")}>
                    {Math.round(win.usedPercent)}%
                  </span>
                  {reset && <span className="shrink-0 text-[11px] text-muted-foreground tabular-nums">{reset}</span>}
                </div>
                <PaceBar window={win} nowMs={nowMs} height={5} />
              </div>
            );
          })}
        </div>
      )}

      {showCredits && (
        <div className="flex items-center justify-between border-divider border-t pt-1.5 text-[11px]">
          <span className="text-muted-foreground">额外额度</span>
          <span className="font-medium text-foreground tabular-nums">
            {credits!.unlimited ? "不限量" : credits!.balance || "可用"}
          </span>
        </div>
      )}
    </div>
  );
}

function RateLimitsPopover({
  align,
  accounts,
  nowMs,
  onOpen,
  refreshing,
  onRefresh,
  trigger,
}: {
  align: "start" | "end";
  accounts: readonly RateLimitAccount[];
  nowMs: number;
  onOpen: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  trigger: ReactElement;
}) {
  return (
    <Popover onOpenChange={(open) => open && onOpen()}>
      {trigger}
      <PopoverPopup side="top" align={align} className="w-76 [&_[data-slot=popover-viewport]]:p-0">
        <div className="flex flex-col">
          <div className="flex items-center justify-between border-divider border-b px-3 py-2">
            <span className="font-medium text-foreground text-xs">账号额度</span>
            <Button variant="ghost" size="icon-xs" aria-label="刷新额度" disabled={refreshing} onClick={onRefresh}>
              <RefreshCwIcon className={cn("size-3.5", refreshing && "animate-spin")} />
            </Button>
          </div>
          <div className="pane-scroll flex max-h-96 flex-col gap-2 overflow-y-auto p-2.5">
            {accounts.map((acc) => (
              <RateLimitAccountCard key={acc.key} account={acc} nowMs={nowMs} />
            ))}
          </div>
        </div>
      </PopoverPopup>
    </Popover>
  );
}

/** Compact 2-slot pace bar placed above the settings row in the sidebar footer. */
export function SidebarRateLimits() {
  const { accounts, barAccounts, nowMs, tickNow, refreshing, refresh } = useRateLimitsState();
  if (barAccounts.length === 0) return null;

  return (
    <RateLimitsPopover
      align="start"
      accounts={accounts}
      nowMs={nowMs}
      onOpen={tickNow}
      refreshing={refreshing}
      onRefresh={() => void refresh()}
      trigger={
        <PopoverTrigger
          aria-label="查看账号额度"
          className="flex h-7 w-full cursor-pointer items-center gap-3 rounded-lg px-(--sidebar-row-content-inset) outline-none transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-sidebar-accent"
        >
          {barAccounts.map((acc) => {
            const win = tightestWindow(acc.limits.windows)!;
            const pct = Math.round(win.usedPercent);
            return (
              <Hint key={acc.key} label={`${agentLabel(acc.limits.agent)} ${pct}%`}>
                <span className="flex min-w-0 flex-1 items-center gap-1.5">
                  <AgentIcon agent={acc.limits.agent} className="size-3.5 shrink-0" />
                  <PaceBar window={win} nowMs={nowMs} height={4} className="flex-1" />
                </span>
              </Hint>
            );
          })}
        </PopoverTrigger>
      }
    />
  );
}

/** Status bar quota segment with percentage for the IDE workbench, opening the same popover. */
export function StatusBarRateLimits() {
  const { accounts, barAccounts, nowMs, tickNow, refreshing, refresh } = useRateLimitsState();
  if (barAccounts.length === 0) return null;

  return (
    <RateLimitsPopover
      align="end"
      accounts={accounts}
      nowMs={nowMs}
      onOpen={tickNow}
      refreshing={refreshing}
      onRefresh={() => void refresh()}
      trigger={
        <PopoverTrigger
          aria-label="查看账号额度"
          className="flex h-full cursor-pointer items-center gap-2.5 px-1.5 outline-none transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent data-popup-open:text-foreground"
        >
          {barAccounts.map((acc) => {
            const win = tightestWindow(acc.limits.windows)!;
            const pct = Math.round(win.usedPercent);
            return (
              <span key={acc.key} className="flex items-center gap-1.5" title={`${agentLabel(acc.limits.agent)} ${pct}%`}>
                <AgentIcon agent={acc.limits.agent} className="size-3 shrink-0" />
                <PaceBar window={win} nowMs={nowMs} height={4} className="w-10" />
                <span className={cn("tabular-nums", win.usedPercent >= 80 && "text-warning-foreground")}>{pct}%</span>
              </span>
            );
          })}
        </PopoverTrigger>
      }
    />
  );
}

/** Top account-quota section for the usage statistics page. */
export function UsageRateLimitsSection() {
  const { accounts, nowMs, refreshing, refresh } = useRateLimitsState();
  if (accounts.length === 0) return null;

  return (
    <section className="flex flex-col gap-2.5">
      <div className="flex items-center justify-between">
        <h2 className="font-medium text-sm">账号额度</h2>
        <Button variant="ghost" size="icon-xs" aria-label="刷新额度" disabled={refreshing} onClick={() => void refresh()}>
          <RefreshCwIcon className={cn("size-3.5", refreshing && "animate-spin")} />
        </Button>
      </div>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {accounts.map((acc) => (
          <RateLimitAccountCard key={acc.key} account={acc} nowMs={nowMs} className="surface-card rounded-card p-3.5" />
        ))}
      </div>
    </section>
  );
}

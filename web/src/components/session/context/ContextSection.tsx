import type { SlashCommand } from "@trizano/proto/node/v1/agent";
import { SessionState } from "@trizano/proto/node/v1/session";

import { cacheHitPercent, formatTps } from "~/components/session/composer/TelemetryBar";
import { Button } from "~/components/ui/button";
import { breakdown } from "~/lib/contextCategories";
import { formatTokens } from "~/lib/format";

import { ContextBar } from "./ContextBar";
import { ContextLegend } from "./ContextLegend";
import { Section, type ContextScope } from "./ContextPopover";

/** Context window usage: stacked bar, category breakdown, cache hit, tok/s and /compact. */
export function ContextSection({ at, commands, onSend }: { at: ContextScope; commands: SlashCommand[]; onSend: (text: string) => void }) {
  const usage = at.session.context;
  if (!usage?.windowTokens) return null;

  const size = Number(usage.windowTokens);
  const used = Number(usage.usedTokens);
  const pct = Math.min(100, Math.round((used / size) * 100));
  const parts = usage.categories.length > 0 ? breakdown(usage) : undefined;
  const cacheHit = cacheHitPercent(usage);
  const tps = usage.lastTokensPerSec > 0 ? formatTps(usage.lastTokensPerSec) : undefined;
  const canCompact = commands.some((c) => c.name === "compact");

  return (
    <Section
      title="上下文"
      trailing={
        <span className="text-foreground text-xs tabular-nums">
          已使用 {pct}% · {formatTokens(used)} / {formatTokens(size)}
        </span>
      }
    >
      <ContextBar segments={parts ? [...parts.used, ...parts.buffer] : [{ id: "used", share: used / size, color: "var(--ctx-messages)" }]} />
      {parts && <ContextLegend parts={parts} />}
      {(cacheHit !== undefined || tps || canCompact) && (
        <div className="mt-2 flex items-center gap-2 px-2 text-muted-foreground text-xs tabular-nums">
          {cacheHit !== undefined && (
            <span>
              缓存命中 <strong className="font-semibold text-foreground">{cacheHit}%</strong>
            </span>
          )}
          {cacheHit !== undefined && tps && <span aria-hidden>·</span>}
          {tps && <span className="font-medium text-foreground">{tps}</span>}
          {canCompact && (
            <Button
              size="xs"
              variant="outline"
              className="ms-auto h-6 px-2 text-[11px]"
              disabled={at.session.state === SessionState.RUNNING}
              onClick={() => {
                onSend("/compact");
                at.close();
              }}
            >
              压缩上下文
            </Button>
          )}
        </div>
      )}
    </Section>
  );
}

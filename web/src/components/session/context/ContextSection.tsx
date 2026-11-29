import type { SlashCommand } from "@molchuan/proto/node/v1/agent";
import { SessionState } from "@molchuan/proto/node/v1/session";

import { Button } from "~/components/ui/button";
import { breakdown } from "~/lib/contextCategories";
import { formatPercent, formatTokens } from "~/lib/format";

import { ContextBar } from "./ContextBar";
import { ContextLegend } from "./ContextLegend";
import type { ContextScope } from "./ContextPopover";

/** How full the window is, how it is spent when the agent says, and what the session cost. */
export function ContextSection({ at, commands, onSend }: { at: ContextScope; commands: SlashCommand[]; onSend: (text: string) => void }) {
  const usage = at.session.context;
  if (!usage?.windowTokens) return <p className="px-2.5 py-1 text-muted-foreground text-sm">智能体还没有报告上下文用量</p>;

  const size = Number(usage.windowTokens);
  const used = Number(usage.usedTokens);
  const parts = usage.categories.length > 0 ? breakdown(usage) : undefined;
  return (
    <>
      <div className="flex items-baseline justify-between px-2.5 text-[15px]">
        <span className="font-medium">已使用 {formatPercent(used / size)}</span>
        <span className="text-subtle tabular-nums">
          {formatTokens(used)} / {formatTokens(size)}
        </span>
      </div>
      <ContextBar segments={parts ? [...parts.used, ...parts.buffer] : [{ id: "used", share: used / size, color: "var(--ctx-messages)" }]} />
      {parts && <ContextLegend at={at} parts={parts} />}
      {usage.costUsd > 0 && <p className="mt-2 px-2.5 text-muted-foreground text-xs">本会话花费 ${usage.costUsd.toFixed(2)}</p>}
      {commands.some((c) => c.name === "compact") && (
        <Button
          size="xs"
          variant="outline"
          className="mx-2.5 mt-3"
          disabled={at.session.state === SessionState.RUNNING}
          onClick={() => {
            onSend("/compact");
            at.close();
          }}
        >
          压缩上下文
        </Button>
      )}
    </>
  );
}

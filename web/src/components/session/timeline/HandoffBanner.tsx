import { Link } from "@tanstack/react-router";
import { ArrowRightIcon, ChevronDownIcon, ExternalLinkIcon } from "lucide-react";
import { useState } from "react";

import type { SessionHandoff } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { cn } from "~/lib/utils";
import { sessionIdOf } from "~/state/store";

/** Collapsible divider shown at the top of a session created via Context Handoff. */
export function HandoffBanner({ nodeId, handoff }: { nodeId: string; handoff: SessionHandoff }) {
  const [open, setOpen] = useState(false);
  const srcNode = handoff.sourceNodeId || nodeId;
  const srcId = sessionIdOf(handoff.sourceSession);

  return (
    <div className="mb-5 flex flex-col items-center">
      <div className="w-full max-w-2xl rounded-xl border border-border/80 bg-card/70 px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
            <AgentIcon agent={handoff.sourceAgent} className="size-3.5" />
            <span>{handoff.sourceAgent}</span>
            <ArrowRightIcon className="size-3 text-muted-foreground" />
            <AgentIcon agent={handoff.targetAgent} className="size-3.5" />
            <span>{handoff.targetAgent}</span>
          </span>
          <span className="text-muted-foreground">
            已交接第 {handoff.cutoffTurn}/{handoff.sourceTotalTurns} 轮上下文（携带 {handoff.includedTurns} 轮
            {handoff.omittedTurns > 0 ? `，索引省略 ${handoff.omittedTurns} 轮` : ""}）
          </span>
          <span className="ms-auto flex items-center gap-2">
            {srcId && (
              <Link
                to="/s/$node/$session"
                params={{ node: srcNode, session: srcId }}
                className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-primary hover:bg-accent"
              >
                <ExternalLinkIcon className="size-3" />
                源会话
              </Link>
            )}
            {handoff.preview && (
              <button
                type="button"
                aria-expanded={open}
                onClick={() => setOpen((v) => !v)}
                className="inline-flex cursor-pointer items-center gap-0.5 rounded px-1.5 py-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                预览上下文
                <ChevronDownIcon className={cn("size-3 transition-transform", !open && "-rotate-90")} />
              </button>
            )}
          </span>
        </div>
        {open && handoff.preview && (
          <pre className="pane-scroll mt-2.5 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-lg border border-divider bg-background/80 p-2.5 font-mono text-[11px] text-muted-foreground leading-relaxed">
            {handoff.preview}
          </pre>
        )}
      </div>
    </div>
  );
}

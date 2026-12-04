import { ArrowRightIcon, GitForkIcon } from "lucide-react";
import { Fragment, useState } from "react";

import type { DiscussionGraph } from "@molchuan/proto/node/v1/item";

import { Button } from "~/components/ui/button";
import { cn } from "~/lib/utils";

import { DiscussionGraphDialog } from "./DiscussionGraphDialog";

/**
 * Collapsed discussion tree card placed at the start of a discussion run.
 * Shows stage pills (highlighting the active stage), stage/entry counts,
 * and opens the full interactive tree in a dialog.
 */
export function DiscussionGraphCard({ graph }: { graph: DiscussionGraph }) {
  const [open, setOpen] = useState(false);
  const hasActive = graph.activeStage >= 0 && graph.activeStage < graph.stages.length;

  return (
    <>
      <div className="rounded-card border border-border/75 bg-card/55 px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
            <GitForkIcon className="size-3.5 shrink-0 text-clay" />
            <span>讨论树</span>
          </span>
          <span className="text-[11px] text-muted-foreground tabular-nums">
            {graph.stages.length} 个阶段 · {graph.entryCount} 条发言
          </span>
          <Button
            type="button"
            variant="outline"
            size="chip"
            onClick={() => setOpen(true)}
            className="ms-auto gap-1 border-clay/35 text-clay hover:bg-clay/10"
          >
            <span>查看讨论树</span>
          </Button>
        </div>

        {graph.stages.length > 0 && (
          <div className="mt-2 flex items-center gap-1 overflow-x-auto pb-0.5">
            {graph.stages.map((stage, idx) => {
              const active = hasActive && idx === graph.activeStage;
              const completed = !hasActive || idx < graph.activeStage;
              return (
                <Fragment key={`${idx}:${stage}`}>
                  {idx > 0 && <ArrowRightIcon className="size-3 shrink-0 text-muted-foreground/50" aria-hidden />}
                  <span
                    className={cn(
                      "inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border px-2.5 py-0.5 text-[11px]",
                      active
                        ? "border-clay/50 bg-clay/12 font-medium text-clay"
                        : completed
                          ? "border-border/80 bg-background/70 text-foreground"
                          : "border-border/60 bg-background/40 text-muted-foreground",
                    )}
                  >
                    {active && <span className="size-1.5 shrink-0 rounded-full bg-clay status-pulse" />}
                    <span>{stage}</span>
                  </span>
                </Fragment>
              );
            })}
          </div>
        )}
      </div>

      <DiscussionGraphDialog open={open} onOpenChange={setOpen} graph={graph} />
    </>
  );
}

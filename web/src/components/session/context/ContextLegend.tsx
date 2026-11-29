import { ChevronRightIcon } from "lucide-react";
import { useState } from "react";

import { Hint } from "~/components/ui/hint";
import type { Breakdown, CategoryRow } from "~/lib/contextCategories";
import { formatPercent, formatTokens } from "~/lib/format";
import { cn } from "~/lib/utils";
import { panes } from "~/state/panes";

import { baseName, inWorkspace, type ContextScope } from "./ContextPopover";

/** A row per category in two groups, what is used and what is held back or free, then the countable ones to unfold. */
export function ContextLegend({ at, parts }: { at: ContextScope; parts: Breakdown }) {
  return (
    <>
      <div className="mt-2">
        {parts.used.map((r) => (
          <LegendRow key={r.id} row={r} />
        ))}
      </div>
      <div className="mt-3">
        {[...parts.buffer, ...parts.free].map((r) => (
          <LegendRow key={r.id} row={r} />
        ))}
      </div>
      {parts.counted.length > 0 && (
        <div className="mt-3">
          {parts.counted.map((r) => (
            <CountedRow key={r.id} at={at} row={r} />
          ))}
        </div>
      )}
    </>
  );
}

function LegendRow({ row }: { row: CategoryRow }) {
  const name = <span className={cn("truncate text-foreground/80", row.hint && "underline decoration-dotted underline-offset-4")}>{row.title}</span>;
  return (
    <div className="grid h-[30px] grid-cols-[10px_1fr_auto_56px] items-center gap-3 px-2.5 text-[15px]">
      <span className="size-2.5 rounded-[2px]" style={{ background: row.color }} />
      <span className="flex min-w-0">
        <Hint label={row.hint}>{name}</Hint>
      </span>
      <span className="text-end text-subtle tabular-nums">{formatTokens(row.tokens)}</span>
      <span className="text-end text-subtle tabular-nums">{formatPercent(row.share)}</span>
    </div>
  );
}

/** "MCP工具 117"; memory files unfold into their files, those in the workspace open in the files pane. */
function CountedRow({ at, row }: { at: ContextScope; row: CategoryRow }) {
  const [open, setOpen] = useState(false);
  const unfolds = row.files.length > 0;
  return (
    <>
      <button
        type="button"
        disabled={!unfolds}
        aria-expanded={unfolds ? open : undefined}
        onClick={() => setOpen(!open)}
        className="flex h-[30px] w-full items-center gap-1.5 rounded-lg px-2.5 text-[15px] text-foreground/80 outline-none enabled:hover:bg-accent focus-visible:bg-accent"
      >
        <ChevronRightIcon className={cn("size-3.5 shrink-0 text-subtle transition-transform", open && "rotate-90", !unfolds && "invisible")} />
        <span className="truncate">{row.title}</span>
        <span className="ms-auto text-subtle tabular-nums">{row.count}</span>
      </button>
      {open &&
        row.files.map((f) => {
          const relative = inWorkspace(f.path, at.root);
          return (
            <button
              key={f.path}
              type="button"
              title={f.path}
              disabled={relative === null}
              onClick={() => {
                panes.openFile(at.scope, at.wsKey, relative!);
                at.close();
              }}
              className="flex h-7 w-full items-center gap-2 rounded-lg ps-[26px] pe-2.5 text-[13px] text-foreground/80 outline-none enabled:hover:bg-accent focus-visible:bg-accent"
            >
              <span className="truncate">{baseName(f.path)}</span>
              <span className="ms-auto text-subtle tabular-nums">{formatTokens(f.tokens)}</span>
            </button>
          );
        })}
    </>
  );
}

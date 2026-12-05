import { ChevronRightIcon } from "lucide-react";
import { useState } from "react";

import { Hint } from "~/components/ui/hint";
import type { Breakdown, CategoryRow } from "~/lib/contextCategories";
import { formatTokens } from "~/lib/format";
import { cn } from "~/lib/utils";

import { baseName, type ContextScope } from "./ContextPopover";

/** Compact 2-column legend of used and buffer/free context categories. */
export function ContextLegend({ parts }: { parts: Breakdown }) {
  const rows = [...parts.used, ...parts.buffer];
  if (rows.length === 0) return null;
  return (
    <div className="mt-2 grid grid-cols-2 gap-x-3 gap-y-1 px-2 text-xs tabular-nums">
      {rows.map((r) => (
        <LegendCell key={r.id} row={r} />
      ))}
    </div>
  );
}

function LegendCell({ row }: { row: CategoryRow }) {
  const name = (
    <span className={cn("truncate text-foreground/80", row.hint && "underline decoration-dotted underline-offset-4")}>
      {row.title}
    </span>
  );
  return (
    <div className="flex min-w-0 items-center gap-1.5">
      <span className="size-2 shrink-0 rounded-[2px]" style={{ background: row.color }} />
      <span className="flex min-w-0 flex-1">
        <Hint label={row.hint}>{name}</Hint>
      </span>
      <span className="shrink-0 text-muted-foreground">{formatTokens(row.tokens)}</span>
    </div>
  );
}

/** Counted context source row (skills, MCP, memory files); rows with files expand to open them. */
export function CountedRow({ at, row }: { at: ContextScope; row: CategoryRow }) {
  const [open, setOpen] = useState(false);
  const unfolds = row.files.length > 0;
  return (
    <>
      <button
        type="button"
        disabled={!unfolds}
        aria-expanded={unfolds ? open : undefined}
        onClick={() => setOpen(!open)}
        className="flex h-7 w-full items-center gap-1.5 rounded-md px-2 text-foreground/85 text-xs outline-none enabled:cursor-pointer enabled:hover:bg-accent focus-visible:bg-accent"
      >
        <span className="truncate">{row.title}</span>
        <span className="ms-auto text-muted-foreground tabular-nums">{row.count}</span>
        {unfolds && (
          <ChevronRightIcon className={cn("size-3.5 shrink-0 text-subtle transition-transform", open && "rotate-90")} />
        )}
      </button>
      {open &&
        row.files.map((f) => (
          <button
            key={f.path}
            type="button"
            title={f.path}
            onClick={() => {
              at.openFile(f.path);
              at.close();
            }}
            className="flex h-6 w-full cursor-pointer items-center gap-2 rounded-md ps-5 pe-2 text-foreground/80 text-xs outline-none hover:bg-accent focus-visible:bg-accent"
          >
            <span className="truncate">{baseName(f.path)}</span>
            <span className="ms-auto text-subtle tabular-nums">{formatTokens(f.tokens)}</span>
          </button>
        ))}
    </>
  );
}

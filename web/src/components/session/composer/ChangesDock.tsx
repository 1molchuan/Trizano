import { FileDiffIcon } from "lucide-react";

import type { Item } from "@molchuan/proto/node/v1/item";
import type { FileChangeTotals } from "@molchuan/proto/node/v1/session";

import { cn } from "~/lib/utils";
import { changesOf, sumStats } from "~/lib/workLog";

export interface SessionChangeSummary {
  files: number;
  adds: number;
  dels: number;
  latestFile: string;
}

/** Sums distinct edited files and unified diff +/- counts across a session's timeline items, and the earlier ones not loaded. */
export function summarizeSessionChanges(items: Item[] | undefined, earlier?: FileChangeTotals): SessionChangeSummary {
  const paths = new Set<string>(earlier?.paths);
  let adds = earlier?.additions ?? 0;
  let dels = earlier?.deletions ?? 0;
  let latestFile = earlier?.paths.at(-1) ?? "";
  for (const it of items ?? []) {
    if (it.body.case !== "tool") continue;
    const changes = changesOf(it.body.value);
    if (changes.length === 0) continue;
    const stat = sumStats(changes);
    adds += stat.adds;
    dels += stat.dels;
    for (const ch of changes) {
      if (ch.path) {
        paths.add(ch.path);
        latestFile = ch.path;
      }
    }
  }
  return { files: paths.size, adds, dels, latestFile };
}

/** Floating capsule docked above the composer summarizing live session edits; clicking opens Diff. */
export function ChangesDock({
  items,
  earlier,
  running,
  onOpenDiff,
}: {
  items: Item[] | undefined;
  earlier: FileChangeTotals | undefined;
  running: boolean;
  onOpenDiff: () => void;
}) {
  const summary = summarizeSessionChanges(items, earlier);
  if (summary.files === 0) return null;
  const base = summary.latestFile.split(/[/\\]/).findLast(Boolean) ?? summary.latestFile;

  return (
    <div className="mb-1.5 flex justify-start">
      <button
        type="button"
        onClick={onOpenDiff}
        title={`在差异窗格查看全部 ${summary.files} 个文件的改动`}
        className={cn(
          "glass-surface inline-flex cursor-pointer items-center gap-2 rounded-full border border-border/80 px-3 py-1 text-xs shadow-panel-sm transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        )}
      >
        <span className={cn("size-1.5 rounded-full", running ? "bg-clay status-pulse" : "bg-success")} />
        <FileDiffIcon className="size-3.5 shrink-0 text-muted-foreground" />
        <span className="font-medium text-foreground tabular-nums">{summary.files} 个文件变更</span>
        {(summary.adds > 0 || summary.dels > 0) && (
          <span className="flex items-center gap-1 font-mono text-[11px] tabular-nums">
            {summary.adds > 0 && <span className="text-diff-addition-foreground">+{summary.adds}</span>}
            {summary.dels > 0 && <span className="text-diff-deletion-foreground">-{summary.dels}</span>}
          </span>
        )}
        {base && <span className="hidden max-w-44 truncate text-muted-foreground sm:inline">· {base}</span>}
      </button>
    </div>
  );
}

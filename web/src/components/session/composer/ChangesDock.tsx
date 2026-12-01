import { FileDiffIcon } from "lucide-react";
import { useState } from "react";

import type { Item } from "@molchuan/proto/node/v1/item";
import type { FileChangeTotals } from "@molchuan/proto/node/v1/session";

import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import { fileIcon } from "~/lib/fileIcon";
import { cn } from "~/lib/utils";
import { changesOf, diffStat, sumStats } from "~/lib/workLog";

export interface ChangedFile {
  path: string;
  adds: number;
  dels: number;
}

/**
 * Each file the session changed, the one changed last first, with the lines
 * its loaded changes add and remove. Files changed only in the earlier turns
 * not loaded come after, latest first, with no counts (0 and 0).
 */
export function sessionChangedFiles(items: Item[] | undefined, earlier?: FileChangeTotals): ChangedFile[] {
  const files = new Map<string, ChangedFile>();
  for (const it of items ?? []) {
    if (it.body.case !== "tool") continue;
    for (const ch of changesOf(it.body.value)) {
      if (!ch.path) continue;
      const { adds, dels } = diffStat(ch.unifiedDiff);
      const was = files.get(ch.path);
      // Deleted and set again, so the map's order is the order of the last change.
      files.delete(ch.path);
      files.set(ch.path, { path: ch.path, adds: (was?.adds ?? 0) + adds, dels: (was?.dels ?? 0) + dels });
    }
  }
  const loaded = [...files.values()].reverse();
  const older = (earlier?.paths ?? []).filter((p) => !files.has(p)).reverse();
  return [...loaded, ...older.map((path) => ({ path, adds: 0, dels: 0 }))];
}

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

function Stat({ adds, dels }: { adds: number; dels: number }) {
  if (adds === 0 && dels === 0) return null;
  return (
    <span className="flex shrink-0 items-center gap-1 font-mono text-[11px] tabular-nums">
      {adds > 0 && <span className="text-diff-addition-foreground">+{adds}</span>}
      {dels > 0 && <span className="text-diff-deletion-foreground">-{dels}</span>}
    </span>
  );
}

/**
 * Floating capsule docked above the composer summarizing live session edits.
 * Hovering it, or reaching it with the keyboard, lists the files above it;
 * clicking the capsule opens the diff pane, clicking a file opens it at that file.
 */
export function ChangesDock({
  items,
  earlier,
  running,
  onOpenDiff,
}: {
  items: Item[] | undefined;
  earlier: FileChangeTotals | undefined;
  running: boolean;
  onOpenDiff: (path?: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const summary = summarizeSessionChanges(items, earlier);
  if (summary.files === 0) return null;
  const base = summary.latestFile.split(/[/\\]/).findLast(Boolean) ?? summary.latestFile;
  const show = (path?: string) => {
    setOpen(false);
    onOpenDiff(path);
  };

  return (
    <div className="mb-1.5 flex justify-start">
      {/* A press opens the diff instead of toggling the list, which hover and focus show. */}
      <Popover open={open} onOpenChange={(next, d) => d.reason !== "trigger-press" && setOpen(next)}>
        <PopoverTrigger
          openOnHover
          delay={250}
          closeDelay={150}
          aria-label={`在差异窗格查看全部 ${summary.files} 个文件的改动`}
          onClick={() => show()}
          onFocus={(e) => e.currentTarget.matches(":focus-visible") && setOpen(true)}
          className="glass-surface inline-flex cursor-pointer items-center gap-2 rounded-full border border-border/80 px-3 py-1 text-xs shadow-panel-sm transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent"
        >
          <span className={cn("size-1.5 rounded-full", running ? "bg-clay status-pulse" : "bg-success")} />
          <FileDiffIcon className="size-3.5 shrink-0 text-muted-foreground" />
          <span className="font-medium text-foreground tabular-nums">{summary.files} 个文件变更</span>
          <Stat adds={summary.adds} dels={summary.dels} />
          {base && <span className="hidden max-w-44 truncate text-muted-foreground sm:inline">· {base}</span>}
        </PopoverTrigger>
        <PopoverPopup side="top" align="start" tooltipStyle className="w-80 max-w-[calc(100vw-2rem)]">
          <ChangedFileList files={sessionChangedFiles(items, earlier)} onOpen={show} />
        </PopoverPopup>
      </Popover>
    </div>
  );
}

/** The changed files, each its name, then its folder dimmed and cut from the start, then its counts. */
function ChangedFileList({ files, onOpen }: { files: ChangedFile[]; onOpen: (path: string) => void }) {
  return (
    <div className="-mx-1 flex flex-col">
      <p className="px-1.5 pt-0.5 pb-1 text-muted-foreground">点击文件查看它的差异</p>
      <ul aria-label="变更的文件" className="flex max-h-72 flex-col overflow-y-auto">
        {files.map((f) => {
          const cut = f.path.search(/[^/\\]*$/);
          const name = f.path.slice(cut);
          const dir = f.path.slice(0, cut).replace(/[/\\]$/, "");
          const Icon = fileIcon(name);
          return (
            <li key={f.path}>
              <button
                type="button"
                title={f.path}
                onClick={() => onOpen(f.path)}
                className="flex w-full cursor-pointer items-center gap-2 rounded-md px-1.5 py-1 text-left outline-none hover:bg-accent focus-visible:bg-accent"
              >
                <Icon className="size-3.5 shrink-0 text-subtle" />
                <span className="max-w-[60%] shrink-0 truncate text-foreground">{name}</span>
                <span className="min-w-0 flex-1 truncate text-left text-muted-foreground [direction:rtl]">
                  <bdi>{dir}</bdi>
                </span>
                <Stat adds={f.adds} dels={f.dels} />
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

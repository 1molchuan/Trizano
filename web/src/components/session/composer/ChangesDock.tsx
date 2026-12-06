import { CheckIcon, ChevronRightIcon, FileDiffIcon, XIcon } from "lucide-react";
import { useState } from "react";

import type { Item } from "@trizano/proto/node/v1/item";
import { ReviewAvailability, type ReviewFile } from "@trizano/proto/node/v1/review";
import type { FileChangeTotals } from "@trizano/proto/node/v1/session";

import { confirm } from "~/components/ui/confirm";
import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import { fileIcon } from "~/lib/fileIcon";
import { cn } from "~/lib/utils";
import { changesOf, diffStat, sumStats } from "~/lib/workLog";
import { nodeApi } from "~/rpc/client";
import { useReview, type ReviewEntry } from "~/state/review";
import { attempt } from "~/state/toast";

export interface ChangedFile {
  path: string;
  adds: number;
  dels: number;
  /** The loaded tool item that changed the file last; absent for a file changed only in the earlier turns. */
  itemId?: string;
}

/**
 * Each file the session changed, the one changed last first, with the lines
 * its loaded changes add and remove and the item of its last change. Files
 * changed only in the earlier turns not loaded come after, latest first, with
 * no counts (0 and 0) and no item.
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
      files.set(ch.path, { path: ch.path, adds: (was?.adds ?? 0) + adds, dels: (was?.dels ?? 0) + dels, itemId: it.id });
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
      {dels > 0 && <span className="text-diff-deletion-foreground">−{dels}</span>}
    </span>
  );
}

/**
 * Summary bar docked above the composer. When the workspace has files awaiting
 * review, shows the Cursor-style review bar (with expandable file list,
 * review, accept all and reject all); hides when the workspace is TOO_LARGE;
 * otherwise keeps the session's live change capsule.
 */
export function ChangesDock({
  nodeId,
  workspace,
  items,
  earlier,
  running,
  onOpenDiff,
  onShowChange,
  onReview,
}: {
  nodeId: string;
  workspace: string;
  items: Item[] | undefined;
  earlier: FileChangeTotals | undefined;
  running: boolean;
  /** Opens the workspace's uncommitted changes in the Git pane, at path when given. */
  onOpenDiff: (path?: string) => void;
  /** Shows the tool item of a change in the conversation, unfolded to its diff. */
  onShowChange: (itemId: string) => void;
  onReview: (path?: string) => void;
}) {
  const review = useReview(nodeId, workspace);
  if (review?.review?.availability === ReviewAvailability.TOO_LARGE) return null;
  if (review && review.files > 0) {
    return (
      <ReviewSummaryBar
        nodeId={nodeId}
        workspace={workspace}
        review={review}
        running={running}
        onReview={onReview}
      />
    );
  }
  return <SessionChangesBar items={items} earlier={earlier} running={running} onOpenDiff={onOpenDiff} onShowChange={onShowChange} />;
}

/** Accepts every file awaiting review; true when it did. */
export async function acceptAllReview(nodeId: string, workspace: string): Promise<boolean> {
  return (await attempt("全部接受失败", () => nodeApi(nodeId).review.acceptFiles({ workspace, paths: [] }))) !== undefined;
}

/** Rejects every file awaiting review once confirmed; true when it did. */
export async function rejectAllReview(nodeId: string, workspace: string, files: number): Promise<boolean> {
  const ok = await confirm({
    title: `拒绝全部 ${files} 个文件的待审阅改动？`,
    description: "所有待审阅文件将恢复为基线内容，新增的文件将被删除，此操作无法撤销。",
    action: "全部拒绝",
    destructive: true,
  });
  return ok && (await attempt("全部拒绝失败", () => nodeApi(nodeId).review.rejectFiles({ workspace, paths: [] }))) !== undefined;
}

/** The files awaiting review, each its name, then its folder dimmed and cut from the start, then its counts. */
export function ReviewFileList({ files, onOpen, className }: { files: ReviewFile[]; onOpen: (path: string) => void; className?: string }) {
  return (
    <ul aria-label="待审阅文件" className={cn("overflow-y-auto", className)}>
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
              className="flex w-full cursor-pointer items-center gap-2 rounded-md px-1.5 py-1 text-left outline-none transition-colors hover:bg-accent focus-visible:bg-accent"
            >
              <Icon className="size-3.5 shrink-0 text-subtle" />
              <span className="max-w-[60%] shrink-0 truncate text-foreground">{name}</span>
              <span className="min-w-0 flex-1 truncate text-left text-muted-foreground [direction:rtl]">
                <bdi>{dir}</bdi>
              </span>
              {f.binary ? <span className="shrink-0 text-[11px] text-muted-foreground">二进制</span> : <Stat adds={f.added} dels={f.removed} />}
            </button>
          </li>
        );
      })}
    </ul>
  );
}

function ReviewSummaryBar({
  nodeId,
  workspace,
  review,
  running,
  onReview,
}: {
  nodeId: string;
  workspace: string;
  review: ReviewEntry;
  running: boolean;
  onReview: (path?: string) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const [busy, setBusy] = useState(false);
  const files = review.review?.files ?? [];

  const openFile = (path?: string) => {
    setExpanded(false);
    onReview(path);
  };

  const run = async (act: () => Promise<boolean>) => {
    if (busy) return;
    setBusy(true);
    try {
      if (await act()) setExpanded(false);
    } finally {
      setBusy(false);
    }
  };
  const acceptAll = () => run(() => acceptAllReview(nodeId, workspace));
  const rejectAll = () => run(() => rejectAllReview(nodeId, workspace, review.files));

  return (
    <div className="w-full overflow-hidden rounded-xl border border-border/80 bg-card/90 text-xs shadow-panel-sm backdrop-blur-sm">
      {expanded && files.length > 0 && <ReviewFileList files={files} onOpen={openFile} className="max-h-48 border-divider border-b p-1" />}
      <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1 px-2.5 py-1.5">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => files.length > 0 && setExpanded((e) => !e)}
          className="inline-flex min-w-0 cursor-pointer items-center gap-1.5 rounded-md py-0.5 text-left outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        >
          <ChevronRightIcon className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", expanded && "rotate-90")} />
          {running && <span className="size-1.5 shrink-0 rounded-full bg-clay status-pulse" />}
          <span className="whitespace-nowrap font-medium text-foreground tabular-nums">{review.files} 个文件待审阅</span>
          <Stat adds={review.added} dels={review.removed} />
        </button>
        <div className="ms-auto flex shrink-0 items-center gap-1">
          <button
            type="button"
            disabled={busy}
            onClick={() => openFile(files[0]?.path)}
            className="inline-flex h-6 cursor-pointer items-center whitespace-nowrap rounded-md px-2 font-medium text-foreground/85 transition-colors hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
          >
            查看
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void rejectAll()}
            className="inline-flex h-6 cursor-pointer items-center gap-1 whitespace-nowrap rounded-md px-2 font-medium text-diff-deletion-foreground transition-colors hover:bg-diff-deletion disabled:pointer-events-none disabled:opacity-50"
          >
            <XIcon className="size-3" />
            全部拒绝
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void acceptAll()}
            className="inline-flex h-6 cursor-pointer items-center gap-1 whitespace-nowrap rounded-md bg-diff-addition px-2 font-medium text-diff-addition-foreground transition-colors hover:brightness-95 dark:hover:brightness-110 disabled:pointer-events-none disabled:opacity-50"
          >
            <CheckIcon className="size-3" />
            全部接受
          </button>
        </div>
      </div>
    </div>
  );
}

function SessionChangesBar({
  items,
  earlier,
  running,
  onOpenDiff,
  onShowChange,
}: {
  items: Item[] | undefined;
  earlier: FileChangeTotals | undefined;
  running: boolean;
  onOpenDiff: (path?: string) => void;
  onShowChange: (itemId: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const summary = summarizeSessionChanges(items, earlier);
  if (summary.files === 0) return null;
  const base = summary.latestFile.split(/[/\\]/).findLast(Boolean) ?? summary.latestFile;
  // A file shows its last change where it happened: the Git pane has only the
  // workspace's own files, and none of those the session already committed.
  const show = (file?: ChangedFile) => {
    setOpen(false);
    if (file?.itemId) onShowChange(file.itemId);
    else onOpenDiff(file?.path);
  };

  return (
    /* A press opens the diff instead of toggling the list, which hover and focus show. */
    <Popover open={open} onOpenChange={(next, d) => d.reason !== "trigger-press" && setOpen(next)}>
      <PopoverTrigger
        openOnHover
        delay={250}
        closeDelay={150}
        aria-label={`在Git 窗格查看全部 ${summary.files} 个文件的改动`}
        onClick={() => show()}
        onFocus={(e) => e.currentTarget.matches(":focus-visible") && setOpen(true)}
        className="glass-surface inline-flex max-w-full min-w-0 cursor-pointer items-center gap-2 rounded-full border border-border/80 px-3 py-1 text-xs shadow-panel-sm transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent"
      >
        <span className={cn("size-1.5 shrink-0 rounded-full", running ? "bg-clay status-pulse" : "bg-success")} />
        <FileDiffIcon className="size-3.5 shrink-0 text-muted-foreground" />
        <span className="shrink-0 font-medium text-foreground tabular-nums">{summary.files} 个文件变更</span>
        <Stat adds={summary.adds} dels={summary.dels} />
        {base && <span className="hidden min-w-0 max-w-44 truncate text-muted-foreground sm:inline @max-[28rem]/chat-panel:hidden">· {base}</span>}
      </PopoverTrigger>
      <PopoverPopup side="top" align="start" tooltipStyle className="w-80 max-w-[calc(100vw-2rem)]">
        <ChangedFileList files={sessionChangedFiles(items, earlier)} onOpen={show} />
      </PopoverPopup>
    </Popover>
  );
}

/** The changed files, each its name, then its folder dimmed and cut from the start, then its counts. */
function ChangedFileList({ files, onOpen }: { files: ChangedFile[]; onOpen: (file: ChangedFile) => void }) {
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
                onClick={() => onOpen(f)}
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

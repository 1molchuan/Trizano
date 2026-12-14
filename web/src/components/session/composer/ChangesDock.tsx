import { ChevronRightIcon, EllipsisIcon, FileDiffIcon } from "lucide-react";
import { useState } from "react";

import { FileChangeKind, type Item } from "@trizano/proto/node/v1/item";
import { ReviewAvailability, type Review, type ReviewFile } from "@trizano/proto/node/v1/review";
import type { FileChangeTotals } from "@trizano/proto/node/v1/session";

import { fileAction } from "~/components/editor/ReviewPage";
import {
  AlertDialog, AlertDialogClose, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogPopup, AlertDialogTitle,
} from "~/components/ui/alert-dialog";
import { Button } from "~/components/ui/button";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import { fileIcon } from "~/lib/fileIcon";
import { cn } from "~/lib/utils";
import { changeStat, changesOf, sumStats } from "~/lib/workLog";
import { wsKey } from "~/state/panes";
import { useReview, type ReviewEntry } from "~/state/review";
import { decideReview, useReviewSession } from "~/state/reviewSession";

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
      const { adds, dels } = changeStat(ch);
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

interface ReviewListProps {
  nodeId: string;
  workspace: string;
  review: Review;
  onOpen(path: string): void;
}

const menuButton = "inline-flex size-6 shrink-0 items-center justify-center rounded text-subtle hover:bg-accent disabled:opacity-50";

function batchLabel(reject: boolean, review: Review) {
  return (reject ? "还原全部 " : "保留全部 ") + review.files.length + " 个文件";
}

export function ReviewBatchMenu({ nodeId, workspace, review, onOpen }: ReviewListProps) {
  const { busy } = useReviewSession(wsKey(nodeId, workspace));
  const [batch, setBatch] = useState<{ review: Review; reject: boolean }>();
  const apply = () => {
    if (!batch?.review.files.length || busy) return;
    const { review: shown, reject } = batch;
    setBatch(undefined);
    onOpen(shown.files[0]!.path);
    void decideReview({ nodeId, workspace, review: shown, files: shown.files, reject, batch: true });
  };
  return (
    <>
      <Menu>
        <MenuTrigger className={menuButton} aria-label="目录待审阅操作" disabled={busy || !review.files.length}>
          <EllipsisIcon className="size-4" />
        </MenuTrigger>
        <MenuPopup align="end">
          <MenuItem onClick={() => setBatch({ review, reject: false })}>{batchLabel(false, review)}</MenuItem>
          <MenuItem variant="destructive" onClick={() => setBatch({ review, reject: true })}>{batchLabel(true, review)}</MenuItem>
        </MenuPopup>
      </Menu>
      {batch && (
        <AlertDialog open onOpenChange={(open) => !open && setBatch(undefined)}>
          <AlertDialogPopup>
            <AlertDialogHeader>
              <AlertDialogTitle>{batchLabel(batch.reject, batch.review)}？</AlertDialogTitle>
              <AlertDialogDescription>
                {batch.reject ? "将基线写回磁盘，删除新文件，恢复已删文件。重叠的手改也会被覆盖。" : "将以下文件已保存的内容设为审阅基线。"}
              </AlertDialogDescription>
            </AlertDialogHeader>
            <ul className="pane-scroll max-h-[45vh] overflow-y-auto px-6 text-xs">
              {batch.review.files.map((f) => (
                <li key={f.path} className="flex items-center gap-2 py-1">
                  <span className="shrink-0">{f.kind === FileChangeKind.ADD ? "新增" : f.kind === FileChangeKind.DELETE ? "删除" : "修改"}</span>
                  <span className="flex-1 break-all">{f.path}</span>
                  {f.manualConflict && <span className="shrink-0 text-destructive">手改重叠</span>}
                  <Stat adds={f.added} dels={f.removed} />
                </li>
              ))}
            </ul>
            <AlertDialogFooter>
              <AlertDialogClose render={<Button variant="ghost" />}>取消</AlertDialogClose>
              <Button disabled={busy} variant={batch.reject ? "destructive" : "default"} onClick={apply}>
                {batchLabel(batch.reject, batch.review)}
              </Button>
            </AlertDialogFooter>
          </AlertDialogPopup>
        </AlertDialog>
      )}
    </>
  );
}

/** The files awaiting review, each its name, then its folder dimmed and cut from the start, then its counts. */
export function ReviewFileList({ nodeId, workspace, review, onOpen, className }: ReviewListProps & { className?: string }) {
  const { busy } = useReviewSession(wsKey(nodeId, workspace));
  const act = (file: ReviewFile, reject: boolean) => {
    if (busy) return;
    onOpen(file.path);
    void decideReview({ nodeId, workspace, review, files: [file], reject });
  };
  const files = review.files;
  return (
    <ul aria-label="待审阅文件" className={cn("overflow-y-auto", className)}>
      {files.map((f) => {
        const cut = f.path.search(/[^/\\]*$/);
        const name = f.path.slice(cut);
        const dir = f.path.slice(0, cut).replace(/[/\\]$/, "");
        const Icon = fileIcon(name);
        return (
          <li key={f.path} className="flex items-center">
            <button
              type="button"
              title={f.path}
              onClick={() => onOpen(f.path)}
              className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-md px-1.5 py-1 text-left outline-none transition-colors hover:bg-accent focus-visible:bg-accent"
            >
              <Icon className="size-3.5 shrink-0 text-subtle" />
              <span className="max-w-[60%] shrink-0 truncate text-foreground">{name}</span>
              <span className="min-w-0 flex-1 truncate text-left text-muted-foreground [direction:rtl]">
                <bdi>{dir}</bdi>
              </span>
              {f.manualConflict && <span className="shrink-0 text-destructive">手改</span>}
              {f.binary ? <span className="shrink-0 text-[11px] text-muted-foreground">二进制</span> : <Stat adds={f.added} dels={f.removed} />}
            </button>
            <Menu>
              <MenuTrigger className={menuButton} aria-label={"审阅操作 " + f.path} disabled={busy}>
                <EllipsisIcon className="size-4" />
              </MenuTrigger>
              <MenuPopup align="end">
                <MenuItem onClick={() => act(f, false)}>{fileAction(f, false)}</MenuItem>
                <MenuItem variant="destructive" onClick={() => act(f, true)}>{fileAction(f, true)}</MenuItem>
              </MenuPopup>
            </Menu>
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
  const files = review.review?.files ?? [];

  const openFile = (path?: string) => {
    setExpanded(false);
    onReview(path);
  };

  return (
    <div className="w-full overflow-hidden rounded-xl border border-border/80 bg-card/90 text-xs shadow-panel-sm backdrop-blur-sm">
      {expanded && review.review && <ReviewFileList nodeId={nodeId} workspace={workspace} review={review.review} onOpen={openFile} className="max-h-48 border-divider border-b p-1" />}
      <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1 px-2.5 py-1.5">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => files.length > 0 && setExpanded((e) => !e)}
          className="inline-flex min-w-0 cursor-pointer items-center gap-1.5 rounded-md py-0.5 text-left outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        >
          <ChevronRightIcon className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", expanded && "rotate-90")} />
          {running && <span className="size-1.5 shrink-0 rounded-full bg-clay status-pulse" />}
          <span className="whitespace-nowrap font-medium text-foreground tabular-nums">目录 · {review.files} 个文件待审阅</span>
          <Stat adds={review.added} dels={review.removed} />
        </button>
        <div className="ms-auto flex shrink-0 items-center gap-1">
          <button
            type="button"
            disabled={!files.length}
            onClick={() => openFile(files[0]?.path)}
            className="inline-flex h-6 cursor-pointer items-center whitespace-nowrap rounded-md px-2 font-medium text-foreground/85 transition-colors hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
          >
            审阅更改
          </button>
          {review.review && <ReviewBatchMenu nodeId={nodeId} workspace={workspace} review={review.review} onOpen={openFile} />}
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

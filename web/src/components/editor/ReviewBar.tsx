// Cursor-style floating review bar and top conflict banners (docs/ide.md §12, §13).

import { AlertTriangleIcon, CheckIcon, ChevronDownIcon, ChevronRightIcon, ChevronUpIcon, XIcon } from "lucide-react";

import { isMac } from "~/lib/platform";
import { cn } from "~/lib/utils";

import type { ConflictKind } from "./models";

const MOD_ENTER = isMac ? "⌘⏎" : "Ctrl+⏎";

export function ReviewBar(props: {
  activeIndex: number;
  hunkCount: number;
  busy: boolean;
  onPrev: () => void;
  onNext: () => void;
  onRejectAll: () => void;
  onAcceptAll: () => void;
  hasNextFile?: boolean;
  onNextFile?: () => void;
}) {
  const { activeIndex, hunkCount, busy } = props;
  if (hunkCount === 0) return null;

  return (
    <div
      role="toolbar"
      aria-label="审阅操作"
      className="pointer-events-auto absolute bottom-3 left-1/2 z-20 flex -translate-x-1/2 items-center gap-0.5 whitespace-nowrap rounded-xl border border-border-line bg-popover/92 px-1.5 py-1 text-xs shadow-panel backdrop-blur-md"
    >
      <button
        type="button"
        title="上一处"
        aria-label="上一处"
        disabled={busy}
        onClick={props.onPrev}
        className="flex size-6 cursor-pointer items-center justify-center rounded-md text-subtle transition-colors hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
      >
        <ChevronUpIcon className="size-3.5" />
      </button>
      <span className="select-none px-1.5 text-[11px] text-muted-foreground tabular-nums">
        第 {Math.min(activeIndex + 1, hunkCount)} / {hunkCount} 处
      </span>
      <button
        type="button"
        title="下一处"
        aria-label="下一处"
        disabled={busy}
        onClick={props.onNext}
        className="flex size-6 cursor-pointer items-center justify-center rounded-md text-subtle transition-colors hover:bg-accent hover:text-foreground disabled:pointer-events-none disabled:opacity-50"
      >
        <ChevronDownIcon className="size-3.5" />
      </button>

      <div className="mx-1 h-3.5 w-px bg-divider" />

      <button
        type="button"
        disabled={busy}
        onClick={props.onRejectAll}
        className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md px-2 font-medium text-diff-deletion-foreground transition-colors hover:bg-diff-deletion disabled:pointer-events-none disabled:opacity-50"
      >
        <XIcon className="size-3.5" />
        全部拒绝
      </button>
      <button
        type="button"
        disabled={busy}
        onClick={props.onAcceptAll}
        className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md bg-diff-addition px-2 font-medium text-diff-addition-foreground transition-colors hover:brightness-95 dark:hover:brightness-110 disabled:pointer-events-none disabled:opacity-50"
      >
        <CheckIcon className="size-3.5" />
        全部接受
        <span className="text-[10px] opacity-75">{MOD_ENTER}</span>
      </button>
      {props.hasNextFile && props.onNextFile && (
        <>
          <div className="mx-1 h-3.5 w-px bg-divider" />
          <button
            type="button"
            disabled={busy}
            onClick={props.onNextFile}
            className="inline-flex h-6 cursor-pointer items-center gap-0.5 whitespace-nowrap rounded-md px-2 font-medium text-foreground transition-colors hover:bg-accent disabled:pointer-events-none disabled:opacity-50"
          >
            下一个文件
            <ChevronRightIcon className="size-3.5 text-subtle" />
          </button>
        </>
      )}
    </div>
  );
}

export function ConflictBanner(props: {
  conflict: ConflictKind;
  viewingDiskDiff: boolean;
  busy: boolean;
  onToggleDiff: () => void;
  onReload: () => void;
  onForceSave: () => void;
}) {
  const { conflict, viewingDiskDiff, busy } = props;
  const btn =
    "h-6 cursor-pointer rounded-md border border-border-line bg-popover/90 px-2 text-xs font-medium text-foreground transition-colors hover:bg-accent disabled:pointer-events-none disabled:opacity-50";

  return (
    <div
      role="alert"
      className={cn(
        "flex shrink-0 flex-wrap items-center gap-2 border-divider border-b px-3 py-1.5 text-xs",
        conflict === "save-conflict" ? "bg-error-surface text-destructive-foreground" : "bg-warning-surface text-warning-foreground",
      )}
    >
      <AlertTriangleIcon className="size-3.5 shrink-0" />
      <span className="font-medium">
        {conflict === "save-conflict" ? "保存冲突：磁盘上的文件已被修改" : "磁盘上的文件已变化"}
      </span>
      <div className="ms-auto flex items-center gap-1.5">
        <button type="button" disabled={busy} onClick={props.onToggleDiff} className={btn}>
          {viewingDiskDiff ? "返回编辑" : conflict === "save-conflict" ? "查看与磁盘的差异" : "查看差异"}
        </button>
        {conflict === "save-conflict" ? (
          <>
            <button type="button" disabled={busy} onClick={props.onForceSave} className={btn}>
              覆盖
            </button>
            <button type="button" disabled={busy} onClick={props.onReload} className={btn}>
              放弃我的修改
            </button>
          </>
        ) : (
          <button type="button" disabled={busy} onClick={props.onReload} className={btn}>
            重新加载
          </button>
        )}
      </div>
    </div>
  );
}

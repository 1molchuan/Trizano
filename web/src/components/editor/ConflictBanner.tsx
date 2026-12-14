import { AlertTriangleIcon } from "lucide-react";

import { cn } from "~/lib/utils";

import type { ConflictKind } from "./models";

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

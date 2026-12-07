// Diff stat after t3code apps/web/src/components/chat/DiffStatLabel.tsx (MIT, see web/LICENSE-t3code).

import { ConnectError } from "@connectrpc/connect";
import { CheckIcon, CopyIcon, RotateCwIcon } from "lucide-react";
import { useState } from "react";

import type { FileChange } from "@trizano/proto/node/v1/item";

import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { useCopyToClipboard } from "~/hooks/useCopyToClipboard";
import { formatBytes } from "~/lib/format";
import { relativeTo } from "~/lib/git";
import { cn } from "~/lib/utils";
import { changeStat, changesOf } from "~/lib/workLog";
import { fetchItemDetail } from "~/state/itemDetails";
import { panes, wsKey } from "~/state/panes";
import { timelineKey, useAppStore } from "~/state/store";
import { toast } from "~/state/toast";

import { useTimelineCtx } from "./context";

export function DiffStat({ adds, dels, aligned, className }: { adds: number; dels: number; aligned?: boolean; className?: string }) {
  return (
    <span
      aria-label={`增加 ${adds} 行，删除 ${dels} 行`}
      className={cn(
        "font-mono text-xs tabular-nums",
        aligned ? "inline-grid grid-cols-[4ch_4ch] gap-2 text-right" : "inline-flex gap-1",
        className,
      )}
    >
      <span className="text-diff-addition-foreground">+{adds}</span>
      <span className="text-diff-deletion-foreground">−{dels}</span>
    </span>
  );
}

export function DiffView({
  change,
  itemId,
  changeIndex,
  error,
  onRetry,
}: {
  change: FileChange;
  itemId?: string;
  changeIndex?: number;
  error?: string;
  onRetry?: () => void;
}) {
  const { adds, dels } = changeStat(change);
  const { copyToClipboard, isCopied } = useCopyToClipboard();
  const [copying, setCopying] = useState(false);
  const CopyMark = isCopied ? CheckIcon : CopyIcon;
  const { nodeId, session, detailSessionName, onOpenFile } = useTimelineCtx();
  const root = useAppStore((s) => (nodeId && session ? s.nodes[nodeId]?.workspaces[session.workspace]?.path : undefined));
  const openFile = onOpenFile
    ? () => onOpenFile(change.path)
    : root && nodeId && session
      ? () => panes.openFile(timelineKey(nodeId, session.name), wsKey(nodeId, session.workspace), relativeTo(root, change.path))
      : undefined;

  const handleCopy = async () => {
    if (copying) return;
    if (change.diffBytes === 0n) {
      copyToClipboard(change.unifiedDiff);
      return;
    }
    setCopying(true);
    try {
      const full = await fetchItemDetail(nodeId, detailSessionName, itemId!);
      if (full.body.case === "tool") {
        const list = changesOf(full.body.value);
        const matched = (changeIndex !== undefined ? list[changeIndex] : undefined) ?? list.find((c) => c.path === change.path);
        if (matched) copyToClipboard(matched.unifiedDiff);
      }
    } catch (err) {
      toast("复制补丁失败", ConnectError.from(err).rawMessage, { tone: "error" });
    } finally {
      setCopying(false);
    }
  };

  return (
    <div className="overflow-hidden rounded-lg border border-border bg-card">
      <div className="flex h-8 items-center gap-3 border-border border-b ps-3 pe-1.5">
        <span className="min-w-0 flex-1 truncate">
          {openFile ? (
            <button
              type="button"
              title={`在文件窗格中打开 ${change.path}`}
              onClick={openFile}
              className="max-w-full cursor-pointer truncate font-mono text-muted-foreground text-xs underline decoration-dotted underline-offset-4 hover:text-foreground"
            >
              {change.path}
            </button>
          ) : (
            <span className="max-w-full truncate font-mono text-muted-foreground text-xs">{change.path}</span>
          )}
        </span>
        <DiffStat adds={adds} dels={dels} aligned />
        <button
          type="button"
          disabled={copying}
          aria-busy={copying || undefined}
          aria-label={copying ? "正在加载补丁" : isCopied ? "已复制" : "复制补丁"}
          onClick={() => void handleCopy()}
          className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground disabled:cursor-wait"
        >
          {copying ? <Spinner className="size-3" /> : <CopyMark className="size-3" />}
        </button>
      </div>
      <div className="max-h-96 overflow-auto py-1">
        {change.diffBytes > 0n ? (
          error ? (
            <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 px-3 py-2 text-destructive-foreground text-xs">
              <span className="min-w-0 flex-1 break-words">{error}</span>
              {onRetry && (
                <Button type="button" size="xs" variant="ghost" className="shrink-0" onClick={onRetry}>
                  <RotateCwIcon className="size-3" />
                  重试
                </Button>
              )}
            </div>
          ) : (
            <div className="flex min-w-0 flex-wrap items-center gap-1.5 px-3 py-2 text-muted-foreground text-xs">
              <Spinner className="size-3 shrink-0" />
              <span className="min-w-0 break-words">正在加载（共 {formatBytes(change.diffBytes)}）…</span>
            </div>
          )
        ) : (
          <div className="code-surface w-max min-w-full">
            {change.unifiedDiff.split("\n").map((line, i) => (
              <DiffLine key={i} line={line} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function DiffLine({ line }: { line: string }) {
  if (line.startsWith("+++") || line.startsWith("---") || line.startsWith("@@")) {
    return <div className="whitespace-pre px-3 text-muted-foreground">{line}</div>;
  }
  const sign = line[0];
  const added = sign === "+";
  const removed = sign === "-";
  return (
    <div
      className={cn(
        "flex min-h-5 whitespace-pre border-transparent border-s-2 pe-3",
        added && "border-diff-addition-foreground bg-diff-addition",
        removed && "border-diff-deletion-foreground bg-diff-deletion",
      )}
    >
      <span
        className={cn(
          "w-5 shrink-0 select-none text-center font-semibold",
          added && "text-(--diff-addition-sign)",
          removed && "text-(--diff-deletion-sign)",
        )}
      >
        {added ? "+" : removed ? "−" : ""}
      </span>
      <span className="text-foreground/85">{added || removed || sign === " " ? line.slice(1) : line}</span>
    </div>
  );
}

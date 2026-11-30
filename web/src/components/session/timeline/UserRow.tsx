// After t3code apps/web/src/components/chat/TimelineUserMessageRow.tsx (MIT, see web/LICENSE-t3code).

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { Link } from "@tanstack/react-router";
import { BellIcon, DownloadIcon, ExternalLinkIcon, MessageSquareIcon } from "lucide-react";
import { Fragment, useState } from "react";

import { WatchOutcome, type Attachment, type WatchCallback } from "@molchuan/proto/node/v1/item";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { Dialog, DialogPopup } from "~/components/ui/dialog";
import { parseDelegationSegments } from "~/lib/delegationTokens";
import { fileIcon } from "~/lib/fileIcon";
import { formatBytes } from "~/lib/format";
import { attachmentUrl, isImageMime } from "~/lib/uploads";
import { cn } from "~/lib/utils";
import { sessionIdOf } from "~/state/store";

import { CopyButton } from "./CopyButton";
import { hoverReveal, RowTime } from "./WorkLog";

const LONG_CHARS = 1200;
/** Messages younger than this pop in; older ones are history being loaded. */
const FRESH_MS = 5000;

export function UserRow({
  nodeId,
  text,
  attachments = [],
  watchCallbacks = [],
  time,
}: {
  nodeId: string;
  text: string;
  attachments?: Attachment[];
  watchCallbacks?: WatchCallback[];
  time: Timestamp | undefined;
}) {
  const [expanded, setExpanded] = useState(false);
  const [preview, setPreview] = useState<Attachment>();
  const [fresh] = useState(() => time !== undefined && Date.now() - timestampMs(time) < FRESH_MS);

  if (watchCallbacks.length > 0) {
    return <WatchCallbackRow nodeId={nodeId} callbacks={watchCallbacks} time={time} />;
  }

  const long = text.length > LONG_CHARS;
  const collapsed = long && !expanded;
  const images = attachments.filter((a) => isImageMime(a.mimeType));
  const files = attachments.filter((a) => !isImageMime(a.mimeType));
  const segments = text ? parseDelegationSegments(text) : [];
  const plainCopyText = segments
    .map((seg) => (seg.kind === "text" ? seg.text : seg.kind === "delegate" ? `#${seg.label}` : `@${seg.label}`))
    .join("");

  return (
    <div tabIndex={-1} className="group/timeline-row flex flex-col items-end gap-1.5 outline-none">
      {images.length > 0 && (
        <div className={cn("flex max-w-[80%] flex-wrap justify-end gap-2", fresh && "animate-user-bubble-enter")}>
          {images.map((img) => (
            <button
              key={img.id}
              type="button"
              onClick={() => setPreview(img)}
              title={img.name}
              className="group/img overflow-hidden rounded-xl border border-border/70 bg-card shadow-xs transition-opacity hover:opacity-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <img src={attachmentUrl(nodeId, img.id)} alt={img.name} className="max-h-52 max-w-64 cursor-zoom-in object-cover" />
            </button>
          ))}
        </div>
      )}
      {files.length > 0 && (
        <div className={cn("flex max-w-[80%] flex-wrap justify-end gap-1.5", fresh && "animate-user-bubble-enter")}>
          {files.map((f) => {
            const Icon = fileIcon(f.name);
            return (
              <a
                key={f.id}
                href={attachmentUrl(nodeId, f.id, { download: true })}
                download={f.name}
                title={f.name}
                className="flex h-8 max-w-60 items-center gap-1.5 rounded-lg border border-border bg-card px-2.5 text-foreground text-xs transition-colors hover:bg-accent"
              >
                <Icon className="size-3.5 shrink-0 text-subtle" />
                <span className="min-w-0 truncate">{f.name}</span>
                <span className="shrink-0 text-muted-foreground tabular-nums">{formatBytes(f.size)}</span>
                <DownloadIcon className="size-3 shrink-0 text-muted-foreground" />
              </a>
            );
          })}
        </div>
      )}
      {text && (
        <div
          className={cn(
            "max-w-[82%] select-text whitespace-pre-wrap break-words rounded-2xl border border-border/50 bg-message px-4 py-2.5 text-[15px] text-message-foreground leading-[22px] shadow-[0_1px_2px_rgb(0_0_0/4%)]",
            fresh && "animate-user-bubble-enter",
            collapsed && "max-h-64 overflow-hidden [mask-image:linear-gradient(to_bottom,black_calc(100%-3rem),transparent)]",
          )}
        >
          {segments.map((seg, i) => {
            if (seg.kind === "text") return <Fragment key={i}>{seg.text}</Fragment>;
            if (seg.kind === "delegate") {
              return (
                <span
                  key={i}
                  className="mx-0.5 inline-flex items-center gap-1 rounded-md border border-border/70 bg-background/70 px-1.5 py-0.5 align-baseline font-medium text-foreground text-xs"
                >
                  <AgentIcon agent={seg.agentId} className="size-3.5 shrink-0" />
                  <span>#{seg.label}</span>
                </span>
              );
            }
            const targetId = sessionIdOf(seg.sessionName);
            return (
              <Link
                key={i}
                to="/s/$node/$session"
                params={{ node: seg.nodeId || nodeId, session: targetId }}
                className="mx-0.5 inline-flex items-center gap-1 rounded-md border border-border/70 bg-background/70 px-1.5 py-0.5 align-baseline font-medium text-primary text-xs hover:bg-accent"
              >
                <MessageSquareIcon className="size-3 shrink-0" />
                <span>@{seg.label}</span>
              </Link>
            );
          })}
        </div>
      )}
      {long && (
        <Button variant="ghost" size="xs" onClick={() => setExpanded(!expanded)}>
          {expanded ? "收起" : "展开"}
        </Button>
      )}
      <div className={cn(hoverReveal, "pe-1")}>
        <RowTime time={time} className="opacity-100" />
        {plainCopyText && <CopyButton text={plainCopyText} />}
      </div>
      <Dialog open={preview !== undefined} onOpenChange={(open) => !open && setPreview(undefined)}>
        <DialogPopup className="max-w-[min(92vw,56rem)] gap-3 p-4">
          {preview && (
            <>
              <img
                src={attachmentUrl(nodeId, preview.id)}
                alt={preview.name}
                className="max-h-[75dvh] w-auto max-w-full self-center rounded-lg object-contain"
              />
              <div className="flex items-center justify-between gap-3 text-muted-foreground text-xs">
                <span className="min-w-0 truncate">
                  {preview.name} · {formatBytes(preview.size)}
                </span>
                <a
                  href={attachmentUrl(nodeId, preview.id, { download: true })}
                  download={preview.name}
                  className="inline-flex shrink-0 items-center gap-1 rounded-md px-2 py-1 text-foreground hover:bg-accent"
                >
                  <DownloadIcon className="size-3.5" />
                  下载原图
                </a>
              </div>
            </>
          )}
        </DialogPopup>
      </Dialog>
    </div>
  );
}

function WatchCallbackRow({ nodeId, callbacks, time }: { nodeId: string; callbacks: WatchCallback[]; time: Timestamp | undefined }) {
  return (
    <div className="group/timeline-row flex flex-col items-center gap-1.5 py-1">
      <div className="flex w-full max-w-2xl flex-col gap-1.5">
        {callbacks.map((cb, idx) => {
          const targetNode = cb.nodeId || nodeId;
          const targetId = sessionIdOf(cb.session);
          const badge = watchOutcomeBadge(cb.outcome);
          return (
            <div
              key={`${cb.nodeId}/${cb.session}/${idx}`}
              className="flex flex-wrap items-center gap-2 rounded-full border border-border/80 bg-card/85 px-3.5 py-1.5 text-xs shadow-2xs"
            >
              <BellIcon className="size-3.5 shrink-0 text-primary" />
              {cb.agent && <AgentIcon agent={cb.agent} className="size-3.5 shrink-0" />}
              <span className="min-w-0 max-w-64 truncate font-medium text-foreground">{cb.title || cb.session}</span>
              <span className={cn("shrink-0 rounded-full px-2 py-0.5 font-medium text-[11px]", badge.className)}>{badge.label}</span>
              {cb.note && <span className="min-w-0 truncate text-muted-foreground">· {cb.note}</span>}
              {targetId && (
                <Link
                  to="/s/$node/$session"
                  params={{ node: targetNode, session: targetId }}
                  className="ms-auto inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-primary hover:bg-accent"
                >
                  <ExternalLinkIcon className="size-3" />
                  打开会话
                </Link>
              )}
            </div>
          );
        })}
      </div>
      <RowTime time={time} className="opacity-0 transition-opacity group-hover/timeline-row:opacity-100" />
    </div>
  );
}

function watchOutcomeBadge(outcome: WatchOutcome): { label: string; className: string } {
  switch (outcome) {
    case WatchOutcome.COMPLETED:
      return { label: "已完成", className: "bg-emerald-500/12 text-emerald-700 dark:text-emerald-300" };
    case WatchOutcome.FAILED:
      return { label: "失败", className: "bg-destructive/12 text-destructive" };
    case WatchOutcome.INTERRUPTED:
      return { label: "已中断", className: "bg-muted text-muted-foreground" };
    case WatchOutcome.NEEDS_INPUT:
      return { label: "等待回答", className: "bg-amber-500/15 text-amber-700 dark:text-amber-300" };
    case WatchOutcome.TIMED_OUT:
      return { label: "超时", className: "bg-muted text-muted-foreground" };
    default:
      return { label: "已更新", className: "bg-muted text-muted-foreground" };
  }
}

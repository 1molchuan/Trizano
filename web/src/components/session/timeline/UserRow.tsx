// After t3code apps/web/src/components/chat/TimelineUserMessageRow.tsx (MIT, see web/LICENSE-t3code).

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { Link } from "@tanstack/react-router";
import { BellIcon, CheckIcon, DownloadIcon, ExternalLinkIcon, MessageSquareIcon } from "lucide-react";
import { Fragment, useState } from "react";

import { WatchOutcome, type Attachment, type WatchCallback } from "@molchuan/proto/node/v1/item";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { ImageLightbox, type ImageLightboxTarget } from "~/components/ui/ImageLightbox";
import { parseDelegationSegments } from "~/lib/delegationTokens";
import { fileIcon } from "~/lib/fileIcon";
import { formatBytes } from "~/lib/format";
import { attachmentUrl, isImageMime } from "~/lib/uploads";
import { cn } from "~/lib/utils";
import { sessionIdOf, useAppStore } from "~/state/store";

import { CopyButton } from "./CopyButton";
import { hoverReveal, RowTime } from "./WorkLog";

const LONG_CHARS = 1200;
/** Messages younger than this pop in; older ones are history being loaded. */
const FRESH_MS = 5000;

export function UserRow({
  nodeId,
  itemId,
  text,
  attachments = [],
  watchCallbacks = [],
  latestNeedsInputByChild,
  parentRunning = false,
  time,
}: {
  nodeId: string;
  itemId?: string;
  text: string;
  attachments?: Attachment[];
  watchCallbacks?: WatchCallback[];
  latestNeedsInputByChild?: Map<string, string>;
  parentRunning?: boolean;
  time: Timestamp | undefined;
}) {
  const [expanded, setExpanded] = useState(false);
  const [preview, setPreview] = useState<ImageLightboxTarget | null>(null);
  const [fresh] = useState(() => time !== undefined && Date.now() - timestampMs(time) < FRESH_MS);

  if (watchCallbacks.length > 0) {
    return (
      <WatchCallbackRow
        nodeId={nodeId}
        itemId={itemId}
        callbacks={watchCallbacks}
        latestNeedsInputByChild={latestNeedsInputByChild}
        parentRunning={parentRunning}
        time={time}
      />
    );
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
              onClick={() =>
                setPreview({
                  src: attachmentUrl(nodeId, img.id),
                  title: img.name,
                  subtitle: formatBytes(img.size),
                  downloadUrl: attachmentUrl(nodeId, img.id, { download: true }),
                })
              }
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
      <ImageLightbox target={preview} onClose={() => setPreview(null)} />
    </div>
  );
}

function WatchCallbackRow({
  nodeId,
  itemId,
  callbacks,
  latestNeedsInputByChild,
  parentRunning,
  time,
}: {
  nodeId: string;
  itemId?: string;
  callbacks: WatchCallback[];
  latestNeedsInputByChild?: Map<string, string>;
  parentRunning: boolean;
  time: Timestamp | undefined;
}) {
  return (
    <div className="group/timeline-row flex flex-col items-center gap-1.5 py-1">
      <div className="flex w-full max-w-2xl flex-col gap-1.5">
        {callbacks.map((cb, idx) => {
          const targetNode = cb.nodeId || nodeId;
          const childKey = `${targetNode}/${cb.session}`;
          const isLatestForChild =
            itemId !== undefined && latestNeedsInputByChild !== undefined
              ? latestNeedsInputByChild.get(childKey) === itemId
              : true;
          return (
            <WatchCallbackItem
              key={`${cb.nodeId}/${cb.session}/${idx}`}
              targetNode={targetNode}
              cb={cb}
              isLatestForChild={isLatestForChild}
              parentRunning={parentRunning}
            />
          );
        })}
      </div>
      <RowTime time={time} className="opacity-0 transition-opacity group-hover/timeline-row:opacity-100" />
    </div>
  );
}

function WatchCallbackItem({
  targetNode,
  cb,
  isLatestForChild,
  parentRunning,
}: {
  targetNode: string;
  cb: WatchCallback;
  isLatestForChild: boolean;
  parentRunning: boolean;
}) {
  const targetId = sessionIdOf(cb.session);
  const liveSession = useAppStore((s) => s.nodes[targetNode]?.sessions[cb.session]);
  const view = watchCallbackView(cb.outcome, isLatestForChild, liveSession, parentRunning);
  return (
    <div className={cn("flex flex-wrap items-center gap-2 rounded-full border px-3.5 py-1.5 text-xs shadow-2xs transition-colors", view.pillClassName)}>
      <BellIcon className={cn("size-3.5 shrink-0", view.bellClassName)} />
      {cb.agent && <AgentIcon agent={cb.agent} className="size-3.5 shrink-0" />}
      <span className={cn("min-w-0 max-w-64 truncate font-medium", view.titleClassName)}>{cb.title || cb.session}</span>
      <span className={cn("inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 font-medium text-[11px]", view.badgeClassName)}>
        {view.resolved && <CheckIcon className="size-3 shrink-0" />}
        {view.label}
      </span>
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
}

interface WatchCallbackView {
  label: string;
  badgeClassName: string;
  bellClassName: string;
  pillClassName: string;
  titleClassName: string;
  resolved?: boolean;
}

const DEFAULT_PILL = "border-border/80 bg-card/85";
const MUTED_PILL = "border-border/60 bg-card/60";

function watchCallbackView(
  outcome: WatchOutcome,
  isLatestForChild: boolean,
  liveSession: { attention: boolean } | undefined,
  parentRunning: boolean,
): WatchCallbackView {
  if (outcome === WatchOutcome.NEEDS_INPUT) {
    if (!isLatestForChild) {
      return {
        label: "已处理",
        resolved: true,
        badgeClassName: "bg-emerald-500/10 text-emerald-700/85 dark:text-emerald-300/85",
        bellClassName: "text-muted-foreground",
        pillClassName: MUTED_PILL,
        titleClassName: "text-foreground/80",
      };
    }
    if (!liveSession) {
      return {
        label: "已请求确认",
        badgeClassName: "bg-muted text-muted-foreground",
        bellClassName: "text-muted-foreground",
        pillClassName: MUTED_PILL,
        titleClassName: "text-foreground/80",
      };
    }
    if (liveSession.attention) {
      return {
        label: parentRunning ? "主代理处理中" : "等待回答",
        badgeClassName: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
        bellClassName: "text-amber-600 dark:text-amber-400",
        pillClassName: "border-amber-500/35 bg-amber-500/5",
        titleClassName: "text-foreground",
      };
    }
    return {
      label: "已处理",
      resolved: true,
      badgeClassName: "bg-emerald-500/10 text-emerald-700/85 dark:text-emerald-300/85",
      bellClassName: "text-muted-foreground",
      pillClassName: MUTED_PILL,
      titleClassName: "text-foreground/80",
    };
  }
  const badge = watchOutcomeBadge(outcome);
  return {
    ...badge,
    bellClassName: "text-primary",
    pillClassName: DEFAULT_PILL,
    titleClassName: "text-foreground",
  };
}

function watchOutcomeBadge(outcome: WatchOutcome): { label: string; badgeClassName: string } {
  switch (outcome) {
    case WatchOutcome.COMPLETED:
      return { label: "已完成", badgeClassName: "bg-emerald-500/12 text-emerald-700 dark:text-emerald-300" };
    case WatchOutcome.FAILED:
      return { label: "失败", badgeClassName: "bg-destructive/12 text-destructive" };
    case WatchOutcome.INTERRUPTED:
      return { label: "已中断", badgeClassName: "bg-muted text-muted-foreground" };
    case WatchOutcome.TIMED_OUT:
      return { label: "超时", badgeClassName: "bg-muted text-muted-foreground" };
    case WatchOutcome.STALLED:
      return { label: "长时间无进展", badgeClassName: "bg-amber-500/15 text-amber-700 dark:text-amber-300" };
    default:
      return { label: "已更新", badgeClassName: "bg-muted text-muted-foreground" };
  }
}

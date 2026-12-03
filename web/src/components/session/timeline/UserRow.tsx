// After t3code apps/web/src/components/chat/TimelineUserMessageRow.tsx (MIT, see web/LICENSE-t3code).

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { Link } from "@tanstack/react-router";
import { DownloadIcon, MessageSquareIcon } from "lucide-react";
import { Fragment, useState } from "react";

import type { Attachment } from "@molchuan/proto/node/v1/item";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { ImageLightbox, type ImageLightboxTarget } from "~/components/ui/ImageLightbox";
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
  time,
}: {
  nodeId: string;
  text: string;
  attachments?: Attachment[];
  time: Timestamp | undefined;
}) {
  const [expanded, setExpanded] = useState(false);
  const [preview, setPreview] = useState<ImageLightboxTarget | null>(null);
  const [fresh] = useState(() => time !== undefined && Date.now() - timestampMs(time) < FRESH_MS);

  const long = text.length > LONG_CHARS;
  const collapsed = long && !expanded;
  const images = attachments.filter((a) => isImageMime(a.mimeType));
  const files = attachments.filter((a) => !isImageMime(a.mimeType));
  const segments = text ? parseDelegationSegments(text) : [];
  const plainCopyText = segments
    .map((seg) => (seg.kind === "text" ? seg.text : seg.kind === "delegate" ? `#${seg.label}` : `@${seg.label}`))
    .join("");

  return (
    <div tabIndex={-1} className="group/timeline-row relative flex w-full flex-col items-start gap-1.5 outline-none">
      {images.length > 0 && (
        <div className={cn("flex w-full flex-wrap justify-start gap-2", fresh && "animate-user-bubble-enter")}>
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
        <div className={cn("flex w-full flex-wrap justify-start gap-1.5", fresh && "animate-user-bubble-enter")}>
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
            "relative w-full select-text whitespace-pre-wrap break-words rounded-xl border border-border bg-card px-3.5 py-2.5 text-left text-[15px] text-foreground leading-[22px]",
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
          {(time || plainCopyText) && (
            <div className={cn(hoverReveal, "absolute top-1.5 right-2 rounded-md bg-card/90 px-1 backdrop-blur-xs")}>
              <RowTime time={time} className="opacity-100" />
              {plainCopyText && <CopyButton text={plainCopyText} />}
            </div>
          )}
        </div>
      )}
      {long && (
        <Button variant="ghost" size="xs" onClick={() => setExpanded(!expanded)}>
          {expanded ? "收起" : "展开"}
        </Button>
      )}
      <ImageLightbox target={preview} onClose={() => setPreview(null)} />
    </div>
  );
}

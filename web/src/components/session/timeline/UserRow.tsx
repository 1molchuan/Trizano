// After t3code apps/web/src/components/chat/TimelineUserMessageRow.tsx (MIT, see web/LICENSE-t3code).

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { DownloadIcon } from "lucide-react";
import { useState } from "react";

import type { Attachment } from "@molchuan/proto/node/v1/item";

import { Button } from "~/components/ui/button";
import { Dialog, DialogPopup } from "~/components/ui/dialog";
import { fileIcon } from "~/lib/fileIcon";
import { formatBytes } from "~/lib/format";
import { attachmentUrl, isImageMime } from "~/lib/uploads";
import { cn } from "~/lib/utils";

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
  const [preview, setPreview] = useState<Attachment>();
  const [fresh] = useState(() => time !== undefined && Date.now() - timestampMs(time) < FRESH_MS);
  const long = text.length > LONG_CHARS;
  const collapsed = long && !expanded;
  const images = attachments.filter((a) => isImageMime(a.mimeType));
  const files = attachments.filter((a) => !isImageMime(a.mimeType));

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
            "max-w-[80%] select-text whitespace-pre-wrap break-words rounded-card bg-message px-4 py-3 text-[15px] text-message-foreground leading-[21px]",
            fresh && "animate-user-bubble-enter",
            collapsed && "max-h-64 overflow-hidden [mask-image:linear-gradient(to_bottom,black_calc(100%-3rem),transparent)]",
          )}
        >
          {text}
        </div>
      )}
      {long && (
        <Button variant="ghost" size="xs" onClick={() => setExpanded(!expanded)}>
          {expanded ? "收起" : "展开"}
        </Button>
      )}
      <div className={cn(hoverReveal, "pe-1")}>
        <RowTime time={time} className="opacity-100" />
        {text && <CopyButton text={text} />}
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

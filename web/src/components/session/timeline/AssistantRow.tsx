// After t3code apps/web/src/components/chat/TimelineAssistantRows.tsx (MIT, see web/LICENSE-t3code).

import type { Timestamp } from "@bufbuild/protobuf/wkt";

import { Markdown } from "~/components/Markdown";
import { cn } from "~/lib/utils";

import { CopyButton } from "./CopyButton";
import { useTimelineCtx } from "./context";
import { hoverReveal, RowTime } from "./WorkLog";

export function AssistantRow({
  itemId,
  text,
  streaming,
  final,
  highlighted = false,
  time,
}: {
  itemId?: string;
  text: string;
  streaming: boolean;
  final: boolean;
  highlighted?: boolean;
  time: Timestamp | undefined;
}) {
  const { onOpenFile, onRunCommand, resolveMediaUrl, onOpenSubagent } = useTimelineCtx();
  return (
    <div
      tabIndex={-1}
      data-assistant-item-id={itemId}
      className={cn(
        "group/timeline-row min-w-0 rounded-lg px-1 outline-none transition-colors",
        highlighted && "bg-info-surface/55 ring-1 ring-ring/50",
      )}
      data-streaming={streaming || undefined}
    >
      {/* Blocks fade in as they stream. */}
      <Markdown
        text={text}
        streaming={streaming}
        onOpenFile={onOpenFile}
        onRunCommand={onRunCommand}
        resolveMediaUrl={resolveMediaUrl}
        onOpenSubagent={onOpenSubagent}
        className={cn(streaming && "*:transition-opacity *:duration-600 *:starting:opacity-0")}
      />
      {final && !streaming && (
        <div className={cn(hoverReveal, "-ms-1 mt-1")}>
          <CopyButton text={text} />
          <RowTime time={time} className="opacity-100" />
        </div>
      )}
    </div>
  );
}

// After t3code apps/web/src/components/chat/TimelineAssistantRows.tsx (MIT, see web/LICENSE-t3code).

import type { Timestamp } from "@bufbuild/protobuf/wkt";

import { Markdown } from "~/components/Markdown";
import { cn } from "~/lib/utils";

import { CopyButton } from "./CopyButton";
import { hoverReveal, RowTime } from "./WorkLog";

export function AssistantRow({
  text,
  streaming,
  final,
  time,
}: {
  text: string;
  streaming: boolean;
  final: boolean;
  time: Timestamp | undefined;
}) {
  return (
    <div tabIndex={-1} className="group/timeline-row min-w-0 px-1 outline-none" data-streaming={streaming || undefined}>
      {/* Blocks fade in as they stream. */}
      <Markdown text={text} className={cn(streaming && "*:transition-opacity *:duration-600 *:starting:opacity-0")} />
      {final && !streaming && (
        <div className={cn(hoverReveal, "-ms-1 mt-1")}>
          <CopyButton text={text} />
          <RowTime time={time} className="opacity-100" />
        </div>
      )}
    </div>
  );
}

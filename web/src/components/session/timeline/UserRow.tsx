// After t3code apps/web/src/components/chat/TimelineUserMessageRow.tsx (MIT, see web/LICENSE-t3code).

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { useState } from "react";

import { Button } from "~/components/ui/button";
import { cn } from "~/lib/utils";

import { CopyButton } from "./CopyButton";
import { hoverReveal, RowTime } from "./WorkLog";

const LONG_CHARS = 1200;
/** Messages younger than this pop in; older ones are history being loaded. */
const FRESH_MS = 5000;

export function UserRow({ text, time }: { text: string; time: Timestamp | undefined }) {
  const [expanded, setExpanded] = useState(false);
  const [fresh] = useState(() => time !== undefined && Date.now() - timestampMs(time) < FRESH_MS);
  const long = text.length > LONG_CHARS;
  const collapsed = long && !expanded;
  return (
    <div tabIndex={-1} className="group/timeline-row flex flex-col items-end gap-1 outline-none">
      <div
        className={cn(
          "max-w-[80%] select-text whitespace-pre-wrap break-words rounded-card bg-message px-4 py-3 text-[15px] text-message-foreground leading-[21px]",
          fresh && "animate-user-bubble-enter",
          collapsed && "max-h-64 overflow-hidden [mask-image:linear-gradient(to_bottom,black_calc(100%-3rem),transparent)]",
        )}
      >
        {text}
      </div>
      {long && (
        <Button variant="ghost" size="xs" onClick={() => setExpanded(!expanded)}>
          {expanded ? "收起" : "展开"}
        </Button>
      )}
      <div className={cn(hoverReveal, "pe-1")}>
        <RowTime time={time} className="opacity-100" />
        <CopyButton text={text} />
      </div>
    </div>
  );
}

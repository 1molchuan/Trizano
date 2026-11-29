// After t3code apps/web/src/components/chat/TimelineWorkGroupRows.tsx and
// AgentElapsed.tsx (MIT, see web/LICENSE-t3code).

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { useEffect, useState } from "react";

import { formatElapsed } from "~/lib/format";

/** The end of a running turn: plain gray text with the time so far, the same for every agent. */
export function WorkingRow({ since, waiting }: { since: Timestamp; waiting: boolean }) {
  const elapsed = useElapsedSeconds(since);
  return (
    <div role="status" className="border-border/60 border-b pt-1 pb-2">
      <div className="flex h-6 min-w-0 items-baseline gap-2 px-1 text-muted-foreground text-sm tabular-nums leading-relaxed">
        {waiting ? (
          <span className="text-warning-foreground">等待你的确认</span>
        ) : (
          <span className="shrink-0 whitespace-nowrap">正在工作 {formatElapsed(elapsed)}</span>
        )}
      </div>
    </div>
  );
}

function useElapsedSeconds(since: Timestamp): number {
  const start = timestampMs(since);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  return Math.max(0, (now - start) / 1000);
}

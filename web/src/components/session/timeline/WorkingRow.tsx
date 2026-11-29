// After t3code apps/web/src/components/chat/AgentElapsed.tsx (MIT, see web/LICENSE-t3code).

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import { useEffect, useState } from "react";

import { WorkingMark } from "~/components/ui/working-mark";
import { formatDuration } from "~/lib/workLog";

/** The elapsed time shows once a turn has run this long. */
const SHOW_AFTER_S = 5;

/** The end of a running turn. */
export function WorkingRow({ since }: { since: Timestamp }) {
  const elapsed = useElapsedSeconds(since);
  return (
    <div role="status" className="flex h-6 items-center gap-2 text-[15px]">
      <WorkingMark />
      <span className="shimmer-text">正在工作…</span>
      {elapsed >= SHOW_AFTER_S && <span className="text-muted-foreground text-xs tabular-nums">{formatDuration(elapsed)}</span>}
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
  return (now - start) / 1000;
}

import { RefreshCwIcon } from "lucide-react";
import { useEffect, useState } from "react";

import type { TerminalStatus } from "~/components/panes/terminal/socket";
import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";

/** Opening is given this long before a notice says it is still under way. */
const SLOW_MS = 1000;

/** Over a terminal's screen while it is not attached: what is being waited for, and the way to try again now. */
export function TerminalNotice({
  status,
  since,
  onRetry,
}: {
  status: TerminalStatus;
  /** When opening began, by performance.now(); when the notice mounted if not given. */
  since?: number;
  onRetry?: () => void;
}) {
  const [mounted] = useState(() => performance.now());
  const start = since ?? mounted;
  const connecting = status.kind === "connecting";
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    if (!connecting) return;
    const timer = setTimeout(() => setSlow(true), start + SLOW_MS - performance.now());
    return () => {
      clearTimeout(timer);
      setSlow(false);
    };
  }, [connecting, start]);

  if (status.kind === "attached" || (connecting && !slow)) return null;
  return (
    <div
      role="status"
      className="absolute inset-x-2 top-2 z-10 flex items-center gap-2 rounded-lg border border-border bg-popover/95 px-3 py-1.5 text-popover-foreground text-xs shadow-sm"
    >
      {status.kind !== "closed" && <Spinner className="size-3" />}
      <span className="min-w-0 flex-1 truncate">
        {status.kind === "connecting"
          ? "正在连接终端…"
          : status.kind === "closed"
            ? `终端连接已结束：${status.reason}`
            : status.timedOut
              ? "连接超时，正在重新连接…"
              : "连接已断开，正在重新连接…"}
      </span>
      {onRetry && !connecting && (
        <Button size="xs" variant="outline" onClick={onRetry}>
          <RefreshCwIcon />
          {status.kind === "closed" ? "重新连接" : "立即重试"}
        </Button>
      )}
    </div>
  );
}

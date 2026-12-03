import { ArrowDownIcon } from "lucide-react";
import type { CSSProperties } from "react";

import { STATUS } from "~/components/SessionBits";
import { cn } from "~/lib/utils";

/** The pill that scrolls back to the end, saying so when the agent waits on the person. */
export function BackToBottom({
  attention,
  onClick,
  className,
  style,
}: {
  attention: boolean;
  onClick: () => void;
  className?: string;
  style?: CSSProperties;
}) {
  return (
    <button
      type="button"
      aria-label="回到底部"
      title="回到底部"
      onClick={onClick}
      className={cn(
        "inline-flex cursor-pointer items-center justify-center rounded-full border border-border bg-card/95 text-foreground/80 shadow-panel-sm backdrop-blur-md transition-all hover:bg-card hover:text-foreground",
        attention ? "h-7 gap-1.5 px-3 text-xs" : "size-7",
        className,
      )}
      style={style}
    >
      {attention && (
        <>
          <span className={cn("size-1.5 rounded-full", STATUS.waiting.dot)} />
          <span>需要你的决定</span>
        </>
      )}
      <ArrowDownIcon className="size-3.5" />
    </button>
  );
}

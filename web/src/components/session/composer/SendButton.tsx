// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerPrimaryActions.tsx.

import { cn } from "~/lib/utils";

import { Hint } from "~/components/ui/hint";

const ROUND = "inline-flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-full outline-none transition-[opacity,scale,background-color] duration-120 starting:scale-60 starting:opacity-0 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1 focus-visible:ring-offset-background";

/**
 * Send, or stop while the agent works and nothing is typed. Typing during a
 * turn queues the message when the composer keeps a queue, else leaves send
 * disabled until the turn ends.
 */
export function SendButton({
  running,
  stopping = false,
  empty,
  disabled,
  queues,
  onSend,
  onStop,
}: {
  running: boolean;
  stopping?: boolean;
  empty: boolean;
  disabled: boolean;
  queues?: boolean;
  onSend: () => void;
  onStop?: (() => void) | undefined;
}) {
  if (running && empty && onStop) {
    return (
      <Hint label={stopping ? "正在停止… 再按一次强制结束" : "停止 (Esc)"}>
        <button
          type="button"
          aria-label={stopping ? "正在停止，再按一次强制结束" : "停止"}
          onClick={onStop}
          className={cn(ROUND, "bg-primary text-primary-foreground hover:bg-primary/90", stopping && "animate-pulse")}
        >
          <svg viewBox="0 0 8 8" className="size-2" fill="currentColor" aria-hidden>
            <rect width="8" height="8" rx="1.5" />
          </svg>
        </button>
      </Hint>
    );
  }
  const off = disabled || empty || (running && !queues);
  return (
    <Hint label={running && !empty ? (queues ? "加入队列，回合结束后自动发送" : "等这一轮结束再发送") : ""}>
      <button
        type="button"
        aria-label="发送"
        aria-disabled={off}
        onClick={() => !off && onSend()}
        className={cn(ROUND, "bg-clay-emphasized text-white", off ? "cursor-default bg-clay-emphasized/40 dark:bg-foreground/10 dark:text-foreground/40" : "hover:bg-clay")}
      >
        <svg viewBox="0 0 14 14" className="size-3.5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
          <path d="M7 11.5V2.5M7 2.5L3 6.5M7 2.5L11 6.5" />
        </svg>
      </button>
    </Hint>
  );
}

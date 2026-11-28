import { ArrowUpIcon, SquareIcon } from "lucide-react";
import { useRef, useState, type ReactNode } from "react";

import { Button } from "~/components/ui/button";
import { cn } from "~/lib/utils";

/**
 * The message box under a conversation. Enter sends, Shift+Enter breaks the
 * line; while the agent works the send button becomes a stop button.
 */
export function Composer({
  placeholder,
  running,
  disabled,
  onSend,
  onStop,
  footer,
}: {
  placeholder: string;
  running: boolean;
  disabled?: boolean;
  onSend: (text: string) => Promise<boolean>;
  onStop?: () => void;
  footer?: ReactNode;
}) {
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const ref = useRef<HTMLTextAreaElement>(null);
  const canSend = text.trim() !== "" && !running && !sending && !disabled;

  const send = async () => {
    if (!canSend) return;
    setSending(true);
    const sent = await onSend(text.trim());
    setSending(false);
    if (sent) {
      setText("");
      ref.current?.focus();
    }
  };

  return (
    <div
      className={cn(
        "rounded-2xl border border-border bg-card shadow-xs/5 transition-colors focus-within:border-ring/50",
        disabled && "opacity-60",
      )}
    >
      <textarea
        ref={ref}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            void send();
          }
        }}
        placeholder={placeholder}
        disabled={disabled}
        rows={1}
        className="field-sizing-content max-h-64 min-h-14 w-full resize-none bg-transparent px-4 pt-3.5 pb-1 text-sm leading-relaxed outline-none placeholder:text-muted-foreground/60"
      />
      <div className="flex items-center gap-1 px-2 pb-2">
        <div className="flex min-w-0 flex-1 items-center gap-0.5">{footer}</div>
        {running && onStop ? (
          <Button size="icon-sm" variant="secondary" className="rounded-full" onClick={onStop} aria-label="停止">
            <SquareIcon className="size-3 fill-current" />
          </Button>
        ) : (
          <Button
            size="icon-sm"
            className="rounded-full"
            disabled={!canSend}
            onClick={() => void send()}
            aria-label="发送"
          >
            <ArrowUpIcon />
          </Button>
        )}
      </div>
    </div>
  );
}

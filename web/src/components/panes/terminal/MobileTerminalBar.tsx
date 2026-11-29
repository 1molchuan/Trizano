import { CornerDownLeftIcon, SendHorizontalIcon } from "lucide-react";
import { useState } from "react";

import type { XtermApi } from "~/components/panes/terminal/XtermView";
import { cn, isComposing } from "~/lib/utils";

const KEYS: { label: string; seq: string; aria: string }[] = [
  { label: "Esc", seq: "\x1b", aria: "Escape" },
  { label: "Tab", seq: "\t", aria: "Tab" },
  { label: "^C", seq: "\x03", aria: "Ctrl+C" },
  { label: "^D", seq: "\x04", aria: "Ctrl+D" },
  { label: "^L", seq: "\x0c", aria: "Ctrl+L" },
  { label: "↑", seq: "\x1b[A", aria: "上" },
  { label: "↓", seq: "\x1b[B", aria: "下" },
  { label: "←", seq: "\x1b[D", aria: "左" },
  { label: "→", seq: "\x1b[C", aria: "右" },
];

/**
 * Mobile terminal input bar decoupled from xterm.js IME quirks:
 * provides a sticky Ctrl toggle, common control/arrow keys, and a native
 * textarea with an Enter-sends-newline toggle.
 */
export function MobileTerminalBar({ api }: { api: XtermApi | undefined }) {
  const [text, setText] = useState("");
  const [ctrl, setCtrl] = useState(false);
  const [appendEnter, setAppendEnter] = useState(true);

  if (!api) return null;

  const sendPayload = (raw: string, withCR: boolean) => {
    if (ctrl && raw.length === 1) {
      const code = raw.toUpperCase().charCodeAt(0);
      if (code >= 64 && code <= 95) {
        api.send(String.fromCharCode(code - 64));
        setCtrl(false);
        return;
      }
    }
    api.send(withCR ? `${raw}\r` : raw);
  };

  const submit = () => {
    if (!text && !appendEnter) return;
    sendPayload(text, appendEnter);
    setText("");
  };

  return (
    <div className="glass-surface hairline-t flex shrink-0 flex-col gap-1.5 border-divider border-t px-2 pt-1.5 pb-[max(0.5rem,env(safe-area-inset-bottom))] sm:hidden">
      <div className="flex items-center gap-1 overflow-x-auto pb-0.5 [scrollbar-width:none]">
        <button
          type="button"
          aria-pressed={ctrl}
          onClick={() => setCtrl((v) => !v)}
          className={cn(
            "h-9 shrink-0 cursor-pointer rounded-md border px-2.5 font-mono text-xs transition-colors",
            ctrl ? "border-clay bg-clay/15 font-semibold text-clay-foreground" : "border-border bg-card text-foreground",
          )}
        >
          Ctrl
        </button>
        {KEYS.map((k) => (
          <button
            key={k.label}
            type="button"
            aria-label={k.aria}
            onClick={() => api.send(k.seq)}
            className="h-9 min-w-9 shrink-0 cursor-pointer rounded-md border border-border bg-card px-2 font-mono text-foreground text-xs active:bg-accent"
          >
            {k.label}
          </button>
        ))}
      </div>
      <div className="flex items-end gap-1.5">
        <textarea
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (isComposing(e.nativeEvent)) return;
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              submit();
            }
          }}
          rows={1}
          placeholder={ctrl ? "输入单字母发送 Ctrl+键…" : "输入终端命令…"}
          className="field-sizing-content max-h-24 min-h-10 flex-1 resize-none rounded-lg border border-input bg-background px-3 py-2 font-mono text-foreground text-sm outline-none focus:border-ring"
        />
        <button
          type="button"
          title={appendEnter ? "发送时自动附带回车" : "仅发送文本（不附带回车）"}
          aria-pressed={appendEnter}
          onClick={() => setAppendEnter((v) => !v)}
          className={cn(
            "flex size-10 shrink-0 cursor-pointer items-center justify-center rounded-lg border text-xs",
            appendEnter ? "border-primary/40 bg-accent text-foreground" : "border-border bg-card text-muted-foreground",
          )}
        >
          <CornerDownLeftIcon className="size-4" />
        </button>
        <button
          type="button"
          aria-label="发送到终端"
          onClick={submit}
          className="flex size-10 shrink-0 cursor-pointer items-center justify-center rounded-lg bg-message-action text-message-action-foreground active:opacity-90"
        >
          <SendHorizontalIcon className="size-4" />
        </button>
      </div>
    </div>
  );
}

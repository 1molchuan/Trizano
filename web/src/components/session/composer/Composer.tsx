// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerSurface.tsx.

import { useEffect, useLayoutEffect, useOptimistic, useRef, useState, useTransition, type ReactNode } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session, type UpdateSessionRequest } from "@molchuan/proto/node/v1/session";

import { optionChanges } from "~/lib/agentOptions";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { useNode } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt } from "~/state/toast";

import { ContextRing } from "./ContextRing";
import { ModelPicker, type ModelChoice } from "./ModelPicker";
import { ModeMenu } from "./ModeMenu";
import { pendingPrompt, usePromptSlots, type AnswerFn } from "./PendingPromptPanel";
import { PlanToggle } from "./PlanToggle";
import { SendButton } from "./SendButton";

/**
 * The message box under a conversation. Enter sends, Shift+Enter breaks the
 * line, Esc stops a running turn. The text is the caller's when it passes
 * text and onTextChange; onSubmit, when passed, is what Enter and the send
 * button do instead of sending.
 */
export function Composer({
  placeholder,
  running,
  disabled,
  onSend,
  onStop,
  footer,
  attached,
  onHeightChange,
  text: heldText,
  onTextChange,
  primary,
  onSubmit,
}: {
  placeholder: string;
  running: boolean;
  disabled?: boolean;
  onSend: (text: string) => Promise<boolean>;
  onStop?: () => void;
  footer: ReactNode;
  attached?: ReactNode; // a panel over the input, such as a pending question
  onHeightChange?: (px: number) => void;
  text?: string;
  onTextChange?: (text: string) => void;
  primary?: ReactNode; // replaces the send button
  onSubmit?: (() => void) | undefined;
}) {
  const [ownText, setOwnText] = useState("");
  const text = heldText ?? ownText;
  const setText = onTextChange ?? setOwnText;
  const [sending, setSending] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const canSend = text.trim() !== "" && !running && !sending && !disabled;

  useLayoutEffect(() => {
    const el = rootRef.current!;
    if (!onHeightChange) return;
    const observer = new ResizeObserver(() => onHeightChange(el.offsetHeight));
    observer.observe(el);
    return () => observer.disconnect();
  }, [onHeightChange]);

  useEffect(() => {
    if (!running || !onStop) return;
    const stop = (e: KeyboardEvent) => {
      // Only while nothing else holds focus: Esc first closes menus and popovers.
      if (e.key !== "Escape" || e.defaultPrevented || isComposing(e)) return;
      if (e.target === document.body || e.target === inputRef.current) onStop();
    };
    window.addEventListener("keydown", stop);
    return () => window.removeEventListener("keydown", stop);
  }, [running, onStop]);

  const submit = () => (onSubmit ? onSubmit() : void send());
  const send = async () => {
    if (!canSend) return;
    setSending(true);
    const sent = await onSend(text.trim());
    setSending(false);
    if (sent) {
      setText("");
      inputRef.current?.focus();
    }
  };

  return (
    <div ref={rootRef} className={cn("relative", disabled && "opacity-60")}>
      {attached && <div className="-mb-4 rounded-t-composer border border-border bg-card pb-4">{attached}</div>}
      <div className="relative rounded-composer bg-card shadow-composer transition-shadow focus-within:shadow-composer-focus">
        <div className="px-4 pt-3.5 pb-2">
          <textarea
            ref={inputRef}
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key !== "Enter" || e.shiftKey || isComposing(e.nativeEvent)) return;
              e.preventDefault();
              submit();
            }}
            placeholder={placeholder}
            disabled={disabled}
            rows={1}
            className="field-sizing-content max-h-52 min-h-[calc(2lh)] w-full resize-none bg-transparent text-[15px] leading-[21px] outline-none placeholder:text-placeholder"
          />
        </div>
        <div className="flex items-center gap-1 px-2 pb-2">
          <div className="flex min-w-0 flex-1 items-center gap-0.5">{footer}</div>
          {primary ?? (
            <SendButton
              running={running && !onSubmit}
              empty={text.trim() === ""}
              disabled={onSubmit ? !!disabled : !canSend}
              onSend={submit}
              onStop={onStop}
            />
          )}
        </div>
      </div>
    </div>
  );
}

/** A setting shown as chosen while the node applies it, back to what the session says once it answers. */
function useSetting<T>(current: T, commit: (next: T) => Promise<unknown>) {
  const [shown, setShown] = useOptimistic(current);
  const [busy, startTransition] = useTransition();
  const set = (next: T) =>
    startTransition(async () => {
      setShown(next);
      await commit(next);
    });
  return [shown, set, busy] as const;
}

/** The composer of an open session: its model, mode and plan in the footer, and any question or plan it waits on. */
export function SessionComposer({
  nodeId,
  session,
  agent,
  items,
  onAnswer,
  onHeightChange,
}: {
  nodeId: string;
  session: Session;
  agent: Agent | undefined;
  items: Item[] | undefined;
  onAnswer: AnswerFn;
  onHeightChange?: (px: number) => void;
}) {
  const agents = useNode(nodeId)?.agents ?? [];
  const api = nodeApi(nodeId).sessions;
  const [text, setText] = useState("");
  const running = session.state === SessionState.RUNNING;

  const update = async (title: string, req: Partial<Omit<UpdateSessionRequest, "name" | "$typeName">>) => {
    const res = await attempt(title, () => api.updateSession({ name: session.name, ...req }));
    if (res) putSession(nodeId, res.session!);
  };
  const [choice, setChoice, choiceBusy] = useSetting<ModelChoice>(
    { agent: session.agent, model: session.model, options: session.options },
    (next) =>
      update("无法切换模型", {
        ...(next.model !== session.model ? { model: next.model } : {}),
        options: optionChanges(session.options, next.options),
      }),
  );
  const [mode, setMode, modeBusy] = useSetting(session.mode, (next) => update("无法切换模式", { mode: next }));
  const [plan, setPlan, planBusy] = useSetting(session.plan, (next) => update("无法切换计划模式", { plan: next }));

  const slots = usePromptSlots({
    item: pendingPrompt(items),
    agentTitle: agent?.title ?? session.agent,
    text,
    setText,
    onAnswer,
  });

  return (
    <Composer
      placeholder={slots.placeholder ?? (running ? `${agent?.title ?? session.agent} 正在工作…` : "继续对话")}
      running={running}
      text={text}
      onTextChange={setText}
      onSend={async (t) => (await attempt("发送失败", () => api.sendMessage({ session: session.name, text: t }))) !== undefined}
      onStop={() => void attempt("无法中断", () => api.interrupt({ session: session.name }))}
      attached={slots.attached}
      primary={slots.primary}
      onSubmit={slots.onSubmit}
      onHeightChange={onHeightChange}
      footer={
        <>
          <ModelPicker nodeId={nodeId} agents={agents} lockedAgent={session.agent} value={choice} onChange={setChoice} busy={choiceBusy} />
          {agent && (
            <>
              <ModeMenu agent={agent} value={mode} onChange={setMode} busy={modeBusy} />
              <PlanToggle agent={agent} value={plan} onChange={setPlan} busy={planBusy} />
            </>
          )}
          <ContextRing context={session.context} className="ms-auto" />
        </>
      }
    />
  );
}

// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerSurface.tsx.

import { ClockIcon, XIcon } from "lucide-react";
import { useEffect, useLayoutEffect, useOptimistic, useRef, useState, useTransition, type ReactNode } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session, type UpdateSessionRequest } from "@molchuan/proto/node/v1/session";

import { Button } from "~/components/ui/button";
import { optionChanges } from "~/lib/agentOptions";
import { markInterrupted } from "~/lib/notifications";
import { isMac } from "~/lib/platform";
import { useSetting, type DeviceSettings } from "~/lib/settings";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { timelineKey, useCommands, useNode } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt } from "~/state/toast";

import { useCommandMenu, type MenuSource } from "./CommandMenu";
import { ContextRing } from "./ContextRing";
import { ModelPicker, type ModelChoice } from "./ModelPicker";
import { ModeMenu } from "./ModeMenu";
import { pendingPrompt, usePromptSlots, type AnswerFn } from "./PendingPromptPanel";
import { PlanToggle } from "./PlanToggle";
import { queueOf, releases, setQueue, useQueue } from "./queue";
import { SendButton } from "./SendButton";

/** Whether a key sends: Enter, or with "mod-enter" only ⌘/Ctrl+Enter; Shift+Enter always breaks the line. */
export function isSendKey(e: Pick<KeyboardEvent, "key" | "shiftKey" | "metaKey" | "ctrlKey">, shortcut: DeviceSettings["sendShortcut"]): boolean {
  return e.key === "Enter" && !e.shiftKey && (shortcut === "enter" || (isMac ? e.metaKey : e.ctrlKey));
}

/**
 * The message box under a conversation. The send shortcut follows the
 * device settings; Esc stops a running turn. The text is the caller's when
 * it passes text and onTextChange; onSubmit, when passed, is what the send
 * shortcut and the send button do instead of sending. With queued, sending
 * while the agent works is allowed: onSend then queues the text.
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
  menu,
  queued,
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
  menu?: MenuSource; // the / and @ menus draw from it
  queued?: { items: string[]; onEdit(i: number): void; onRemove(i: number): void };
}) {
  const [ownText, setOwnText] = useState("");
  const text = heldText ?? ownText;
  const setText = onTextChange ?? setOwnText;
  const [caret, setCaret] = useState(text.length);
  const [sending, setSending] = useState(false);
  const sendShortcut = useSetting("sendShortcut");
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const movedCaret = useRef<number | null>(null);
  const canSend = text.trim() !== "" && (!running || queued !== undefined) && !sending && !disabled;

  const commandMenu = useCommandMenu(menu, text, caret, (next) => {
    setText(next.text);
    setCaret(next.caret);
    movedCaret.current = next.caret;
  });

  // A completion puts the caret after what it inserted, once the new text is in the textarea.
  useLayoutEffect(() => {
    if (movedCaret.current === null) return;
    inputRef.current!.setSelectionRange(movedCaret.current, movedCaret.current);
    movedCaret.current = null;
  });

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
    <div ref={rootRef} data-composer className={cn("relative", disabled && "opacity-60")}>
      {commandMenu.popup}
      {queued && queued.items.length > 0 && (
        <QueuedList
          {...queued}
          onEdit={(i) => {
            queued.onEdit(i);
            inputRef.current!.focus();
          }}
        />
      )}
      {/* A card over the input continues into it: one surface, the input's top edge the line between. */}
      {attached && <div className="rounded-t-composer border border-input border-b-0 bg-card pb-2">{attached}</div>}
      <div
        className={cn(
          "relative rounded-composer bg-card shadow-composer transition-shadow focus-within:shadow-composer-focus",
          attached && "rounded-t-none",
        )}
      >
        <div className="px-4 pt-3.5 pb-2">
          <textarea
            ref={inputRef}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setCaret(e.target.selectionStart);
            }}
            onSelect={(e) => setCaret(e.currentTarget.selectionStart)}
            onKeyDown={(e) => {
              if (isComposing(e.nativeEvent) || commandMenu.onKeyDown(e) || !isSendKey(e, sendShortcut)) return;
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
              queues={queued !== undefined}
              onSend={submit}
              onStop={onStop}
            />
          )}
        </div>
      </div>
    </div>
  );
}

/** Messages waiting for the turn to end, oldest first, each to take back into the input or drop. */
function QueuedList({ items, onEdit, onRemove }: { items: string[]; onEdit(i: number): void; onRemove(i: number): void }) {
  return (
    <ul aria-label="排队的消息" className="mb-2 flex flex-col gap-1">
      {items.map((item, i) => (
        <li key={i} className="flex items-center gap-2 rounded-lg bg-accent px-3 py-1.5 text-sm">
          <ClockIcon className="size-3.5 shrink-0 text-muted-foreground" />
          <span className="shrink-0 text-muted-foreground text-xs">排队中</span>
          <span className="min-w-0 flex-1 truncate">{item}</span>
          <Button variant="ghost" size="xs" onClick={() => onEdit(i)}>
            编辑
          </Button>
          <Button variant="ghost" size="icon-xs" aria-label="移出队列" onClick={() => onRemove(i)}>
            <XIcon />
          </Button>
        </li>
      ))}
    </ul>
  );
}

/** A setting shown as chosen while the node applies it, back to what the session says once it answers. */
function useOptimisticSetting<T>(current: T, commit: (next: T) => Promise<unknown>) {
  const [shown, setShown] = useOptimistic(current);
  const [busy, startTransition] = useTransition();
  const set = (next: T) =>
    startTransition(async () => {
      setShown(next);
      await commit(next);
    });
  return [shown, set, busy] as const;
}

/**
 * The composer of an open session: its model, mode, plan and context in the
 * footer, any question or plan it waits on, and the messages written while
 * it works, sent one by one as its turns end.
 */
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
  const commands = useCommands(nodeId, session, agent);
  const api = nodeApi(nodeId).sessions;
  const scope = timelineKey(nodeId, session.name);
  const queue = useQueue(scope);
  const [text, setText] = useState("");
  const running = session.state === SessionState.RUNNING;

  const update = async (title: string, req: Partial<Omit<UpdateSessionRequest, "name" | "$typeName">>) => {
    const res = await attempt(title, () => api.updateSession({ name: session.name, ...req }));
    if (res) putSession(nodeId, res.session!);
  };
  const [choice, setChoice, choiceBusy] = useOptimisticSetting<ModelChoice>(
    { agent: session.agent, model: session.model, options: session.options },
    (next) =>
      update("无法切换模型", {
        ...(next.model !== session.model ? { model: next.model } : {}),
        options: optionChanges(session.options, next.options),
      }),
  );
  const [mode, setMode, modeBusy] = useOptimisticSetting(session.mode, (next) => update("无法切换模式", { mode: next }));
  const [plan, setPlan, planBusy] = useOptimisticSetting(session.plan, (next) => update("无法切换计划模式", { plan: next }));

  const send = async (t: string) => (await attempt("发送失败", () => api.sendMessage({ session: session.name, text: t }))) !== undefined;

  // The node takes no message during a turn: the first queued one goes when a turn ends well.
  // Messages are queued only during a turn, so a session first seen with a queue was running
  // when they were: a turn that ended while another session was open, or before a reload, releases too.
  const seen = useRef<{ scope: string; state: SessionState }>(undefined);
  const stopped = useRef(false);
  useEffect(() => {
    const prev = seen.current?.scope === scope ? seen.current.state : SessionState.RUNNING;
    seen.current = { scope, state: session.state };
    const stoppedHere = stopped.current;
    if (session.state !== SessionState.RUNNING) stopped.current = false;
    const [first, ...rest] = queueOf(scope);
    if (!releases(prev, session.state, stoppedHere) || first === undefined) return;
    setQueue(scope, rest);
    void send(first).then((sent) => {
      if (!sent) setQueue(scope, [first, ...queueOf(scope)]);
    });
  }, [scope, session.state]);

  const slots = usePromptSlots({
    item: pendingPrompt(items),
    agentTitle: agent?.title ?? session.agent,
    text,
    setText,
    onAnswer,
  });

  return (
    <Composer
      placeholder={slots.placeholder ?? (running ? "继续输入，回合结束后自动发送" : "继续对话")}
      running={running}
      text={text}
      onTextChange={setText}
      onSend={async (t) => {
        if (!running) return send(t);
        setQueue(scope, [...queue, t]);
        return true;
      }}
      onStop={() => {
        stopped.current = true;
        markInterrupted(scope);
        void attempt("无法中断", () => api.interrupt({ session: session.name }));
      }}
      attached={slots.attached}
      primary={slots.primary}
      onSubmit={slots.onSubmit}
      onHeightChange={onHeightChange}
      menu={{ nodeId, workspace: session.workspace, commands }}
      queued={{
        items: queue,
        onEdit: (i) => {
          setText(text ? `${queue[i]}\n${text}` : queue[i]!);
          setQueue(scope, queue.toSpliced(i, 1));
        },
        onRemove: (i) => setQueue(scope, queue.toSpliced(i, 1)),
      }}
      footer={
        <>
          <ModelPicker nodeId={nodeId} agents={agents} lockedAgent={session.agent} value={choice} onChange={setChoice} busy={choiceBusy} />
          {agent && (
            <>
              <ModeMenu agent={agent} value={mode} onChange={setMode} busy={modeBusy} />
              <PlanToggle agent={agent} value={plan} onChange={setPlan} busy={planBusy} />
            </>
          )}
          <ContextRing nodeId={nodeId} session={session} items={items} commands={commands} onSend={(t) => void send(t)} className="ms-auto" />
        </>
      }
    />
  );
}

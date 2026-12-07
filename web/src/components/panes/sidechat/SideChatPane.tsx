import { useNavigate } from "@tanstack/react-router";
import {
  ArrowUpIcon,
  ChevronDownIcon,
  ExternalLinkIcon,
  GitForkIcon,
  MessageCircleIcon,
  PlusIcon,
  QuoteIcon,
  ShieldQuestionIcon,
  SquareIcon,
  XIcon,
} from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { PromptState } from "@trizano/proto/node/v1/item";
import { SessionState } from "@trizano/proto/node/v1/session";

import { Markdown } from "~/components/Markdown";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { isSendKey } from "~/components/session/composer/Composer";
import { interruptWithWithdraw } from "~/components/session/composer/EditConfirmDialog";
import { usePendingPrompts, usePromptSlots } from "~/components/session/composer/PendingPromptPanel";
import { anchorCache, anchorRow, restoreBy, type ScrollAnchor } from "~/components/session/timeline/scrollAnchor";
import { useSessionHandlers } from "~/components/session/useSessionHandlers";
import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { annotationExcerpt, formatAnnotationsForPrompt, type TextAnnotation } from "~/lib/annotations";
import { readText, removeItem, writeText } from "~/lib/safeStorage";
import { markSeen } from "~/lib/seen";
import { useSetting } from "~/lib/settings";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { annotationsStore, useScopeAnnotations } from "~/state/annotations";
import { unsentText, updateDraft, useDraft, type PromptDraft } from "~/state/drafts";
import { panes, usePaneViewOf } from "~/state/panes";
import { sessionIdOf, useNode, useSession, useTimeline } from "~/state/store";
import { openTimeline, putSession } from "~/state/sync";
import { attempt } from "~/state/toast";

/** Within this many pixels of the bottom the list follows what streams in; further up it stays where it was read. */
const FOLLOW_PX = 48;
/** Where the reader left each side chat scrolled up, preserved across delayed pane unmount. */
const sideAnchors = anchorCache();

function anchorOf(scroller: HTMLElement): ScrollAnchor | undefined {
  const rows = scroller.querySelectorAll<HTMLElement>("[data-item-id]");
  const viewTop = scroller.getBoundingClientRect().top;
  const box = (i: number) => {
    const r = rows[i]!.getBoundingClientRect();
    return { top: r.top - viewTop, bottom: r.bottom - viewTop };
  };
  const i = anchorRow(rows.length, box);
  return i === undefined ? undefined : { itemId: rows[i]!.dataset.itemId!, offset: box(i).top };
}

function restoreAnchor(scroller: HTMLElement, anchor: ScrollAnchor): boolean {
  const row = scroller.querySelector(`[data-item-id="${CSS.escape(anchor.itemId)}"]`);
  if (!row) return false;
  scroller.scrollTop += restoreBy(anchor, row.getBoundingClientRect().top - scroller.getBoundingClientRect().top);
  return true;
}

/** The side session of a conversation, kept in this tab across a reload. */
const sideKey = (scope: string) => `trizano:sidechat:${scope}`;

/** Where the excerpts picked to ask about in the side chat of a conversation wait for the question. */
const quotesScope = (scope: string) => `sidechat:${scope}`;

/** Opens the side chat of scope with a quote from the conversation attached to its next question. */
export function askInSideChat(scope: string, itemId: string, quote: string) {
  annotationsStore.add(quotesScope(scope), itemId, quote, "");
  panes.open(scope, "sidechat");
}

/**
 * Lightweight Side-Chat pane: lets the user ask clarifying questions or branch
 * off a quick parallel thread in the right pane without polluting the main
 * session's context window. What its agent asks or wants approved shows over
 * its input; the files and commands its messages name open in the main
 * session's panes.
 */
export function SideChatPane({ scope, nodeId, session, workspace }: PaneProps) {
  const navigate = useNavigate();
  const [sideName, setSideName] = useState<string | undefined>(() => readText(sideKey(scope), "session") ?? undefined);
  const draftScope = `sidechat:${scope}`;
  const { text: draft, prompt: promptDraft } = useDraft(draftScope);
  const setDraft = (text: string) => updateDraft(draftScope, (d) => ({ ...d, text }));
  const [busy, setBusy] = useState(false);
  const [stops, setStops] = useState(0);
  const stopping = stops > 0;
  const inFlight = useRef(false);
  const scrollRef = useRef<HTMLDivElement>(null);
  const pinned = useRef(true);
  const restoredKey = useRef("");
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const sendShortcut = useSetting("sendShortcut");
  const quotes = useScopeAnnotations(quotesScope(scope));
  const asked = usePaneViewOf(scope).asked === "sidechat";

  useEffect(() => {
    if (!asked) return;
    inputRef.current!.focus();
    panes.focused(scope);
  }, [asked, scope]);

  useEffect(() => {
    setSideName(readText(sideKey(scope), "session") ?? undefined);
  }, [scope]);

  const sideSession = useSession(nodeId, sideName ?? "");
  const sideTimeline = useTimeline(nodeId, sideName ?? "");
  const agent = useNode(nodeId)?.agents.find((a) => a.id === sideSession?.agent);
  const running = sideSession?.state === SessionState.RUNNING;
  const handlers = useSessionHandlers(nodeId, sideName ?? "", scope);
  const items = sideTimeline?.items;
  const scrollKey = sideName ? `${nodeId}/${sideName}` : "";

  useEffect(() => {
    if (sideName) void attempt("无法打开侧栏对话", () => openTimeline(nodeId, sideName));
  }, [nodeId, sideName]);

  // On screen, what it says counts as seen, as in the session view.
  const rev = sideSession?.rev;
  useEffect(() => {
    if (sideName && rev !== undefined) markSeen(nodeId, sideName, rev);
  }, [nodeId, sideName, rev]);

  useLayoutEffect(() => {
    const el = scrollRef.current;
    if (!el || !items || !scrollKey) return;
    if (restoredKey.current !== scrollKey) {
      restoredKey.current = scrollKey;
      const anchor = sideAnchors.get(scrollKey);
      if (anchor && restoreAnchor(el, anchor)) {
        pinned.current = false;
        return;
      }
      pinned.current = true;
    }
    if (pinned.current) el.scrollTop = el.scrollHeight;
  }, [items, scrollKey]);

  const pending = usePendingPrompts(items);
  const slots = usePromptSlots({
    item: pending.item,
    nav: pending.nav,
    agentTitle: agent?.title ?? sideSession?.agent ?? "",
    text: draft,
    setText: setDraft,
    held: promptDraft,
    setHeld: (f: (d: PromptDraft | undefined) => PromptDraft) => updateDraft(draftScope, (d) => ({ ...d, prompt: f(d.prompt) })),
    onAnswer: handlers.onAnswer,
  });

  const bindSide = (name: string) => {
    writeText(sideKey(scope), name, "session");
    setSideName(name);
  };

  const forkFromMain = async () => {
    setBusy(true);
    const res = await attempt("无法创建侧栏追问", () =>
      nodeApi(nodeId).sessions.forkSession({
        session: session.name,
        cutoffTurn: 0,
        title: `${session.title} · 侧栏追问`,
      }),
    );
    setBusy(false);
    if (res?.session) {
      putSession(nodeId, res.session);
      bindSide(res.session.name);
    }
  };

  const startFresh = () => {
    removeItem(sideKey(scope), "session");
    setSideName(undefined);
  };

  /**
   * Sends once at a time, and not while the side agent works: the button stops it then.
   * The excerpts go with the question; those picked while it is on its way stay for the next one.
   */
  const send = async () => {
    if (!draft.trim() || inFlight.current || running) return;
    const sent = quotes;
    const text = formatAnnotationsForPrompt(sent, draft);
    inFlight.current = true;
    setBusy(true);
    try {
      if (!sideName || !sideSession) {
        const res = await attempt("无法创建侧栏对话", () =>
          nodeApi(nodeId).sessions.createSession({
            workspace: workspace.name,
            agent: session.agent,
            model: session.model,
            mode: session.mode,
            title: `${session.title} · 侧栏`,
            text,
          }),
        );
        if (!res?.session) return;
        putSession(nodeId, res.session);
        bindSide(res.session.name);
      } else if (!(await attempt("发送失败", () => nodeApi(nodeId).sessions.sendMessage({ session: sideName, text })))) {
        return;
      }
      pinned.current = true;
      if (scrollKey) sideAnchors.delete(scrollKey);
      updateDraft(draftScope, (d) => ({ ...d, text: unsentText(d.text, draft) }));
      for (const q of sent) annotationsStore.remove(quotesScope(scope), q.id);
    } finally {
      inFlight.current = false;
      setBusy(false);
    }
  };

  const stop = () => {
    if (!sideName) return;
    setStops((n) => n + 1);
    void interruptWithWithdraw(nodeId, sideName, draftScope, "无法停止").finally(() => setStops((n) => n - 1));
  };

  return (
    <PaneFrame
      scope={scope}
      kind="sidechat"
      title="侧栏对话"
      actions={
        <>
          {sideName && sideSession && (
            <PaneButton
              icon={ExternalLinkIcon}
              label="在主视图打开"
              onClick={() =>
                void navigate({
                  to: "/s/$node/$session",
                  params: { node: nodeId, session: sessionIdOf(sideName) },
                })
              }
            />
          )}
          <PaneButton icon={PlusIcon} label="新建空白侧栏对话" onClick={startFresh} />
        </>
      }
    >
      <div className="flex min-h-0 flex-1 flex-col">
        <div
          ref={scrollRef}
          onScroll={(e) => {
            const el = e.currentTarget;
            pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < FOLLOW_PX;
            if (!scrollKey) return;
            if (pinned.current) {
              sideAnchors.delete(scrollKey);
              return;
            }
            const anchor = anchorOf(el);
            if (anchor) sideAnchors.set(scrollKey, anchor);
          }}
          className="pane-scroll min-h-0 flex-1 overflow-y-auto px-3 py-3"
        >
          {!sideName || !sideSession ? (
            <div className="flex h-full flex-col items-center justify-center gap-3 px-4 text-center">
              <MessageCircleIcon className="size-7 text-muted-foreground/50" />
              <div className="space-y-1">
                <p className="font-medium text-foreground text-sm">不污染主会话上下文的独立追问</p>
                <p className="text-muted-foreground text-xs">
                  在下方直接提问会新建独立会话，也可以一键从当前会话上下文分叉出来追问细节。
                </p>
              </div>
              <Button variant="outline" size="xs" disabled={busy || session.state === SessionState.RUNNING} onClick={() => void forkFromMain()}>
                <GitForkIcon className="size-3.5" />
                基于当前上下文分叉追问
              </Button>
            </div>
          ) : !sideTimeline ? (
            <div className="flex h-32 items-center justify-center">
              <Spinner />
            </div>
          ) : (
            <div className="flex flex-col gap-3">
              {sideTimeline.items.map((it) => {
                switch (it.body.case) {
                  case "user":
                    return (
                      <div key={it.id} data-item-id={it.id} className="flex justify-end">
                        <div className="max-w-[88%] whitespace-pre-wrap break-words rounded-xl bg-message px-3 py-2 text-message-foreground text-xs leading-relaxed">
                          {it.body.value.text}
                        </div>
                      </div>
                    );
                  case "text":
                    return (
                      <div key={it.id} data-item-id={it.id} className="text-xs leading-relaxed">
                        <Markdown
                          text={it.body.value.text}
                          onOpenFile={handlers.onOpenFile}
                          onRunCommand={handlers.onRunCommand}
                          resolveMediaUrl={handlers.resolveMediaUrl}
                        />
                      </div>
                    );
                  case "tool":
                    return (
                      <div key={it.id} data-item-id={it.id} className="rounded-lg border border-border bg-accent/40 px-2.5 py-1.5 font-mono text-[11px] text-muted-foreground truncate">
                        {it.body.value.title || it.body.value.name}
                      </div>
                    );
                  case "prompt":
                    return (
                      <p key={it.id} data-item-id={it.id} className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
                        <ShieldQuestionIcon className="size-3 shrink-0" />
                        <span className="truncate">
                          {it.body.value.state === PromptState.PENDING ? "等待你的回应：" : "已回应："}
                          {it.body.value.title}
                        </span>
                      </p>
                    );
                  case "notice":
                    return (
                      <p key={it.id} data-item-id={it.id} className="text-[11px] text-muted-foreground">
                        {it.body.value.text}
                      </p>
                    );
                  default:
                    return null;
                }
              })}
              {running && !slots.attached && (
                <div className="flex items-center gap-2 text-muted-foreground text-xs">
                  <Spinner className="size-3" />
                  <span>正在思考…</span>
                </div>
              )}
            </div>
          )}
        </div>

        <div className="border-divider border-t p-2">
          {quotes.length > 0 && <SideQuotes scope={scope} quotes={quotes} />}
          {slots.attached && (
            <div className="max-h-[50%] overflow-y-auto rounded-t-xl border border-input border-b-0 bg-card pb-2 text-xs">{slots.attached}</div>
          )}
          <div className={cn("flex items-end gap-1.5 rounded-xl border border-input bg-card px-2.5 py-1.5", slots.attached && "rounded-t-none")}>
            <textarea
              ref={inputRef}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (isComposing(e.nativeEvent) || !isSendKey(e, sendShortcut)) return;
                e.preventDefault();
                if (slots.onSubmit) slots.onSubmit();
                else void send();
              }}
              rows={1}
              placeholder={
                slots.placeholder ??
                (running
                  ? "侧栏智能体正在工作…"
                  : quotes.length > 0
                    ? "就所选片段提问…"
                    : sideName
                      ? "继续侧栏追问…"
                      : "输入独立问题，回车发送…")
              }
              className="field-sizing-content max-h-28 min-h-7 flex-1 resize-none bg-transparent py-1 text-xs leading-relaxed outline-none placeholder:text-placeholder"
            />
            {slots.primary ??
              (running && sideName ? (
                <Button
                  type="button"
                  size="icon-xs"
                  variant="outline"
                  aria-label={stopping ? "正在停止… 再按一次强制结束" : "停止侧栏对话"}
                  title={stopping ? "正在停止… 再按一次强制结束" : "停止侧栏对话"}
                  className={cn(stopping && "animate-pulse")}
                  onClick={stop}
                >
                  <SquareIcon className="size-3 fill-current" />
                </Button>
              ) : (
                <Button
                  type="button"
                  size="icon-xs"
                  disabled={!draft.trim() || busy}
                  aria-label="发送"
                  className="shrink-0"
                  onClick={() => void send()}
                >
                  <ArrowUpIcon className="size-3.5" />
                </Button>
              ))}
          </div>
        </div>
      </div>
    </PaneFrame>
  );
}

/**
 * The excerpts the next question is about, folded into one chip that opens
 * their list; each leads back to where it was said in the conversation.
 */
function SideQuotes({ scope, quotes }: { scope: string; quotes: TextAnnotation[] }) {
  const [open, setOpen] = useState(false);
  const mode = usePaneViewOf(scope).mode;
  const jump = (itemId: string) => {
    // A pane over the conversation steps aside so the jump shows.
    if (mode !== "columns") panes.setAway(scope, true);
    panes.showInTimeline(scope, itemId);
  };

  return (
    <div className="mb-1.5 flex flex-col gap-1">
      {open && (
        <ul aria-label="已选文本片段" className="flex max-h-40 flex-col gap-0.5 overflow-y-auto rounded-lg border border-border bg-card p-1">
          {quotes.map((q) => (
            <li key={q.id} className="flex items-center gap-1">
              <button
                type="button"
                title={q.quote}
                onClick={() => jump(q.itemId)}
                className="min-w-0 flex-1 cursor-pointer truncate rounded px-1.5 py-1 text-left text-[11px] text-foreground/90 hover:bg-accent"
              >
                {annotationExcerpt(q.quote, 80)}
              </button>
              <button
                type="button"
                aria-label="移除片段"
                onClick={() => annotationsStore.remove(quotesScope(scope), q.id)}
                className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <XIcon className="size-3" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex items-center gap-0.5 self-start rounded-lg border border-border bg-card py-0.5 ps-2 pe-0.5 text-[11px]">
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen((o) => !o)}
          className="inline-flex cursor-pointer items-center gap-1.5 text-foreground"
        >
          <QuoteIcon className="size-3 text-muted-foreground" />
          <span>{quotes.length} 个已选文本片段</span>
          <ChevronDownIcon className={cn("size-3 text-muted-foreground transition-transform", open && "rotate-180")} />
        </button>
        <button
          type="button"
          aria-label="移除全部片段"
          onClick={() => annotationsStore.clear(quotesScope(scope))}
          className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <XIcon className="size-3" />
        </button>
      </div>
    </div>
  );
}

import { useNavigate } from "@tanstack/react-router";
import { ArrowUpIcon, ExternalLinkIcon, GitForkIcon, MessageCircleIcon, PlusIcon, SquareIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { SessionState } from "@molchuan/proto/node/v1/session";

import { Markdown } from "~/components/Markdown";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { sessionIdOf, useSession, useTimeline } from "~/state/store";
import { loadTimeline, putSession } from "~/state/sync";
import { attempt } from "~/state/toast";

const sideSessionMap = new Map<string, string>();

/**
 * Lightweight Side-Chat pane: lets the user ask clarifying questions or branch
 * off a quick parallel thread in the right pane without polluting the main
 * session's context window.
 */
export function SideChatPane({ scope, nodeId, session, workspace }: PaneProps) {
  const navigate = useNavigate();
  const [sideName, setSideName] = useState<string | undefined>(() => sideSessionMap.get(scope));
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const scrollRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setSideName(sideSessionMap.get(scope));
  }, [scope]);

  const sideSession = useSession(nodeId, sideName ?? "");
  const sideTimeline = useTimeline(nodeId, sideName ?? "");
  const running = sideSession?.state === SessionState.RUNNING;

  useEffect(() => {
    if (sideName) void loadTimeline(nodeId, sideName);
  }, [nodeId, sideName]);

  useEffect(() => {
    const el = scrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [sideTimeline?.items]);

  const bindSide = (name: string) => {
    sideSessionMap.set(scope, name);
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
    sideSessionMap.delete(scope);
    setSideName(undefined);
  };

  const send = async () => {
    const text = draft.trim();
    if (!text || busy) return;
    setBusy(true);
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
      setBusy(false);
      if (res?.session) {
        putSession(nodeId, res.session);
        bindSide(res.session.name);
        setDraft("");
      }
      return;
    }
    const ok = await attempt("发送失败", () =>
      nodeApi(nodeId).sessions.sendMessage({ session: sideName, text }),
    );
    setBusy(false);
    if (ok) setDraft("");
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
        <div ref={scrollRef} className="pane-scroll min-h-0 flex-1 overflow-y-auto px-3 py-3">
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
                      <div key={it.id} className="flex justify-end">
                        <div className="max-w-[88%] whitespace-pre-wrap break-words rounded-xl bg-message px-3 py-2 text-message-foreground text-xs leading-relaxed">
                          {it.body.value.text}
                        </div>
                      </div>
                    );
                  case "text":
                    return (
                      <div key={it.id} className="text-xs leading-relaxed">
                        <Markdown text={it.body.value.text} />
                      </div>
                    );
                  case "tool":
                    return (
                      <div key={it.id} className="rounded-lg border border-border bg-accent/40 px-2.5 py-1.5 font-mono text-[11px] text-muted-foreground truncate">
                        {it.body.value.title || it.body.value.name}
                      </div>
                    );
                  case "notice":
                    return (
                      <p key={it.id} className="text-[11px] text-muted-foreground">
                        {it.body.value.text}
                      </p>
                    );
                  default:
                    return null;
                }
              })}
              {running && (
                <div className="flex items-center gap-2 text-muted-foreground text-xs">
                  <Spinner className="size-3" />
                  <span>正在思考…</span>
                </div>
              )}
            </div>
          )}
        </div>

        <div className="border-divider border-t p-2">
          <div className="flex items-end gap-1.5 rounded-xl border border-input bg-card px-2.5 py-1.5">
            <textarea
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (isComposing(e.nativeEvent)) return;
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  void send();
                }
              }}
              rows={1}
              placeholder={sideName ? "继续侧栏追问…" : "输入独立问题，回车发送…"}
              className="field-sizing-content max-h-28 min-h-7 flex-1 resize-none bg-transparent py-1 text-xs leading-relaxed outline-none placeholder:text-placeholder"
            />
            {running && sideName ? (
              <Button
                type="button"
                size="icon-xs"
                variant="outline"
                aria-label="停止侧栏对话"
                onClick={() => void attempt("无法停止", () => nodeApi(nodeId).sessions.interrupt({ session: sideName }))}
              >
                <SquareIcon className="size-3 fill-current" />
              </Button>
            ) : (
              <Button
                type="button"
                size="icon-xs"
                disabled={!draft.trim() || busy}
                aria-label="发送"
                className={cn("shrink-0")}
                onClick={() => void send()}
              >
                <ArrowUpIcon className="size-3.5" />
              </Button>
            )}
          </div>
        </div>
      </div>
    </PaneFrame>
  );
}

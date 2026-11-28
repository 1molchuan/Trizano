import { Link } from "@tanstack/react-router";
import { FolderIcon, ServerIcon, SquareTerminalIcon, Trash2Icon } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import type { Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import { OptionPicker } from "~/components/OptionPicker";
import { AgentGlyph, SessionIndicator } from "~/components/SessionBits";
import { Composer } from "~/components/session/Composer";
import { TimelineItem, type ItemActions } from "~/components/session/TimelineItem";
import { TerminalDrawer } from "~/components/terminal/TerminalDrawer";
import { Button } from "~/components/ui/button";
import { SidebarTrigger } from "~/components/ui/sidebar";
import { Spinner } from "~/components/ui/spinner";
import { nodeApi } from "~/rpc/client";
import { useAppStore, useNode, useSession, useTimeline } from "~/state/store";
import { loadTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

export function SessionView({ nodeId, sessionName }: { nodeId: string; sessionName: string }) {
  const node = useNode(nodeId);
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const live = useAppStore((s) => s.stream === "live");
  const [terminalOpen, setTerminalOpen] = useState(false);

  useEffect(() => {
    if (live && node) void attempt("无法打开会话", () => loadTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName, node !== undefined]);

  useEffect(() => {
    const toggle = (e: KeyboardEvent) => {
      if (e.ctrlKey && e.key === "`") {
        e.preventDefault();
        setTerminalOpen((open) => !open);
      }
    };
    window.addEventListener("keydown", toggle);
    return () => window.removeEventListener("keydown", toggle);
  }, []);

  if (!node || !session) {
    return (
      <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">
        {live ? "找不到这个会话" : <Spinner />}
      </div>
    );
  }

  const workspace = node.workspaces[session.workspace];
  const agent = node.agents.find((a) => a.id === session.agent);
  const api = nodeApi(nodeId).sessions;
  const running = session.state === SessionState.RUNNING;
  const actions: ItemActions = {
    answer: (item, option, answers) =>
      void attempt("无法回应", () =>
        api.answerPrompt({ session: session.name, item: item.id, option, answers: answers?.map((answer) => ({ answer })) }),
      ),
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex h-[52px] shrink-0 items-center gap-2 border-border border-b px-3">
        <SidebarTrigger className="md:hidden" />
        <AgentGlyph agent={session.agent} />
        <h1 className="min-w-0 truncate font-medium text-sm">{session.title}</h1>
        <SessionIndicator session={session} />
        <span className="ml-1 hidden min-w-0 items-center gap-1.5 truncate text-muted-foreground text-xs sm:flex">
          <ServerIcon className="size-3" />
          {node.node.title}
          <FolderIcon className="ml-1 size-3" />
          <span className="truncate" title={workspace?.path}>
            {workspace?.title}
          </span>
        </span>
        <div className="flex-1" />
        <Button
          variant={terminalOpen ? "secondary" : "ghost"}
          size="icon-sm"
          onClick={() => setTerminalOpen((open) => !open)}
          aria-label="终端"
          aria-pressed={terminalOpen}
          title="终端（Ctrl+`）"
        >
          <SquareTerminalIcon />
        </Button>
        <DeleteButton nodeId={nodeId} session={session} />
      </header>
      <Timeline items={timeline?.items} actions={actions} />
      <div className="mx-auto w-full max-w-3xl shrink-0 px-3 pb-3 sm:px-5">
        {session.state === SessionState.FAILED && session.error && (
          <p className="mb-2 rounded-lg border border-destructive/30 bg-destructive/6 px-3 py-2 text-destructive-foreground text-xs">
            {session.error}
          </p>
        )}
        <Composer
          placeholder={running ? `${agent?.title ?? session.agent} 正在工作…` : "继续对话"}
          running={running}
          onSend={async (text) =>
            (await attempt("发送失败", () => api.sendMessage({ session: session.name, text }))) !== undefined
          }
          onStop={() => void attempt("无法中断", () => api.interrupt({ session: session.name }))}
          footer={
            agent && (
              <>
                {agent.models.length > 0 && (
                  <OptionPicker
                    kind="model"
                    value={session.model}
                    options={agent.models}
                    onChange={(model) => void attempt("无法切换模型", () => api.updateSession({ name: session.name, model }))}
                  />
                )}
                <OptionPicker
                  kind="mode"
                  value={session.mode}
                  options={agent.modes}
                  onChange={(mode) => void attempt("无法切换模式", () => api.updateSession({ name: session.name, mode }))}
                />
              </>
            )
          }
        />
      </div>
      {terminalOpen && (
        <TerminalDrawer
          key={`${nodeId}/${session.workspace}`}
          nodeId={nodeId}
          workspace={session.workspace}
          onClose={() => setTerminalOpen(false)}
        />
      )}
    </div>
  );
}

function Timeline({ items, actions }: { items: Item[] | undefined; actions: ItemActions }) {
  const scroller = useRef<HTMLDivElement>(null);
  const pinned = useRef(true);

  // Follow new output while the reader is at the bottom; leave them be once they scroll up.
  useLayoutEffect(() => {
    const el = scroller.current;
    if (el && pinned.current) el.scrollTop = el.scrollHeight;
  }, [items]);

  if (!items) {
    return (
      <div className="flex flex-1 items-center justify-center">
        <Spinner />
      </div>
    );
  }
  return (
    <div
      ref={scroller}
      className="min-h-0 flex-1 overflow-y-auto overscroll-y-contain px-3 sm:px-5"
      onScroll={(e) => {
        const el = e.currentTarget;
        pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
      }}
    >
      <div className="mx-auto flex w-full max-w-3xl min-w-0 flex-col gap-3 py-4">
        {items.map((it) => (
          <TimelineItem key={it.id} item={it} actions={actions} />
        ))}
      </div>
    </div>
  );
}

function DeleteButton({ nodeId, session }: { nodeId: string; session: Session }) {
  return (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label="删除会话"
      title="删除会话"
      render={<Link to="/" />}
      onClick={(e) => {
        if (!window.confirm(`删除会话「${session.title}」？对话记录会一起删除。`)) {
          e.preventDefault();
          return;
        }
        void attempt("无法删除会话", () => nodeApi(nodeId).sessions.deleteSession({ name: session.name }));
      }}
    >
      <Trash2Icon />
    </Button>
  );
}

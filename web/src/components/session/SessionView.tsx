// Frame follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/ChatView.tsx.

import { useCallback, useEffect, useState } from "react";

import { ChatHeader } from "~/components/session/ChatHeader";
import { SessionComposer } from "~/components/session/composer/Composer";
import type { AnswerFn } from "~/components/session/composer/PendingPromptPanel";
import { Timeline } from "~/components/session/timeline/Timeline";
import { TerminalDrawer } from "~/components/terminal/TerminalDrawer";
import { Spinner } from "~/components/ui/spinner";
import { markSeen } from "~/lib/seen";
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
  const [composerHeight, setComposerHeight] = useState(0);

  useEffect(() => {
    if (live && node) void attempt("无法打开会话", () => loadTimeline(nodeId, sessionName));
  }, [live, nodeId, sessionName, node !== undefined]);

  // What is on screen counts as seen, including what arrives while it stays open.
  const rev = session?.rev;
  useEffect(() => {
    if (rev !== undefined) markSeen(nodeId, sessionName, rev);
  }, [nodeId, sessionName, rev]);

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

  const onAnswer: AnswerFn = useCallback(
    async (item, option, answers, text) =>
      (await attempt("无法回应", () =>
        nodeApi(nodeId).sessions.answerPrompt({
          session: sessionName,
          item: item.id,
          option,
          answers: answers?.map((answer) => ({ answer })),
          text,
        }),
      )) !== undefined,
    [nodeId, sessionName],
  );

  if (!node || !session) {
    return (
      <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">
        {live ? "找不到这个会话" : <Spinner />}
      </div>
    );
  }

  const agent = node.agents.find((a) => a.id === session.agent);
  return (
    <div className="relative flex min-h-0 flex-1 flex-col bg-background">
      <ChatHeader
        nodeId={nodeId}
        node={node}
        session={session}
        agent={agent}
        terminalOpen={terminalOpen}
        onTerminalOpenChange={setTerminalOpen}
      />
      <div className="relative flex min-h-0 flex-1">
        <Timeline
          nodeId={nodeId}
          session={session}
          agent={agent}
          items={timeline?.items}
          onAnswer={onAnswer}
          bottomInset={composerHeight}
        />
        {/* The page shows through above the composer and is covered from its middle down, so nothing scrolls by beneath it. */}
        <div className="chat-lane pointer-events-none absolute inset-x-0 bottom-0 z-20 bg-linear-to-t from-50% from-background to-transparent pb-3">
          <div className="chat-content pointer-events-auto">
            <SessionComposer
              nodeId={nodeId}
              session={session}
              agent={agent}
              items={timeline?.items}
              onAnswer={onAnswer}
              onHeightChange={setComposerHeight}
            />
          </div>
        </div>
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

// The composer under a subagent's overlay: a delegated child session takes
// follow-ups like any session; a native subagent can only be stopped.

import { TaskState } from "@molchuan/proto/node/v1/session";

import { ReadOnlySubagentComposer, SessionComposer } from "~/components/session/composer/Composer";
import { useSessionHandlers } from "~/components/session/useSessionHandlers";
import type { SubagentRef } from "~/lib/subagents";
import { nodeApi } from "~/rpc/client";
import { panes, wsKey } from "~/state/panes";
import type { SplitSide } from "~/state/split";
import { useNode, useSession, useTasks, useTimeline } from "~/state/store";
import { attempt } from "~/state/toast";

export function DelegatedSubagentComposer({
  nodeId,
  sessionName,
  scope,
  side,
  onOpenSubagent,
  onHeightChange,
}: {
  nodeId: string;
  sessionName: string;
  scope: string;
  side?: SplitSide;
  onOpenSubagent: (ref: SubagentRef) => void;
  onHeightChange: (px: number) => void;
}) {
  const node = useNode(nodeId);
  const session = useSession(nodeId, sessionName);
  const timeline = useTimeline(nodeId, sessionName);
  const handlers = useSessionHandlers(nodeId, sessionName, scope);
  const agent = node?.agents.find((a) => a.id === session?.agent);

  if (!session) {
    return <ReadOnlySubagentComposer message="子代理会话不可用，关闭浮层后可在主会话继续" onHeightChange={onHeightChange} />;
  }

  return (
    <SessionComposer
      key={`${nodeId}/${sessionName}`}
      nodeId={nodeId}
      session={session}
      agent={agent}
      items={timeline?.items}
      onAnswer={handlers.onAnswer}
      onReview={(path) => (path ? panes.openFile(scope, wsKey(nodeId, session.workspace), path) : panes.open(scope, "files"))}
      markdown={handlers}
      placeholder="继续和子代理对话"
      onOpenSubagent={onOpenSubagent}
      onHeightChange={onHeightChange}
      side={side}
    />
  );
}

export function NativeSubagentComposer({
  nodeId,
  sessionName,
  toolItemId,
  onHeightChange,
}: {
  nodeId: string;
  sessionName: string;
  toolItemId: string;
  onHeightChange: (px: number) => void;
}) {
  const tasks = useTasks(nodeId, sessionName);
  const task = tasks.find((t) => t.toolItem === toolItemId);
  const canStop = task?.state === TaskState.RUNNING && task.stoppable;

  return (
    <ReadOnlySubagentComposer
      message="原生子代理不支持直接追问，关闭浮层后可在主会话继续"
      onStop={
        canStop
          ? async () => {
              await attempt("无法停止子代理", () => nodeApi(nodeId).sessions.stopTask({ name: task.name }));
            }
          : undefined
      }
      onHeightChange={onHeightChange}
    />
  );
}

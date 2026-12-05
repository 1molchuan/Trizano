// Helpers for sending a project todo or launching a plan implementation into
// the current session, a new session, or a new git worktree session.

import type { Plan } from "@trizano/proto/node/v1/knowledge";
import { SendMode, SessionState, type Session } from "@trizano/proto/node/v1/session";

import { prefsOf, resolvePrefs } from "~/lib/prefs";
import { parseJSON, readText } from "~/lib/safeStorage";
import { nodeApi } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

import { makeWorktreeBranch } from "./logic";

function readNodePrefs(nodeId: string) {
  const raw = readText(`trizano:new-session:${nodeId}`);
  return raw === null ? undefined : parseJSON(raw, prefsOf);
}

/** Sends text to an existing session (queued while running, normal while idle). */
export async function sendToCurrentSession(nodeId: string, session: Session, text: string): Promise<boolean> {
  const mode = session.state === SessionState.RUNNING ? SendMode.QUEUE : SendMode.UNSPECIFIED;
  const res = await attempt("发送失败", () =>
    nodeApi(nodeId).sessions.sendMessage({ session: session.name, text, mode }),
  );
  if (!res) return false;
  toast(mode === SendMode.QUEUE ? "已加入当前会话排队" : "已发送到当前会话", undefined, { tone: "success", duration: 2200 });
  return true;
}

/** Creates a new session (optionally in a fresh git worktree) using the node's remembered agent prefs. */
export async function createKnowledgeSession(
  nodeId: string,
  workspace: string,
  text: string,
  opts: { worktreePrefix?: "todo" | "plan"; worktreeTitle?: string } = {},
): Promise<Session | undefined> {
  const agents = useAppStore.getState().nodes[nodeId]?.agents ?? [];
  const choice = resolvePrefs(readNodePrefs(nodeId), agents);
  if (!choice) {
    toast("无法创建会话", "这台机器上没有可用的智能体", { tone: "error" });
    return undefined;
  }
  const worktreeBranch = opts.worktreePrefix
    ? makeWorktreeBranch(opts.worktreePrefix, opts.worktreeTitle ?? text)
    : undefined;
  const res = await attempt(worktreeBranch ? "无法创建 worktree 会话" : "无法创建会话", () =>
    nodeApi(nodeId).sessions.createSession({
      workspace,
      ...choice,
      text,
      ...(worktreeBranch ? { worktreeBranch } : {}),
    }),
  );
  if (!res?.session) return undefined;
  putSession(nodeId, res.session);
  return res.session;
}

export function implementPlanPrompt(plan: Plan): string {
  return `请按照计划文件 \`${plan.path}\`（${plan.title}）进行实施。每完成一步，请在文件的 \`## Steps\` 小节中勾选对应的复选框。`;
}

export function improvePlanPrompt(plan: Plan): string {
  return `请审阅并完善计划文件 \`${plan.path}\`（${plan.title}），补充缺失的步骤或边界情况，并直接更新该计划文件。`;
}

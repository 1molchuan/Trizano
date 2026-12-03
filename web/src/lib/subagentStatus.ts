// Derives the visual state and second-line live status label of a subagent row
// in the timeline, shared by native subagents (parentToolId children + Task)
// and delegated child sessions (their own Session + subscribed timeline items).

import {
  PromptState,
  ToolKind,
  ToolStatus,
  TurnOutcome,
  type Item,
  type ToolCall,
} from "@molchuan/proto/node/v1/item";
import { SessionState, TaskState, type Session, type Task } from "@molchuan/proto/node/v1/session";

import { changesOf, thoughtPreview } from "./workLog";

export type SubagentState = "running" | "completed" | "stopped" | "failed";

export interface SubagentStatusLine {
  text: string;
  live: boolean;
}

const TERMINAL_LABELS: Record<Exclude<SubagentState, "running">, string> = {
  completed: "已完成",
  stopped: "已停止",
  failed: "失败",
};

/** Resolves a native subagent's state from its Task (when present) or spawning ToolCall. */
export function resolveNativeSubagentState(call: ToolCall, task?: Task): SubagentState {
  if (task) {
    switch (task.state) {
      case TaskState.RUNNING:
        return "running";
      case TaskState.FAILED:
        return "failed";
      case TaskState.STOPPED:
        return "stopped";
      case TaskState.COMPLETED:
        return "completed";
    }
  }
  switch (call.status) {
    case ToolStatus.FAILED:
      return "failed";
    case ToolStatus.CANCELED:
      return "stopped";
    case ToolStatus.COMPLETED:
      return "completed";
    default:
      return "running";
  }
}

/** Resolves a delegated child session's state purely from the child Session itself. */
export function resolveDelegatedSubagentState(session: Session | undefined): SubagentState {
  if (!session) return "completed";
  if (session.state === SessionState.RUNNING) return "running";
  if (session.state === SessionState.FAILED) return "failed";
  if (session.lastTurnOutcome === TurnOutcome.INTERRUPTED) return "stopped";
  if (session.lastTurnOutcome === TurnOutcome.FAILED) return "failed";
  return "completed";
}

/**
 * Extracts the top-level items belonging to a delegated child session's active
 * (latest) turn so status derivation ignores steps from earlier turns.
 */
export function activeTurnSteps(items: Item[] | undefined): Item[] {
  if (!items || items.length === 0) return [];
  const root = items.filter((it) => !it.parentToolId && it.body.case !== "turnEnd");
  const lastUser = root.findLastIndex((it) => it.body.case === "user");
  return lastUser >= 0 ? root.slice(lastUser + 1) : root;
}

/**
 * Derives the second-line status shown under a subagent row:
 * - terminal states: "已完成" / "已停止" / "失败"
 * - running: "等待确认" > latest running tool step (using ToolCall.title for shell)
 *   > "正在规划下一步" (thinking or between steps) > fallback progress > "启动中"
 */
export function deriveSubagentStatus(opts: {
  state: SubagentState;
  steps: Item[];
  attention?: boolean;
  progress?: string;
}): SubagentStatusLine {
  const { state, steps, attention = false, progress } = opts;
  if (state !== "running") {
    return { text: TERMINAL_LABELS[state], live: false };
  }
  if (attention || steps.some((it) => it.body.case === "prompt" && it.body.value.state === PromptState.PENDING)) {
    return { text: "等待确认", live: true };
  }
  for (let i = steps.length - 1; i >= 0; i--) {
    const b = steps[i]!.body;
    if (b.case === "tool" && b.value.status === ToolStatus.RUNNING) {
      return { text: describeRunningTool(b.value), live: true };
    }
  }
  if (steps.length > 0) {
    return { text: "正在规划下一步", live: true };
  }
  const trimmed = progress?.trim();
  if (trimmed) {
    return { text: thoughtPreview(trimmed) ?? trimmed, live: true };
  }
  return { text: "启动中", live: true };
}

function describeRunningTool(call: ToolCall): string {
  switch (call.kind) {
    case ToolKind.SHELL: {
      const label = call.title.trim() || (call.detail.case === "shell" ? call.detail.value.command.trim() : "");
      return label ? `正在运行 ${label}` : "正在运行命令";
    }
    case ToolKind.READ: {
      const target = fileTarget(call);
      return target ? `正在读取 ${target}` : "正在探索";
    }
    case ToolKind.SEARCH: {
      const target = call.title.trim();
      return target ? `正在搜索 ${target}` : "正在探索";
    }
    case ToolKind.EDIT: {
      const target = fileTarget(call);
      return target ? `正在修改 ${target}` : "正在修改文件";
    }
    case ToolKind.FETCH: {
      const target = call.title.trim();
      return target ? `正在访问 ${target}` : "正在联网";
    }
    case ToolKind.SKILL: {
      const target = call.title.trim();
      return target ? `正在使用 ${target}` : "正在使用技能";
    }
    case ToolKind.TASK: {
      const target = call.title.trim();
      return target ? `正在运行 ${target}` : "正在运行子代理";
    }
    default: {
      const target = call.title.trim() || call.name.trim();
      return target ? `正在使用 ${target}` : "正在执行";
    }
  }
}

function fileTarget(call: ToolCall): string {
  const changes = changesOf(call);
  if (changes.length > 1) return `${changes.length} 个文件`;
  const raw = changes[0]?.path || call.title.trim();
  if (!raw) return "";
  return raw.split(/[/\\]/).findLast(Boolean) ?? raw;
}

// Turns a session's items into timeline rows: work entries grouped and
// summarized, finished turns folded behind "已工作 …" (after t3code's
// MessagesTimeline.logic.ts and client-runtime work-log/presentation.ts).

import type { Duration, Timestamp } from "@bufbuild/protobuf/wkt";

import {
  NoticeLevel,
  PromptKind,
  PromptOptionKind,
  PromptState,
  TodoState,
  ToolKind,
  ToolStatus,
  TurnOutcome,
  type FileChange,
  type Item,
  type Prompt,
  type ToolCall,
  type TurnEnd,
} from "@molchuan/proto/node/v1/item";
import { SessionState, TaskState, type Session, type Task } from "@molchuan/proto/node/v1/session";

import { isDiscussionSession } from "./discussion";
import { formatElapsed } from "./format";

export type Row =
  | { kind: "user"; item: Item }
  | { kind: "assistant"; item: Item; final: boolean }
  | { kind: "plan"; item: Item }
  | { kind: "subagent"; item: Item }
  | { kind: "work"; id: string; entries: Item[]; live: boolean; summary: string; failed: number; adds: number; dels: number }
  | { kind: "approval"; item: Item }
  | { kind: "answered"; item: Item }
  | { kind: "todos"; item: Item }
  | { kind: "notice"; item: Item }
  | { kind: "discussion-entry"; item: Item }
  | { kind: "discussion-progress"; item: Item }
  | { kind: "discussion-graph"; item: Item }
  | { kind: "turn-fold"; turn: string; end: TurnEnd; rows: Row[] }
  | { kind: "live-fold"; turn: string; rows: Row[]; summary: string; failed: number; adds: number; dels: number }
  | { kind: "stopped"; end: TurnEnd }
  | { kind: "working"; since: Timestamp };

export type WorkRow = Extract<Row, { kind: "work" }>;
export type LiveFoldRow = Extract<Row, { kind: "live-fold" }>;

/** The notice Claude's compact_boundary becomes; drawn as a divider, never grouped. */
export const COMPACTED = "上下文已压缩";

export function deriveRows(items: Item[], session: Session, tasks?: Task[]): Row[] {
  const rootItems = items.filter((it) => !it.parentToolId);
  const runningTaskTools = new Set<string>();
  for (const t of tasks ?? []) {
    if (t.state === TaskState.RUNNING && t.toolItem) runningTaskTools.add(t.toolItem);
  }
  const turns = splitTurns(rootItems);
  return turns.flatMap((turn, i) => {
    const end = endOf(turn);
    const live = !end && i === turns.length - 1 && session.state === SessionState.RUNNING;
    const rows = turnRows(turn, live, end !== undefined, isDiscussionSession(session));
    // While the turn waits on the person, the prompt it waits on says so.
    if (live) {
      const folded = foldLive(turn[0]!.turn, rows, runningTaskTools);
      return session.attention ? folded : [...folded, { kind: "working", since: turn[0]!.createTime! }];
    }
    switch (end?.outcome) {
      case TurnOutcome.COMPLETED:
        return fold(rows, runningTaskTools, (hidden) => ({ kind: "turn-fold", turn: turn[0]!.turn, end, rows: hidden }));
      case TurnOutcome.INTERRUPTED:
        return [...rows, { kind: "stopped", end }];
      default:
        return rows;
    }
  });
}

function splitTurns(items: Item[]): Item[][] {
  const turns: Item[][] = [];
  for (const it of items) {
    const last = turns.at(-1);
    if (last?.[0]!.turn === it.turn) last.push(it);
    else turns.push([it]);
  }
  return turns;
}

function endOf(turn: Item[]): TurnEnd | undefined {
  for (const it of turn) if (it.body.case === "turnEnd") return it.body.value;
}

/**
 * The rows of one turn. Its final answer is the last text with no work after
 * it, or once the turn ended its last text, which a fold keeps in view.
 */
function turnRows(all: Item[], live: boolean, ended: boolean, discussion: boolean): Row[] {
  const turn = all.filter(standsAlone(all));
  const lastTodos = turn.findLastIndex((it) => it.body.case === "todos");
  const work = turn.map((it, i) => isWork(it, i === lastTodos, discussion));
  const lastText = turn.findLastIndex((it) => it.body.case === "text" && !it.body.value.plan);
  const hasWorkAfterLastText = lastText !== -1 && turn.slice(lastText + 1).some((it, off) => work[lastText + 1 + off] || isSubagentItem(it));
  const final = ended || !hasWorkAfterLastText ? lastText : -1;

  const rows: Row[] = [];
  let group: Item[] = [];
  const flush = (trailing: boolean) => {
    if (group.length > 0) rows.push(workRow(group, trailing && live));
    group = [];
  };
  turn.forEach((it, i) => {
    if (work[i]) {
      group.push(it);
      return;
    }
    flush(false);
    const row = rowOf(it, i === final);
    if (row) rows.push(row);
  });
  flush(true);
  return rows;
}

function isSubagentItem(it: Item): boolean {
  return it.body.case === "tool" && it.body.value.kind === ToolKind.TASK;
}

/** A question or a plan stands for the tool call that asked it. */
function standsAlone(turn: Item[]): (it: Item) => boolean {
  const asked = new Set(
    turn.flatMap((it) => (it.body.case === "prompt" && it.body.value.kind !== PromptKind.TOOL_APPROVAL ? [it.body.value.toolItem] : [])),
  );
  return (it) => !asked.has(it.id);
}

// In a discussion room, info notices are the moderator speaking (room.say), so they stay in the chat.
function isWork(it: Item, lastTodos: boolean, discussion: boolean): boolean {
  const b = it.body;
  switch (b.case) {
    case "reasoning":
      return true;
    case "tool":
      return b.value.kind !== ToolKind.TASK;
    case "notice":
      return !discussion && b.value.level === NoticeLevel.INFO && b.value.text !== COMPACTED;
    case "prompt":
      return b.value.kind === PromptKind.TOOL_APPROVAL && b.value.state !== PromptState.PENDING;
    case "todos":
      return !lastTodos;
    default:
      return false;
  }
}

/** The row of an item that is not a work entry. Pending questions and plans
 * belong to the panel above the composer, so they only end a group. */
function rowOf(it: Item, final: boolean): Row | undefined {
  const b = it.body;
  switch (b.case) {
    case "user":
      return { kind: "user", item: it };
    case "text":
      return b.value.plan ? { kind: "plan", item: it } : { kind: "assistant", item: it, final };
    case "tool":
      return b.value.kind === ToolKind.TASK ? { kind: "subagent", item: it } : undefined;
    case "prompt":
      if (b.value.state !== PromptState.PENDING) return { kind: "answered", item: it };
      return b.value.kind === PromptKind.TOOL_APPROVAL ? { kind: "approval", item: it } : undefined;
    case "todos":
      return { kind: "todos", item: it };
    case "notice":
      return { kind: "notice", item: it };
    case "discussion":
      return { kind: "discussion-entry", item: it };
    case "discussionProgress":
      return { kind: "discussion-progress", item: it };
    case "discussionGraph":
      return { kind: "discussion-graph", item: it };
    default:
      return undefined;
  }
}

function workRow(entries: Item[], trailing: boolean): WorkRow {
  const running = entries.some((it) => it.body.case === "tool" && it.body.value.status === ToolStatus.RUNNING);
  return { kind: "work", id: entries[0]!.id, entries, live: trailing || running, ...summarize(entries) };
}

/** A running turn folds its steps so far, and the texts between them, behind their sum. */
function foldLive(turn: string, rows: Row[], runningTaskTools: Set<string>): Row[] {
  const hiddenRows = rows.filter((r) => !stays(r, runningTaskTools));
  const entries = hiddenRows.flatMap((r) => (r.kind === "work" ? r.entries : r.kind === "subagent" ? [r.item] : []));
  if (entries.length === 0) return rows;
  return fold(rows, runningTaskTools, (hidden) => ({ kind: "live-fold", turn, rows: hidden, ...summarize(entries) }));
}

/** A fold keeps the turn's final answer, active subagents, plans, errors and todos in view; the rest goes behind it. */
function fold(rows: Row[], runningTaskTools: Set<string>, behind: (hidden: Row[]) => Row): Row[] {
  const kept = rows.filter((r) => stays(r, runningTaskTools));
  return [
    ...kept.filter((r) => r.kind === "user"),
    behind(rows.filter((r) => !stays(r, runningTaskTools))),
    ...kept.filter((r) => r.kind !== "user"),
  ];
}

function stays(r: Row, runningTaskTools: Set<string>): boolean {
  switch (r.kind) {
    case "user":
    case "approval":
    case "plan":
    case "todos":
    case "discussion-entry":
    case "discussion-progress":
    case "discussion-graph":
      return true;
    case "subagent":
      return (
        runningTaskTools.has(r.item.id) ||
        (r.item.body.case === "tool" && r.item.body.value.status === ToolStatus.RUNNING)
      );
    case "assistant":
      return r.final;
    case "answered":
      return r.item.body.case === "prompt" && r.item.body.value.kind === PromptKind.PLAN;
    // Notices that are rows at all (warnings, errors, the compaction divider) say something the turn's sum does not.
    case "notice":
      return true;
    default:
      return false;
  }
}

export type Category = "shell" | "edit" | "read" | "search" | "fetch" | "task" | "other";

/** Summary priority, highest first. */
const categories: Category[] = ["task", "shell", "edit", "read", "search", "fetch", "other"];

const groupLabels: Record<Category, (n: number) => string> = {
  shell: (n) => `运行了 ${n} 条命令`,
  edit: (n) => `修改了 ${n} 个文件`,
  read: (n) => `读取了 ${n} 个文件`,
  search: (n) => `搜索了 ${n} 次`,
  fetch: (n) => `联网 ${n} 次`,
  task: (n) => `派出 ${n} 个子智能体`,
  other: (n) => `调用了 ${n} 个工具`,
};

export function categoryOf(call: ToolCall): Category {
  switch (call.kind) {
    case ToolKind.SHELL:
      return "shell";
    case ToolKind.EDIT:
      return "edit";
    case ToolKind.READ:
      return "read";
    case ToolKind.SEARCH:
      return "search";
    case ToolKind.FETCH:
      return "fetch";
    case ToolKind.TASK:
      return "task";
    default:
      return "other";
  }
}

/** The category a group's header icon shows: its highest-priority tool, or reasoning. */
export function primaryCategory(entries: Item[]): Category | "reasoning" {
  const present = new Set(toolsOf(entries).map(categoryOf));
  return categories.find((c) => present.has(c)) ?? "reasoning";
}

export function summarize(entries: Item[]): { summary: string; failed: number; adds: number; dels: number } {
  const tools = toolsOf(entries);
  const failed = tools.filter((t) => t.status === ToolStatus.FAILED).length;
  const { adds, dels } = sumStats(tools.flatMap(changesOf));
  const thoughts = entries.filter((it) => it.body.case === "reasoning").length;
  // Answered approvals count with the tool they let through.
  const decisions = entries.filter((it) => it.body.case === "prompt").length;
  const thinking = thoughts === 1 ? "思考" : `思考（×${thoughts}）`;
  if (thoughts === entries.length) return { summary: thinking, failed, adds, dels };

  const byCategory = new Map<Category, ToolCall[]>();
  for (const t of tools) {
    const c = categoryOf(t);
    byCategory.set(c, [...(byCategory.get(c) ?? []), t]);
  }
  const selected = categories.filter((c) => byCategory.has(c)).slice(0, 2);
  const labels = selected.map((c) => groupLabels[c](countOf(c, byCategory.get(c)!)));
  const rest = entries.length - thoughts - decisions - selected.reduce((n, c) => n + byCategory.get(c)!.length, 0);
  if (rest > 0) labels.push(labels.length > 0 ? `等 ${rest} 个其他操作` : `${rest} 个其他操作`);
  // Only thoughts and decisions on tools in other groups: say what there is.
  if (labels.length === 0) return { summary: thoughts > 0 ? thinking : `处理了 ${decisions} 项审批`, failed, adds, dels };
  return { summary: labels.join("，"), failed, adds, dels };
}

/** Reads and edits count distinct files; everything else counts calls. */
function countOf(category: Category, calls: ToolCall[]): number {
  if (category !== "read" && category !== "edit") return calls.length;
  return new Set(calls.flatMap(pathsOf)).size;
}

function toolsOf(entries: Item[]): ToolCall[] {
  return entries.flatMap((it) => (it.body.case === "tool" ? [it.body.value] : []));
}

export function changesOf(call: ToolCall): FileChange[] {
  return call.detail.case === "fileChanges" ? call.detail.value.changes : [];
}

function pathsOf(call: ToolCall): string[] {
  const changes = changesOf(call);
  return changes.length > 0 ? changes.map((c) => c.path) : [call.title];
}

/**
 * Lines added and removed. "+++ " and "--- " are file headers only outside a
 * hunk; inside one, as many old and new lines as its @@ header counts, they
 * are a line that began with "++" or "--".
 */
export function diffStat(unifiedDiff: string): { adds: number; dels: number } {
  let adds = 0;
  let dels = 0;
  // Old and new lines the current hunk still has; Infinity under a bare "@@" with no ranges.
  let oldLeft = 0;
  let newLeft = 0;
  for (const line of unifiedDiff.split("\n")) {
    const hunk = /^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@/.exec(line);
    if (hunk) {
      oldLeft = Number(hunk[1] ?? 1);
      newLeft = Number(hunk[2] ?? 1);
      continue;
    }
    if (line.startsWith("@@")) {
      oldLeft = newLeft = Infinity;
      continue;
    }
    const inHunk = oldLeft > 0 || newLeft > 0;
    if (line.startsWith("diff ") || (!inHunk && (line.startsWith("+++") || line.startsWith("---")))) {
      oldLeft = newLeft = 0;
    } else if (line.startsWith("+")) {
      adds++;
      newLeft--;
    } else if (line.startsWith("-")) {
      dels++;
      oldLeft--;
    } else if (line.startsWith(" ")) {
      oldLeft--;
      newLeft--;
    }
  }
  return { adds, dels };
}

export function sumStats(changes: FileChange[]): { adds: number; dels: number } {
  return changes
    .map((c) => diffStat(c.unifiedDiff))
    .reduce((a, b) => ({ adds: a.adds + b.adds, dels: a.dels + b.dels }), { adds: 0, dels: 0 });
}

const toolVerbs: Record<Category, [running: string, done: string]> = {
  shell: ["正在运行", "运行了"],
  read: ["正在读取", "读取了"],
  edit: ["正在修改", "修改了"],
  search: ["正在搜索", "搜索了"],
  fetch: ["正在访问", "访问了"],
  task: ["子智能体：", "子智能体完成："],
  other: ["正在使用", "使用了"],
};

/** A single work entry's line: what happened, then to what. `code` targets read as code. */
export interface EntryLabel {
  verb: string;
  target?: string;
  code?: boolean;
}

/** `tool` is the call a prompt gated, when the timeline still holds it. */
export function entryLabel(it: Item, tool?: ToolCall): EntryLabel {
  const b = it.body;
  switch (b.case) {
    case "tool":
      return toolLabel(b.value);
    case "reasoning": {
      const preview = thoughtPreview(b.value.text);
      return { verb: b.value.streaming ? "思考中…" : "思考", ...(preview ? { target: preview } : {}) };
    }
    case "notice":
      return { verb: b.value.text };
    case "todos": {
      const done = b.value.todos.filter((t) => t.state === TodoState.COMPLETED).length;
      return { verb: `更新了待办（${done}/${b.value.todos.length}）` };
    }
    case "prompt":
      return b.value.kind === PromptKind.TOOL_APPROVAL
        ? { verb: answerVerb(b.value), target: tool?.name ?? b.value.title }
        : { verb: answerVerb(b.value) };
    default:
      return { verb: "" };
  }
}

function toolLabel(call: ToolCall): EntryLabel {
  const category = categoryOf(call);
  const verb = toolVerbs[category][call.status === ToolStatus.RUNNING ? 0 : 1];
  switch (category) {
    case "shell":
      return { verb, target: call.detail.case === "shell" ? call.detail.value.command : call.title, code: true };
    case "search":
      return { verb, target: call.title, code: true };
    case "read":
    case "edit": {
      const paths = pathsOf(call);
      return { verb, target: paths.length > 1 ? `${paths.length} 个文件` : basename(paths[0]!) };
    }
    case "other":
      return { verb, target: call.name };
    default:
      return { verb, target: call.title };
  }
}

function basename(path: string): string {
  return path.split(/[/\\]/).findLast(Boolean) ?? path;
}

/** First non-empty line of a reasoning trace, stripped of simple markdown markers, for a single-line row preview. */
export function thoughtPreview(text: string): string | undefined {
  for (const raw of text.split("\n")) {
    const line = raw
      .trim()
      .replace(/^#+\s*/, "")
      .replace(/^[-*>]\s+/, "")
      .replace(/\*\*(.*?)\*\*/g, "$1")
      .replace(/__(.*?)__/g, "$1")
      .replace(/`([^`]+)`/g, "$1")
      .trim();
    if (line) return line;
  }
  return undefined;
}

/** How an answered prompt was resolved, e.g. "已允许", "已回答问题", "已取消". */
function answerVerb(p: Prompt): string {
  if (p.state === PromptState.CANCELED) return "已取消";
  const chosen = p.options.find((o) => o.id === p.answerOption);
  const denied = chosen?.kind === PromptOptionKind.DENY;
  switch (p.kind) {
    case PromptKind.QUESTION:
      return denied ? "未回答问题" : "已回答问题";
    case PromptKind.PLAN:
      return denied ? "计划已退回" : "已批准计划";
  }
  switch (chosen?.kind) {
    case PromptOptionKind.ALLOW_ONCE:
      return "已允许";
    case PromptOptionKind.ALLOW_ALWAYS:
      return "已始终允许";
    case PromptOptionKind.DENY:
      return "已拒绝";
    default:
      return `已选择「${chosen?.label ?? p.answerOption}」`;
  }
}

/** The prompt was declined, sent back or never answered. */
export function refused(p: Prompt): boolean {
  return p.state === PromptState.CANCELED || p.options.find((o) => o.id === p.answerOption)?.kind === PromptOptionKind.DENY;
}

export function seconds(d: Duration | undefined): number {
  return Number(d?.seconds ?? 0n) + (d?.nanos ?? 0) / 1e9;
}

/** Like `formatElapsed`, but a blink counts as 1 秒, not 0. */
export function formatDuration(totalSeconds: number): string {
  return formatElapsed(Math.max(1, totalSeconds));
}

export interface SubagentActivity {
  kind: "thinking" | "tool" | "summary" | "text";
  text: string;
  live: boolean;
}

/**
 * Picks the single most informative live or latest activity line for a subagent
 * card header: active thinking > running tool > task/detail progress > latest child step.
 */
export function liveSubagentActivity(children: Item[], call?: ToolCall, task?: Task): SubagentActivity | undefined {
  for (let i = children.length - 1; i >= 0; i--) {
    const b = children[i]!.body;
    if (b.case === "reasoning" && b.value.streaming) {
      const preview = thoughtPreview(b.value.text);
      return { kind: "thinking", text: preview ? `思考中：${preview}` : "思考中…", live: true };
    }
    if (b.case === "tool" && b.value.status === ToolStatus.RUNNING) {
      const l = entryLabel(children[i]!);
      return { kind: "tool", text: l.target ? `${l.verb} ${l.target}` : l.verb, live: true };
    }
  }
  const sub = call?.detail.case === "subagent" ? call.detail.value : undefined;
  const isRunning = task ? task.state === TaskState.RUNNING : call?.status === ToolStatus.RUNNING;
  const progress = (isRunning ? task?.summary || sub?.progress : sub?.progress || task?.summary)?.trim();
  if (progress) {
    return { kind: "summary", text: thoughtPreview(progress) ?? progress, live: isRunning };
  }
  for (let i = children.length - 1; i >= 0; i--) {
    const it = children[i]!;
    const b = it.body;
    if (b.case === "tool") {
      const l = entryLabel(it);
      return { kind: "tool", text: l.target ? `${l.verb} ${l.target}` : l.verb, live: false };
    }
    if (b.case === "reasoning") {
      const preview = thoughtPreview(b.value.text);
      if (preview) return { kind: "thinking", text: `思考：${preview}`, live: false };
    }
    if (b.case === "text") {
      const preview = thoughtPreview(b.value.text);
      if (preview) return { kind: "text", text: preview, live: b.value.streaming };
    }
  }
  if (call?.output) {
    const preview = thoughtPreview(call.output);
    if (preview) return { kind: "text", text: preview, live: false };
  }
  return undefined;
}

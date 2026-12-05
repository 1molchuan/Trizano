import type { Agent } from "@trizano/proto/node/v1/agent";
import { DiscussionEntryKind, DiscussionVoteStatus, type DiscussionEntry } from "@trizano/proto/node/v1/item";
import type { DiscussionMode, DiscussionRole, Session } from "@trizano/proto/node/v1/session";

export const DISCUSSION_AGENT_ID = "discussion";

export const WORKSPACE_MANIFEST_PATH = ".trizano/discussion-modes.json";

export function buildAuthorModePrompt(description: string): string {
  return `先运行 \`"$TRIZANO_CLI" discuss modes --guide\` 了解写法，再在 \`.trizano/\` 下新增一个讨论模式：${description}。写完运行 \`"$TRIZANO_CLI" discuss modes --check\` 和 \`"$TRIZANO_CLI" discuss modes --dry-run <id>\`，直到都通过。`;
}

/** Resolves a workspace mode's manifest-relative script path to a workspace-relative path. */
export function workspaceModeScriptPath(script: string): string {
  const parts = [".trizano"];
  for (const seg of script.replaceAll("\\", "/").split("/")) {
    if (seg === "..") parts.pop();
    else if (seg !== "." && seg !== "") parts.push(seg);
  }
  return parts.join("/");
}

/** Extracts line and column when an error message contains `<file>:<line>[:<col>]` referring to `activePath`. */
export function parseErrorLocation(errorText: string, activePath: string): { line: number; column: number } | null {
  const re = /([^\s:'"()：]+):(\d+)(?::(\d+))?/g;
  for (const m of errorText.matchAll(re)) {
    const ref = m[1]!.replaceAll("\\", "/");
    if (
      ref === activePath ||
      activePath.endsWith(`/${ref}`) ||
      workspaceModeScriptPath(ref) === activePath
    ) {
      return { line: Number(m[2]), column: m[3] ? Number(m[3]) : 1 };
    }
  }
  return null;
}

/** Picks the file (and optional line) to open in the IDE when repairing a broken workspace mode. */
export function brokenModeEditTarget(errorText: string): { file: string; line?: number } {
  const match = errorText.match(/([A-Za-z0-9_./-]+\.star):(\d+)(?::(\d+))?/);
  if (!match) return { file: WORKSPACE_MANIFEST_PATH };
  const ref = match[1]!.replaceAll("\\", "/");
  const file = ref.startsWith(".trizano/") ? ref : workspaceModeScriptPath(ref);
  return { file, line: Number(match[2]) };
}

const BUILTIN_FIELD_KEYS = new Set(["STANCE", "CONFIDENCE", "STATUS"]);

export function isDiscussionSession(session: Session | undefined): boolean {
  return session?.agent === DISCUSSION_AGENT_ID;
}

export function modeSourceLabel(source: string, overridesBuiltin = false): string {
  if (source === "workspace" && overridesBuiltin) return "已自定义";
  switch (source) {
    case "builtin":
      return "内置";
    case "user":
      return "用户";
    case "workspace":
      return "仓库";
    default:
      return source;
  }
}

export function modeHasEditableRole(mode: DiscussionMode): boolean {
  return mode.roles.some((r) => r.canEdit);
}

export function modeHasWriteScope(mode: DiscussionMode): boolean {
  return mode.roles.some((r) => !r.canEdit && r.write.length > 0);
}

/** Picks `base` or `base #2`, `base #3`, ... skipping any name already in `existing`. */
export function uniqueParticipantName(base: string, existing: Iterable<string>): string {
  const used = new Set<string>();
  for (const name of existing) {
    const trimmed = name.trim();
    if (trimmed !== "") used.add(trimmed);
  }
  if (!used.has(base)) return base;
  for (let n = 2; ; n++) {
    const candidate = `${base} #${n}`;
    if (!used.has(candidate)) return candidate;
  }
}

export function roleLabel(mode: DiscussionMode, roleId: string): string {
  const found = mode.roles.find((r) => r.id === roleId);
  return found?.label || roleId;
}

export function entryKindLabel(kind: DiscussionEntryKind): string {
  switch (kind) {
    case DiscussionEntryKind.BLIND:
      return "独立盲答";
    case DiscussionEntryKind.CROSS_EXAMINE:
      return "交叉质询";
    case DiscussionEntryKind.VOTE:
      return "投票表态";
    case DiscussionEntryKind.SYNTHESIS:
      return "主席总结";
    default:
      return "发言";
  }
}

export function entryStageLabel(entry: DiscussionEntry): string {
  return entry.stageName || entryKindLabel(entry.kind);
}

/** Returns parsed output fields other than the three dedicated stance/confidence/status capsules. */
export function extraEntryFields(entry: DiscussionEntry): [string, string][] {
  return Object.entries(entry.fields)
    .filter(([k]) => !BUILTIN_FIELD_KEYS.has(k.toUpperCase()))
    .sort(([a], [b]) => a.localeCompare(b));
}

export function confidenceLabel(c: string): string {
  switch (c.toLowerCase()) {
    case "high":
      return "高置信";
    case "medium":
      return "中置信";
    case "low":
      return "低置信";
    default:
      return "";
  }
}

export function voteStatusLabel(status: DiscussionVoteStatus): string {
  switch (status) {
    case DiscussionVoteStatus.PASS:
      return "PASS";
    case DiscussionVoteStatus.BLOCKED:
      return "阻塞";
    default:
      return "";
  }
}

export function participantStateLabel(state: string): string {
  switch (state) {
    case "running":
      return "分析中";
    case "needs_input":
      return "待批准";
    case "stalled":
      return "可能卡住";
    case "done":
      return "已完成";
    case "failed":
      return "失败";
    case "skipped":
      return "已跳过";
    default:
      return state;
  }
}

export interface DraftParticipant {
  id: string;
  name: string;
  agent: string;
  model: string;
  role: string;
}

export interface DraftDiscussion {
  preset: string;
  title: string;
  maxRounds: number;
  chairId: string;
  humanCheckpoints: boolean;
  participants: DraftParticipant[];
}

/** Builds the DiscussionConfig payload shared by CreateSession and PreviewDiscussion. */
export function toDiscussionConfig(draft: DraftDiscussion) {
  return {
    preset: draft.preset,
    maxRounds: draft.maxRounds,
    chairParticipantId: draft.chairId,
    humanCheckpoints: draft.humanCheckpoints,
    participants: draft.participants.map((p) => ({
      id: p.id,
      name: p.name.trim(),
      agent: p.agent,
      model: p.model,
      role: p.role,
    })),
  };
}

export function minParticipantsForMode(mode: DiscussionMode): number {
  const sum = mode.roles.reduce((acc, r) => acc + r.minCount, 0);
  return Math.max(2, sum);
}

/** Sum of role maxCount limits, or null when any role has unlimited (0) capacity. */
export function maxParticipantsForMode(mode: DiscussionMode): number | null {
  if (mode.roles.some((r) => r.maxCount === 0)) return null;
  return mode.roles.reduce((acc, r) => acc + r.maxCount, 0);
}

/**
 * Picks the next default role in declaration order: fills every role's minCount first,
 * then assigns extras to the first role still under maxCount (0 means unlimited).
 */
export function pickDefaultRole(roles: readonly DiscussionRole[], counts: ReadonlyMap<string, number>): string {
  for (const r of roles) {
    if ((counts.get(r.id) ?? 0) < r.minCount) return r.id;
  }
  for (const r of roles) {
    if (r.maxCount === 0 || (counts.get(r.id) ?? 0) < r.maxCount) return r.id;
  }
  return roles[0]!.id;
}

export function validateDiscussionParticipants(
  mode: DiscussionMode,
  participants: readonly DraftParticipant[],
): string | null {
  if (participants.length < 2) return "请先配置至少 2 位可用参与者";
  if (participants.some((p) => p.agent === "")) return "请为每位参与者选择可用智能体";
  const counts = new Map<string, number>();
  for (const p of participants) counts.set(p.role, (counts.get(p.role) ?? 0) + 1);
  for (const r of mode.roles) {
    const cnt = counts.get(r.id) ?? 0;
    const label = r.label || r.id;
    if (cnt < r.minCount) return `「${label}」至少需要 ${r.minCount} 位（当前 ${cnt} 位）`;
    if (r.maxCount > 0 && cnt > r.maxCount) return `「${label}」最多允许 ${r.maxCount} 位（当前 ${cnt} 位）`;
  }
  return null;
}

export function defaultDiscussionForMode(mode: DiscussionMode, agents: readonly Agent[]): DraftDiscussion {
  const enabled = agents.filter((a) => a.unavailableReason === "");
  const minTotal = minParticipantsForMode(mode);
  const maxTotal = maxParticipantsForMode(mode);
  const desired = Math.max(minTotal, Math.min(enabled.length, 3));
  const count = maxTotal === null ? desired : Math.min(maxTotal, desired);

  const roleCounts = new Map<string, number>();
  const roles: string[] = [];
  for (let i = 0; i < count; i++) {
    const role = pickDefaultRole(mode.roles, roleCounts);
    roles.push(role);
    roleCounts.set(role, (roleCounts.get(role) ?? 0) + 1);
  }

  const usedNames: string[] = [];
  const participants: DraftParticipant[] = roles.map((role, i) => {
    const a = enabled[i % Math.max(enabled.length, 1)];
    const base = a?.title ?? a?.id ?? `参与者 ${i + 1}`;
    const name = uniqueParticipantName(base, usedNames);
    usedNames.push(name);
    return {
      id: `p${i + 1}`,
      name,
      agent: a?.id ?? "",
      model: a?.defaultModel ?? "",
      role,
    };
  });

  const chairRoleIds = new Set(mode.roles.filter((r) => r.isChair).map((r) => r.id));
  const chair = participants.find((p) => chairRoleIds.has(p.role)) ?? participants[0];
  return {
    preset: mode.id,
    title: "",
    maxRounds: mode.defaults!.maxRounds,
    chairId: chair?.id ?? "p1",
    humanCheckpoints: false,
    participants,
  };
}

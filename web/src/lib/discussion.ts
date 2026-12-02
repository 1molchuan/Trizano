import type { Agent } from "@molchuan/proto/node/v1/agent";
import { DiscussionEntryKind, DiscussionVoteStatus } from "@molchuan/proto/node/v1/item";
import type { Session } from "@molchuan/proto/node/v1/session";

export const DISCUSSION_AGENT_ID = "discussion";

export function isDiscussionSession(session: Session | undefined): boolean {
  return session?.agent === DISCUSSION_AGENT_ID;
}

export interface DiscussionRoleMeta {
  id: string;
  label: string;
  isChair?: boolean;
  minCount: number;
  maxCount: number;
}

export interface DiscussionPresetMeta {
  id: "committee" | "oxford" | "review";
  title: string;
  description: string;
  defaultMaxRounds: number;
  roles: DiscussionRoleMeta[];
}

export const DISCUSSION_PRESETS: DiscussionPresetMeta[] = [
  {
    id: "committee",
    title: "圆桌会诊",
    description: "独立盲答 → 交叉质询 → 主席综合共识与分歧",
    defaultMaxRounds: 3,
    roles: [{ id: "member", label: "成员", minCount: 2, maxCount: 6 }],
  },
  {
    id: "oxford",
    title: "正反辩论",
    description: "正反方独立立论与交锋质询 → 中立裁判裁决",
    defaultMaxRounds: 3,
    roles: [
      { id: "pro", label: "正方", minCount: 1, maxCount: 2 },
      { id: "con", label: "反方", minCount: 1, maxCount: 2 },
      { id: "judge", label: "裁判", isChair: true, minCount: 1, maxCount: 1 },
    ],
  },
  {
    id: "review",
    title: "方案评审",
    description: "主讲陈述 → 评审者盲审 → 答辩复审 → 评审结论（全员只读）",
    defaultMaxRounds: 4,
    roles: [
      { id: "author", label: "主讲人", isChair: true, minCount: 1, maxCount: 1 },
      { id: "reviewer", label: "评审者", minCount: 1, maxCount: 4 },
    ],
  },
];

export function presetMeta(id: string | undefined): DiscussionPresetMeta {
  return DISCUSSION_PRESETS.find((p) => p.id === id) ?? DISCUSSION_PRESETS[0]!;
}

export function roleLabel(presetId: string | undefined, roleId: string): string {
  const preset = presetMeta(presetId);
  const found = preset.roles.find((r) => r.id === roleId);
  if (found) return found.label;
  switch (roleId) {
    case "member":
      return "成员";
    case "pro":
      return "正方";
    case "con":
      return "反方";
    case "judge":
      return "裁判";
    case "author":
      return "主讲人";
    case "reviewer":
      return "评审者";
    default:
      return roleId;
  }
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
  preset: DiscussionPresetMeta["id"];
  title: string;
  maxRounds: number;
  chairId: string;
  participants: DraftParticipant[];
}

export function defaultDiscussionForPreset(
  presetId: DiscussionPresetMeta["id"],
  agents: Agent[],
): DraftDiscussion {
  const enabled = agents.filter((a) => a.unavailableReason === "");
  const pickAgent = (idx: number): Agent | undefined => enabled[idx % enabled.length];
  const preset = presetMeta(presetId);

  const roles: string[] =
    presetId === "oxford"
      ? ["pro", "con", "judge"]
      : presetId === "review"
        ? ["author", "reviewer", ...(enabled.length >= 3 ? ["reviewer"] : [])]
        : enabled.length >= 3
          ? ["member", "member", "member"]
          : ["member", "member"];

  const nameSeen = new Map<string, number>();
  const participants: DraftParticipant[] = roles.map((role, i) => {
    const a = pickAgent(i);
    const base = a?.title ?? a?.id ?? `参与者 ${i + 1}`;
    const cnt = (nameSeen.get(base) ?? 0) + 1;
    nameSeen.set(base, cnt);
    return {
      id: `p${i + 1}`,
      name: cnt > 1 ? `${base} #${cnt}` : base,
      agent: a?.id ?? "",
      model: a?.defaultModel ?? "",
      role,
    };
  });

  const chairRole = preset.roles.find((r) => r.isChair)?.id;
  const chair = (chairRole ? participants.find((p) => p.role === chairRole) : participants[0]) ?? participants[0];
  return {
    preset: presetId,
    title: "",
    maxRounds: preset.defaultMaxRounds,
    chairId: chair?.id ?? "p1",
    participants,
  };
}

import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { AgentSchema } from "@molchuan/proto/node/v1/agent";
import {
  DiscussionEntryKind,
  DiscussionVoteStatus,
  ItemSchema,
  TurnOutcome,
} from "@molchuan/proto/node/v1/item";
import { SessionSchema, SessionState } from "@molchuan/proto/node/v1/session";

import { searchMatches } from "~/components/session/timeline/TimelineSearchBar";
import { defaultDiscussionForPreset, entryKindLabel, isDiscussionSession, roleLabel } from "~/lib/discussion";
import { deriveRows } from "~/lib/workLog";

describe("discussion helpers", () => {
  const agents = [
    create(AgentSchema, { id: "claude", title: "Claude Code", defaultModel: "default" }),
    create(AgentSchema, { id: "codex", title: "Codex", defaultModel: "gpt-5" }),
    create(AgentSchema, { id: "opencode", title: "OpenCode", defaultModel: "big-pickle" }),
  ];

  it("builds default participants and chair per preset", () => {
    const committee = defaultDiscussionForPreset("committee", agents);
    expect(committee.preset).toBe("committee");
    expect(committee.participants).toHaveLength(3);
    expect(committee.chairId).toBe("p1");

    const oxford = defaultDiscussionForPreset("oxford", agents);
    expect(oxford.participants.map((p) => p.role)).toEqual(["pro", "con", "judge"]);
    expect(oxford.chairId).toBe("p3");

    const review = defaultDiscussionForPreset("review", agents);
    expect(review.participants[0]?.role).toBe("author");
    expect(review.participants[1]?.role).toBe("reviewer");
    expect(review.chairId).toBe("p1");
  });

  it("formats role and entry kind labels", () => {
    expect(roleLabel("oxford", "judge")).toBe("裁判");
    expect(roleLabel("review", "reviewer")).toBe("评审者");
    expect(entryKindLabel(DiscussionEntryKind.SYNTHESIS)).toBe("主席总结");
  });

  it("keeps discussion progress and entry rows unfolded in deriveRows and searchable", () => {
    const session = create(SessionSchema, {
      name: "sessions/d1",
      agent: "discussion",
      state: SessionState.IDLE,
    });
    expect(isDiscussionSession(session)).toBe(true);

    const items = [
      create(ItemSchema, {
        id: "u1",
        turn: "t1",
        body: { case: "user", value: { text: "比较方案 A 和 B" } },
      }),
      create(ItemSchema, {
        id: "p1",
        turn: "t1",
        body: {
          case: "discussionProgress",
          value: {
            round: 1,
            phaseName: "独立盲答",
            participants: [{ participantId: "p1", participantName: "Claude", agent: "claude", state: "done" }],
          },
        },
      }),
      create(ItemSchema, {
        id: "e1",
        turn: "t1",
        body: {
          case: "discussion",
          value: {
            participantId: "p1",
            participantName: "Claude",
            agent: "claude",
            role: "member",
            round: 1,
            kind: DiscussionEntryKind.BLIND,
            text: "推荐采用方案 B 的虚拟 Conn。",
            stance: "方案B",
            confidence: "high",
            status: DiscussionVoteStatus.CONTINUE,
          },
        },
      }),
      create(ItemSchema, {
        id: "end-t1",
        turn: "t1",
        body: { case: "turnEnd", value: { outcome: TurnOutcome.COMPLETED } },
      }),
    ];

    const rows = deriveRows(items, session);
    expect(rows.some((r) => r.kind === "discussion-progress")).toBe(true);
    expect(rows.some((r) => r.kind === "discussion-entry")).toBe(true);
    expect(searchMatches(items, "虚拟 Conn", false)).toEqual(["e1"]);
    expect(searchMatches(items, "方案B", false)).toEqual(["e1"]);
  });
});

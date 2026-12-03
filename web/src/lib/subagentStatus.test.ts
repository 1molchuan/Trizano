import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { ItemSchema, ToolKind, ToolStatus, TurnOutcome } from "@molchuan/proto/node/v1/item";
import { SessionSchema, SessionState } from "@molchuan/proto/node/v1/session";

import { activeTurnSteps, deriveSubagentStatus, resolveDelegatedSubagentState } from "./subagentStatus";

describe("subagentStatus", () => {
  it("transitions through starting up, planning, active step (using shell title), and terminal states", () => {
    expect(deriveSubagentStatus({ state: "running", steps: [] })).toEqual({ text: "启动中", live: true });

    const thinking = create(ItemSchema, {
      id: "r1",
      body: { case: "reasoning", value: { text: "deciding", streaming: true } },
    });
    expect(deriveSubagentStatus({ state: "running", steps: [thinking] })).toEqual({ text: "正在规划下一步", live: true });

    const shell = create(ItemSchema, {
      id: "sh1",
      body: {
        case: "tool",
        value: {
          name: "Bash",
          kind: ToolKind.SHELL,
          title: "List workspace root entries",
          status: ToolStatus.RUNNING,
          detail: { case: "shell", value: { command: "ls -la /very/long/raw/cmd" } },
        },
      },
    });
    expect(deriveSubagentStatus({ state: "running", steps: [thinking, shell] })).toEqual({
      text: "正在运行 List workspace root entries",
      live: true,
    });

    // Terminal states ignore prior steps and show canonical labels.
    expect(deriveSubagentStatus({ state: "completed", steps: [shell] })).toEqual({ text: "已完成", live: false });
    expect(deriveSubagentStatus({ state: "stopped", steps: [shell] })).toEqual({ text: "已停止", live: false });
    expect(deriveSubagentStatus({ state: "failed", steps: [shell] })).toEqual({ text: "失败", live: false });

    // Delegated session state comes solely from Session, and activeTurnSteps scopes to the latest turn.
    const interrupted = create(SessionSchema, { state: SessionState.IDLE, lastTurnOutcome: TurnOutcome.INTERRUPTED });
    expect(resolveDelegatedSubagentState(interrupted)).toBe("stopped");
    const u1 = create(ItemSchema, { id: "u1", body: { case: "user", value: { text: "t1" } } });
    const u2 = create(ItemSchema, { id: "u2", body: { case: "user", value: { text: "t2" } } });
    expect(activeTurnSteps([u1, shell, u2])).toEqual([]);
  });
});

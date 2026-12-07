import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { ItemSchema, ToolKind, ToolStatus } from "@trizano/proto/node/v1/item";

import { matchIndex, mergeSearchMatches, searchMatches, TimelineSearchBar } from "./TimelineSearchBar";

vi.mock("~/rpc/client", () => ({
  nodeApi: () => ({ sessions: { searchItems: vi.fn(async () => ({ itemIds: [] })) } }),
}));

type Body = MessageInitShape<typeof ItemSchema>["body"];
const item = (id: string, body: Body, parentToolId = "") => create(ItemSchema, { id, turn: "t1", parentToolId, body });

describe("searchMatches", () => {
  const items = [
    item("u", { case: "user", value: { text: "查一下 Token 用量" } }),
    item("r", { case: "reasoning", value: { text: "先看 token 统计" } }),
    item("sub", { case: "tool", value: { name: "Agent", kind: ToolKind.TASK, title: "子代理", status: ToolStatus.RUNNING } }),
    item("sr", { case: "reasoning", value: { text: "子代理在想 token" } }, "sub"),
    item("t", { case: "tool", value: { name: "Bash", kind: ToolKind.SHELL, title: "grep", output: "TOKEN=1" } }),
    item("cmd", {
      case: "tool",
      value: {
        name: "Bash",
        kind: ToolKind.SHELL,
        title: "检查环境",
        detail: { case: "shell", value: { command: "env | grep TOKEN" } },
      },
    }),
  ];

  it("finds the query in any case across messages, thoughts, shell command and tool output", () => {
    expect(searchMatches(items, " token ", true)).toEqual(["u", "r", "sr", "t", "cmd"]);
  });

  it("leaves out the thoughts the timeline hides, but not a subagent's", () => {
    expect(searchMatches(items, "token", false)).toEqual(["u", "sr", "t", "cmd"]);
  });

  it("finds nothing for a blank query", () => {
    expect(searchMatches(items, "  ", true)).toEqual([]);
  });
});

describe("mergeSearchMatches", () => {
  const items = [
    item("i1", { case: "user", value: { text: "hello" } }),
    item("i2", {
      case: "tool",
      value: { name: "Bash", kind: ToolKind.SHELL, title: "logs", output: "head", outputTail: "tail", outputBytes: 8192n },
    }),
    item("i3", { case: "text", value: { text: "needle here" } }),
  ];

  it("merges remote hits into local hits in timeline order and counts unloaded earlier turns without triggering load", () => {
    const localIds = searchMatches(items, "needle", true);
    expect(localIds).toEqual(["i3"]);

    // Node found two hits in earlier unloaded turns ("old-1", "old-2"), the omitted middle of "i2", and "i3".
    const merged = mergeSearchMatches(items, localIds, ["old-1", "old-2", "i2", "i3"]);
    expect(merged.matches).toEqual(["i2", "i3"]);
    expect(merged.earlierIds).toEqual(["old-1", "old-2"]);

    const loadEarlier = vi.fn(async () => undefined);
    renderToStaticMarkup(
      createElement(TimelineSearchBar, {
        open: true,
        nodeId: "n1",
        sessionName: "sessions/s1",
        items,
        earlier: 3,
        onLoadEarlier: loadEarlier,
        onClose: () => undefined,
        onSelectMatch: () => undefined,
      }),
    );
    expect(loadEarlier).not.toHaveBeenCalled();
  });
});

describe("matchIndex", () => {
  it("follows the selected match when earlier turns load in front of it", () => {
    expect(matchIndex(["a", "b", "c"], { id: "b", at: 1 })).toBe(1);
    expect(matchIndex(["x", "y", "a", "b", "c"], { id: "b", at: 1 })).toBe(3);
  });

  it("keeps the place within the matches once the selected one is gone", () => {
    expect(matchIndex(["a", "b"], { id: "z", at: 3 })).toBe(1);
    expect(matchIndex(["a", "b", "c"], { id: "z", at: 1 })).toBe(1);
  });

  it("is -1 with nothing selected or nothing matched", () => {
    expect(matchIndex(["a"], undefined)).toBe(-1);
    expect(matchIndex([], { id: "a", at: 0 })).toBe(-1);
  });
});

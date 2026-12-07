import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { ItemSchema, ToolKind, ToolStatus } from "@trizano/proto/node/v1/item";

import { matchIndex, mergeSearchMatches, searchMatches, stepSearch, TimelineSearchBar } from "./TimelineSearchBar";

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

describe("mergeSearchMatches and stepSearch", () => {
  const earlierItems = [
    item("old-1", { case: "text", value: { text: "first needle" } }),
    item("old-2", { case: "text", value: { text: "second needle" } }),
  ];
  const loadedItems = [
    item("i1", { case: "user", value: { text: "hello" } }),
    item("i2", {
      case: "tool",
      value: { name: "Bash", kind: ToolKind.SHELL, title: "logs", output: "head", outputTail: "tail", outputTotalBytes: 8192n },
    }),
    item("i3", { case: "text", value: { text: "needle here" } }),
  ];

  it("includes earlier hits in total count without loading on initial selection, and loads on stepping prev from first loaded hit", async () => {
    const localIds = searchMatches(loadedItems, "needle", true);
    expect(localIds).toEqual(["i3"]);

    // Node returned two earlier hits ("old-1", "old-2"), the omitted middle of "i2", and "i3".
    const merged = mergeSearchMatches(loadedItems, localIds, ["old-1", "old-2", "i2", "i3"], 2);
    expect(merged.matches).toEqual(["i2", "i3"]);
    expect(merged.earlierIds).toEqual(["old-1", "old-2"]);
    expect(merged.all).toEqual(["old-1", "old-2", "i2", "i3"]);

    // Initial selection is the first loaded hit ("i2" -> 3/4), without triggering load.
    const loadEarlier = vi.fn(async () => undefined);
    renderToStaticMarkup(
      createElement(TimelineSearchBar, {
        open: true,
        nodeId: "n1",
        sessionName: "sessions/s1",
        items: loadedItems,
        earlier: 2,
        onLoadEarlier: loadEarlier,
        onClose: () => undefined,
        onSelectMatch: () => undefined,
      }),
    );
    expect(loadEarlier).not.toHaveBeenCalled();

    const initial = { id: merged.matches[0]!, at: merged.all.indexOf(merged.matches[0]!) };
    expect(matchIndex(merged.all, initial)).toBe(2);

    // Stepping prev from the first loaded hit targets the last earlier hit ("old-2") and triggers loading.
    const prevStep = stepSearch(merged, matchIndex(merged.all, initial), -1);
    expect(prevStep).toEqual({ id: "old-2", index: 1, needsLoad: true });
    if (prevStep?.needsLoad) await loadEarlier();
    expect(loadEarlier).toHaveBeenCalledTimes(1);

    // Once earlier turns load, the pending target ("old-2") is selected at 2/4.
    const allItems = [...earlierItems, ...loadedItems];
    const afterLoad = mergeSearchMatches(allItems, searchMatches(allItems, "needle", true), ["old-1", "old-2", "i2", "i3"], 0);
    expect(afterLoad.earlierIds).toEqual([]);
    expect(afterLoad.all).toEqual(["old-1", "old-2", "i2", "i3"]);
    expect(matchIndex(afterLoad.all, { id: prevStep!.id, at: afterLoad.all.indexOf(prevStep!.id) })).toBe(1);

    // Wrapping forward from the last loaded hit ("i3") targets the first earlier hit ("old-1").
    expect(stepSearch(merged, 3, 1)).toEqual({ id: "old-1", index: 0, needsLoad: true });

    // When only earlier turns match, nothing is selected (0/2) until the user steps.
    const earlierOnly = mergeSearchMatches(loadedItems, [], ["old-1", "old-2"], 2);
    expect(earlierOnly.matches).toEqual([]);
    expect(earlierOnly.all).toEqual(["old-1", "old-2"]);
    expect(matchIndex(earlierOnly.all, undefined)).toBe(-1);
    expect(stepSearch(earlierOnly, -1, -1)).toEqual({ id: "old-2", index: 1, needsLoad: true });
    expect(stepSearch(earlierOnly, -1, 1)).toEqual({ id: "old-1", index: 0, needsLoad: true });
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

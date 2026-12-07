import { create } from "@bufbuild/protobuf";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ItemSchema, ToolKind, ToolStatus } from "@trizano/proto/node/v1/item";

import {
  getCachedItemDetail,
  MAX_DETAIL_BYTES,
  MAX_DETAIL_ITEMS,
  putItemDetail,
  resetItemDetails,
} from "./itemDetails";
import { resetAppStore, showTimeline, TIMELINE_RETAIN_MS, useAppStore } from "./store";

vi.mock("~/rpc/client", () => ({ nodeApi: () => ({ sessions: {} }) }));

const toolItem = (id: string, size: number) =>
  create(ItemSchema, {
    id,
    turn: "t1",
    body: {
      case: "tool",
      value: { name: "Bash", kind: ToolKind.SHELL, status: ToolStatus.COMPLETED, output: "a".repeat(size) },
    },
  });

afterEach(() => {
  resetItemDetails();
  resetAppStore();
  vi.useRealTimers();
});

describe("itemDetails cache", () => {
  it("evicts least-recently-used items when item count or total bytes exceed the caps", () => {
    const key = "n1/sessions/count";
    for (let i = 0; i < MAX_DETAIL_ITEMS; i++) putItemDetail(key, toolItem(`i${i}`, 16));
    // Touch i0 so i1 becomes the least recently used entry.
    expect(getCachedItemDetail(key, "i0")?.id).toBe("i0");
    putItemDetail(key, toolItem("extra", 16));
    expect(getCachedItemDetail(key, "i1")).toBeUndefined();
    expect(getCachedItemDetail(key, "i0")?.id).toBe("i0");
    expect(getCachedItemDetail(key, "extra")?.id).toBe("extra");

    const byteKey = "n1/sessions/bytes";
    const chunk = Math.floor(MAX_DETAIL_BYTES / 2);
    putItemDetail(byteKey, toolItem("a", chunk));
    putItemDetail(byteKey, toolItem("b", chunk));
    // Touch "a" so "b" is evicted when "c" pushes total bytes past MAX_DETAIL_BYTES.
    expect(getCachedItemDetail(byteKey, "a")?.id).toBe("a");
    putItemDetail(byteKey, toolItem("c", chunk));
    expect(getCachedItemDetail(byteKey, "b")).toBeUndefined();
    expect(getCachedItemDetail(byteKey, "a")?.id).toBe("a");
    expect(getCachedItemDetail(byteKey, "c")?.id).toBe("c");
  });

  it("clears a session's cached details when its timeline is evicted", () => {
    vi.useFakeTimers();
    const key = "n1/sessions/s1";
    useAppStore.setState((s) => ({
      timelines: { ...s.timelines, [key]: { rev: 1n, items: [], earlier: 0 } },
    }));
    putItemDetail(key, toolItem("t1", 1024));
    expect(getCachedItemDetail(key, "t1")?.id).toBe("t1");

    const hide = showTimeline(key);
    hide();
    vi.advanceTimersByTime(TIMELINE_RETAIN_MS);

    expect(useAppStore.getState().timelines[key]).toBeUndefined();
    expect(getCachedItemDetail(key, "t1")).toBeUndefined();
  });
});

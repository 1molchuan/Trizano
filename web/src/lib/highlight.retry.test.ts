import { describe, expect, it, vi } from "vitest";

const failNext = vi.hoisted(() => ({ value: true }));

vi.mock("shiki", async (importOriginal) => {
  const actual = await importOriginal<typeof import("shiki")>();
  return {
    ...actual,
    createHighlighter: (...args: Parameters<typeof actual.createHighlighter>) => {
      if (failNext.value) {
        failNext.value = false;
        return Promise.reject(new Error("chunk failed"));
      }
      return actual.createHighlighter(...args);
    },
  };
});

import { highlightLines } from "./highlight";

describe("highlightLines after a failed start", () => {
  it("creates the highlighter afresh instead of keeping the failure", async () => {
    await expect(highlightLines("package main", "go")).rejects.toThrow("chunk failed");
    const lines = await highlightLines("package main", "go");
    expect(lines[0]).toContain("--shiki-light:");
  });
});

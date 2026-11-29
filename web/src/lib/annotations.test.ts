import { describe, expect, it } from "vitest";

import { annotationExcerpt, formatAnnotationsForPrompt } from "./annotations";

describe("annotations", () => {
  it("formats a single quote and multiple numbered annotations cleanly", () => {
    expect(
      formatAnnotationsForPrompt([{ id: "1", itemId: "m1", quote: "line A\nline B", note: "" }], "请解释这里"),
    ).toBe("[引用]\n> line A\n> line B\n\n请解释这里");

    expect(
      formatAnnotationsForPrompt(
        [
          { id: "1", itemId: "m1", quote: "foo()", note: "改为异步" },
          { id: "2", itemId: "m2", quote: "bar()", note: "" },
        ],
        "",
      ),
    ).toBe("[引用 #1]\n> foo()\n批注：改为异步\n\n[引用 #2]\n> bar()");
  });

  it("truncates long multi-line quotes into crisp chip excerpts", () => {
    expect(annotationExcerpt("hello\n   world", 20)).toBe("hello world");
    expect(annotationExcerpt("a".repeat(50), 10)).toBe("aaaaaaaaa…");
  });
});

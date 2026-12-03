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

  it("formats file-location annotations with path:Lstart-Lend and fenced code blocks", () => {
    expect(
      formatAnnotationsForPrompt(
        [
          {
            id: "1",
            itemId: "file:src/app.ts:10-12",
            quote: "  const x = 1;\n  return x;\n",
            note: "",
            location: { path: "src/app.ts", startLine: 10, endLine: 12 },
          },
        ],
        "帮我重构这段",
      ),
    ).toBe("[引用] src/app.ts:L10-L12\n```\n  const x = 1;\n  return x;\n```\n\n帮我重构这段");

    expect(
      formatAnnotationsForPrompt(
        [
          {
            id: "1",
            itemId: "file:README.md:5-5",
            quote: "```ts\nconst a = 1;\n```",
            note: "更新示例",
            location: { path: "README.md", startLine: 5, endLine: 5 },
          },
          { id: "2", itemId: "m1", quote: "keep this", note: "" },
        ],
        "",
      ),
    ).toBe("[引用 #1] README.md:L5\n````\n```ts\nconst a = 1;\n```\n````\n批注：更新示例\n\n[引用 #2]\n> keep this");
  });
});

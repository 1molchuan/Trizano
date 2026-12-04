import { describe, expect, it } from "vitest";

import { parsePatch } from "~/lib/diff";
import { escapeHtml, highlightTokens } from "~/lib/highlight";
import { diffLineWords, hunkWordDiffs, overlayRanges, renderDiffSpans, type CharRange } from "~/lib/wordDiff";

const slice = (text: string, ranges: readonly CharRange[]) => ranges.map((r) => text.slice(r.start, r.end));

describe("diffLineWords", () => {
  it("highlights only the changed identifier on a line", () => {
    const oldText = "const totalCount = computeTotal(items);";
    const newText = "const itemCount = computeTotal(items);";
    const res = diffLineWords(oldText, newText);
    expect(slice(oldText, res.old)).toEqual(["totalCount"]);
    expect(slice(newText, res.new)).toEqual(["itemCount"]);
  });

  it("handles mixed CJK and English text per character and identifier", () => {
    const oldText = 'return "显示旧的 worktree 变更，共 3 项";';
    const newText = 'return "显示新的 worktree 差异，共 12 项";';
    const res = diffLineWords(oldText, newText);
    expect(slice(oldText, res.old)).toEqual(["旧", "变更", "3"]);
    expect(slice(newText, res.new)).toEqual(["新", "差异", "12"]);
  });

  it("suppresses word diff when two paired lines have low similarity", () => {
    const oldText = "    const user = await fetchAccount(id);";
    const newText = '    return renderError("not found", 404);';
    expect(diffLineWords(oldText, newText)).toEqual({ old: [], new: [] });
  });
});

describe("hunkWordDiffs and token overlay", () => {
  it("splits Shiki tokens across changed ranges while keeping syntax styles", async () => {
    const oldText = 'const label = "打开旧视图";';
    const newText = 'const label = "打开新视图";';
    const { new: ranges } = diffLineWords(oldText, newText);
    const [tokens] = await highlightTokens(newText, "ts");
    const spans = overlayRanges(tokens!, ranges);

    expect(spans.map((s) => s.text).join("")).toBe(newText);
    const changed = spans.filter((s) => s.changed);
    expect(changed.map((s) => s.text)).toEqual(["新"]);
    // The split string token keeps its Shiki light/dark CSS variables on both parts.
    expect(changed[0]!.style).toContain("--shiki-light:");
    expect(changed[0]!.style).toContain("--shiki-dark:");

    const html = renderDiffSpans(spans, "add");
    expect(html).toContain('<mark class="diff-word-add" style="');
    expect(html).toContain(">新</mark>");
    expect(html.replace(/<[^>]+>/g, "")).toBe(escapeHtml(newText));
  });

  it("splits ranges spanning multiple tokens and pairs runs in hunks", () => {
    const tokens = [
      { text: "foo", style: "--shiki-light:#111" },
      { text: ".", style: "--shiki-light:#222" },
      { text: "bar", style: "--shiki-light:#333" },
    ];
    expect(overlayRanges(tokens, [{ start: 1, end: 5 }])).toEqual([
      { text: "f", style: "--shiki-light:#111", changed: false },
      { text: "oo", style: "--shiki-light:#111", changed: true },
      { text: ".", style: "--shiki-light:#222", changed: true },
      { text: "b", style: "--shiki-light:#333", changed: true },
      { text: "ar", style: "--shiki-light:#333", changed: false },
    ]);

    const [file] = parsePatch(`diff --git a/a.ts b/a.ts
--- a/a.ts
+++ b/a.ts
@@ -1,3 +1,4 @@
 keep
-const a = oldName;
+const a = newName;
+const extra = 1;
`);
    const diffs = hunkWordDiffs(file!.hunks);
    const [ctx, del, add, extra] = file!.hunks[0]!.lines;
    expect(diffs.has(ctx!)).toBe(false);
    expect(diffs.has(extra!)).toBe(false);
    expect(slice(del!.text, diffs.get(del!)!)).toEqual(["oldName"]);
    expect(slice(add!.text, diffs.get(add!)!)).toEqual(["newName"]);
  });
});

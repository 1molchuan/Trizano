import { describe, expect, it } from "vitest";

import { highlightLines } from "./highlight";

describe("highlightLines", () => {
  it("gives one line of HTML per line, colored for both themes", async () => {
    const lines = await highlightLines("package main\n\nfunc main() {}\n", "go");
    expect(lines).toHaveLength(4);
    expect(lines[0]).toContain("--shiki-light:");
    expect(lines[0]).toContain("--shiki-dark:");
    expect(lines[0]!.replace(/<[^>]+>/g, "")).toBe("package main");
    expect(lines[3]).toBe("");
  });

  it("escapes what it highlights", async () => {
    const lines = await highlightLines('<a href="x">&</a>', "html");
    expect(lines[0]).toContain("&lt;");
    expect(lines[0]).toContain("&amp;");
    expect(lines[0]).not.toContain("<a ");
  });

  it("leaves unknown or missing languages plain", async () => {
    expect(await highlightLines("a <b>\nc", "no-such-language")).toEqual(["a &lt;b&gt;", "c"]);
    expect(await highlightLines("x & y", undefined)).toEqual(["x &amp; y"]);
  });
});

describe("highlightLines language names", () => {
  it("takes fence languages in any case and with stray spaces", async () => {
    const lines = await highlightLines('{"a": 1}', " JSON ");
    expect(lines[0]).toContain("--shiki-light:");
    expect((await highlightLines("const a = 1", "TypeScript"))[0]).toContain("--shiki-light:");
  });

  it("does not take names off the object prototype for languages", async () => {
    expect(await highlightLines("x", "constructor")).toEqual(["x"]);
    expect(await highlightLines("x", "toString")).toEqual(["x"]);
  });
});

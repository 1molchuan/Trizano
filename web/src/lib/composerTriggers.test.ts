import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { SlashCommandSchema } from "@molchuan/proto/node/v1/agent";

import { applyCompletion, charPositions, detectTrigger, rankCommands } from "./composerTriggers";

describe("detectTrigger", () => {
  it("offers commands only at the start of the message", () => {
    expect(detectTrigger("/", 1)).toEqual({ kind: "slash", query: "", start: 0, end: 1 });
    expect(detectTrigger("/comp", 5)).toEqual({ kind: "slash", query: "comp", start: 0, end: 5 });
    expect(detectTrigger("看 /comp", 7)).toBeNull();
    expect(detectTrigger("/compact now", 12)).toBeNull();
    expect(detectTrigger("x\n/comp", 7)).toBeNull();
  });

  it("offers files after an @ that starts a word", () => {
    expect(detectTrigger("@", 1)).toEqual({ kind: "mention", query: "", start: 0, end: 1 });
    expect(detectTrigger("看看 @src/ma", 10)).toEqual({ kind: "mention", query: "src/ma", start: 3, end: 10 });
    expect(detectTrigger("第一行\n@ma", 7)).toEqual({ kind: "mention", query: "ma", start: 4, end: 7 });
    expect(detectTrigger("a@b.com", 7)).toBeNull();
    expect(detectTrigger("看看@src", 6)).toBeNull();
    expect(detectTrigger("@src 然后", 7)).toBeNull();
  });

  it("takes Chinese around and inside the word", () => {
    expect(detectTrigger("改一下 @文档/说明 吧", 10)).toEqual({ kind: "mention", query: "文档/说明", start: 4, end: 10 });
  });

  it("reaches to the end of the word when the caret is in its middle", () => {
    expect(detectTrigger("看 @src/main.go 吧", 6)).toEqual({ kind: "mention", query: "src", start: 2, end: 14 });
    expect(detectTrigger("/compact", 3)).toEqual({ kind: "slash", query: "co", start: 0, end: 8 });
  });

  it("offers agents and sessions on # and full-width ＃, including right after CJK", () => {
    expect(detectTrigger("#", 1)).toEqual({ kind: "delegate", query: "", start: 0, end: 1 });
    expect(detectTrigger("请让＃agy", 6)).toEqual({ kind: "delegate", query: "agy", start: 2, end: 6 });
    expect(detectTrigger("让#claude 检查", 8)).toEqual({ kind: "delegate", query: "claude", start: 1, end: 8 });
    expect(detectTrigger("foo#bar", 7)).toBeNull();
    expect(detectTrigger("http://example.com#top", 22)).toBeNull();
  });
});

describe("applyCompletion", () => {
  it("replaces the word and puts the caret after the insert", () => {
    const t = detectTrigger("看 @ma 吧", 5)!;
    expect(applyCompletion("看 @ma 吧", t, "@src/main.go ")).toEqual({ text: "看 @src/main.go 吧", caret: 15 });
  });

  it("replaces the rest of the word after the caret", () => {
    const t = detectTrigger("@src/main.go", 3)!;
    expect(applyCompletion("@src/main.go", t, "@src/lib.go ")).toEqual({ text: "@src/lib.go ", caret: 12 });
  });

  it("completes a command at the end", () => {
    const t = detectTrigger("/con", 4)!;
    expect(applyCompletion("/con", t, "/context ")).toEqual({ text: "/context ", caret: 9 });
  });
});

describe("rankCommands", () => {
  const cmd = (name: string, aliases: string[] = []) => create(SlashCommandSchema, { name, aliases });
  const commands = [cmd("context"), cmd("compact"), cmd("clear", ["reset"]), cmd("cost"), cmd("init")];

  it("puts prefix matches of names and aliases before other matches", () => {
    expect(rankCommands(commands, "co").map((c) => c.name)).toEqual(["context", "compact", "cost"]);
    expect(rankCommands(commands, "re").map((c) => c.name)).toEqual(["clear"]);
    expect(rankCommands(commands, "t").map((c) => c.name)).toEqual(["context", "compact", "clear", "cost", "init"]);
    expect(rankCommands(commands, "").length).toBe(5);
  });
});

describe("charPositions", () => {
  it("turns byte offsets into string indices", () => {
    expect([...charPositions("src/main.go", [4, 5])]).toEqual([4, 5]);
    // "文" is three bytes in UTF-8.
    expect([...charPositions("文档/main", [0, 3, 7])]).toEqual([0, 1, 3]);
  });
});

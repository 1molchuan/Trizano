import { describe, expect, it } from "vitest";

import { planTerminalInsert } from "./insert";

describe("planTerminalInsert", () => {
  it("uses bracketed paste when DECSET 2004 is active", () => {
    expect(planTerminalInsert("echo a\necho b", true)).toEqual({ kind: "paste", text: "echo a\necho b" });
    expect(planTerminalInsert("git status", true)).toEqual({ kind: "paste", text: "git status" });
  });

  it("sends single-line text without trailing newlines when bracketed paste is off", () => {
    expect(planTerminalInsert("git status\r\n", false)).toEqual({ kind: "send", text: "git status" });
    expect(planTerminalInsert("git status\n", false)).toEqual({ kind: "send", text: "git status" });
    expect(planTerminalInsert("git status", false)).toEqual({ kind: "send", text: "git status" });
  });

  it("refuses multi-line text when bracketed paste is off", () => {
    expect(planTerminalInsert("echo a\necho b", false)).toEqual({
      kind: "refuse",
      reason: "该终端未开启括号粘贴，多行命令无法安全插入",
    });
    expect(planTerminalInsert("echo a\r\necho b", false)).toEqual({
      kind: "refuse",
      reason: "该终端未开启括号粘贴，多行命令无法安全插入",
    });
  });
});

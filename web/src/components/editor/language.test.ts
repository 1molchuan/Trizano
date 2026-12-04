import { describe, expect, it, vi } from "vitest";

vi.mock("~/rpc/client", () => ({ nodeApi: () => ({ files: { writeFile: vi.fn() } }) }));

import { detectLanguage, firstLineOf, langFromShebang, languageLabel, resolveModelLanguage } from "./language";
import { ModelPool, type TextModelLike } from "./models";

function fakeModel(initial: string): TextModelLike {
  let value = initial;
  return {
    getValue: () => value,
    setValue: (v) => {
      value = v;
    },
    getAlternativeVersionId: () => 1,
    onDidChangeContent: () => ({ dispose: () => {} }),
    dispose: () => {},
  };
}

describe("shebang language detection", () => {
  it("recognizes direct paths and env shebangs including versioned interpreters", () => {
    expect(langFromShebang("#!/bin/bash")).toBe("bash");
    expect(langFromShebang("#!/usr/bin/env python3")).toBe("python");
    expect(langFromShebang("#!/usr/bin/env -S python3.12 -u")).toBe("python");
    expect(langFromShebang("#!/usr/bin/env FOO=1 node")).toBe("javascript");
    expect(langFromShebang("#!/usr/bin/env tsx")).toBe("typescript");
    expect(langFromShebang("#!/usr/bin/ruby3.2")).toBe("ruby");
    expect(langFromShebang("not a shebang")).toBeUndefined();
    expect(langFromShebang("#!/usr/bin/env unknown-tool")).toBeUndefined();
  });

  it("falls back to shebang only when path gives no language", () => {
    expect(detectLanguage("bin/deploy", firstLineOf("#!/usr/bin/env python3\r\nprint(1)"))).toBe("python");
    expect(detectLanguage("script.sh", "#!/usr/bin/env python3")).toBe("sh");
    expect(detectLanguage("README", "hello")).toBeUndefined();
  });

  it("prefers manual language override over path and shebang and keeps it in ModelPool", () => {
    const pool = new ModelPool();
    pool.register({ nodeId: "n1", workspace: "workspaces/w1", wsKey: "n1/workspaces/w1", path: "bin/tool", model: fakeModel("#!/bin/sh\n"), sha256: "s1" });
    expect(resolveModelLanguage("bin/tool", "#!/bin/sh", pool.get("n1/workspaces/w1", "bin/tool")!.languageOverride)).toBe("bash");

    pool.setLanguageOverride("n1/workspaces/w1", "bin/tool", "python");
    expect(pool.get("n1/workspaces/w1", "bin/tool")!.languageOverride).toBe("python");
    expect(resolveModelLanguage("bin/tool", "#!/bin/sh", pool.get("n1/workspaces/w1", "bin/tool")!.languageOverride)).toBe("python");
    expect(languageLabel("ts")).toBe("TypeScript");
    expect(languageLabel("plaintext")).toBe("纯文本");
  });
});

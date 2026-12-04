import { describe, expect, it } from "vitest";

import { detectLanguage, firstLineOf, langFromShebang } from "./language";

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
});

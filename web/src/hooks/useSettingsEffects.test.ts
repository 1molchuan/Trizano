import { describe, expect, it } from "vitest";

import { monoFontStack } from "./useSettingsEffects";

describe("monoFontStack", () => {
  it("quotes a single family ahead of the built-in stack", () => {
    expect(monoFontStack("JetBrains Mono")).toBe('"JetBrains Mono", var(--font-mono-stack)');
  });

  it("keeps a comma-separated list as its own fallback chain", () => {
    expect(monoFontStack("Fira Code, 'Cascadia Code' ,\"Source Code Pro\", monospace")).toBe(
      '"Fira Code", "Cascadia Code", "Source Code Pro", monospace, var(--font-mono-stack)',
    );
  });

  it("leaves generic keywords bare, drops empty entries and escapes quotes", () => {
    expect(monoFontStack("ui-monospace,, My\"Font ")).toBe('ui-monospace, "My\\"Font", var(--font-mono-stack)');
  });
});

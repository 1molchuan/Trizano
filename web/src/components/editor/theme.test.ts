import { describe, expect, it } from "vitest";

import { buildMonacoColors, buildMonacoTheme, longHex, type CssVars } from "./theme";

const LIGHT_VARS: CssVars = {
  "--background": "#ffffff",
  "--foreground": "#111318",
  "--muted-foreground": "#6b7280",
  "--accent": "#0f172a0d",
  "--accent-selected": "#2563eb18",
  "--border": "#0f172a14",
  "--border-line": "#0f172a16",
  "--border-strong": "#0f172a30",
  "--popover": "#ffffff",
  "--popover-foreground": "#111318",
  "--code-background": "#f6f7f9",
  "--info-surface": "#2563eb1a",
  "--ring": "#2563eb",
  "--scrollbar-thumb": "#0f172a38",
  "--diff-addition": "#16a34a24",
  "--diff-deletion": "#dc262622",
  "--diff-addition-foreground": "#15803d",
  "--diff-deletion-foreground": "#b91c1c",
};

const DARK_VARS: CssVars = {
  "--background": "#141518",
  "--foreground": "#eceef2",
  "--muted-foreground": "#7a8191",
  "--accent": "#ffffff0e",
  "--accent-selected": "#ffffff1a",
  "--border": "#ffffff12",
  "--border-line": "#ffffff14",
  "--border-strong": "#ffffff2e",
  "--popover": "#202329",
  "--popover-foreground": "#eceef2",
  "--code-background": "#0d0e11",
  "--info-surface": "#5b8ef424",
  "--ring": "#5b8ef4",
  "--scrollbar-thumb": "#ffffff30",
  "--diff-addition": "#22c55e28",
  "--diff-deletion": "#ef44442b",
  "--diff-addition-foreground": "#4ade80",
  "--diff-deletion-foreground": "#f87171",
};

describe("theme variable mapping to Monaco theme", () => {
  it("maps index.css light and dark variables to editor and diff colors", () => {
    const lightColors = buildMonacoColors(LIGHT_VARS, false);
    expect(lightColors["editor.background"]).toBe("#ffffff");
    expect(lightColors["editor.foreground"]).toBe("#111318");
    expect(lightColors["editorLineNumber.foreground"]).toBe("#6b7280");
    expect(lightColors["diffEditor.insertedLineBackground"]).toBe("#16a34a24");
    expect(lightColors["diffEditor.removedLineBackground"]).toBe("#dc262622");
    expect(lightColors["diffEditor.insertedTextBackground"]).toBe("#15803d48");
    expect(lightColors["diffEditor.removedTextBackground"]).toBe("#b91c1c48");
    expect(lightColors["diffEditorOverview.insertedForeground"]).toBe("#15803d");
    expect(lightColors["diffEditorOverview.removedForeground"]).toBe("#b91c1c");

    const darkColors = buildMonacoColors(DARK_VARS, true);
    expect(darkColors["editor.background"]).toBe("#141518");
    expect(darkColors["editor.foreground"]).toBe("#eceef2");
    expect(darkColors["diffEditor.insertedLineBackground"]).toBe("#22c55e28");
    expect(darkColors["diffEditor.removedLineBackground"]).toBe("#ef44442b");
    expect(darkColors["diffEditor.insertedTextBackground"]).toBe("#4ade8048");
    expect(darkColors["diffEditor.removedTextBackground"]).toBe("#f8717148");
    for (let i = 1; i <= 6; i++) {
      expect(lightColors[`editorBracketHighlight.foreground${i}`]).toMatch(/^#[0-9a-f]{6}$/i);
      expect(darkColors[`editorBracketHighlight.foreground${i}`]).toMatch(/^#[0-9a-f]{6}$/i);
      expect(darkColors[`editorBracketHighlight.foreground${i}`]).not.toBe(lightColors[`editorBracketHighlight.foreground${i}`]);
    }
  });

  it("preserves Shiki token rules while overriding theme colors", () => {
    const shikiTheme = {
      base: "vs-dark" as const,
      inherit: false,
      rules: [{ token: "keyword", foreground: "ff7b72" }],
      colors: { "editor.background": "#22272e", "badge.background": "#316dca" },
    };

    const merged = buildMonacoTheme(shikiTheme, DARK_VARS);
    expect(merged.base).toBe("vs-dark");
    expect(merged.rules).toEqual(shikiTheme.rules);
    expect(merged.colors["editor.background"]).toBe("#141518");
    expect(merged.colors["badge.background"]).toBe("#316dca");
  });

  it("spells short hex colors out, as the codex theme's #fff, which Monaco refuses", () => {
    expect(longHex("#fff")).toBe("#ffffff");
    expect(longHex("#0f17")).toBe("#00ff1177");
    expect(longHex("#141518")).toBe("#141518");
  });
});

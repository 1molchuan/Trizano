import { describe, expect, it } from "vitest";

import {
  buildCustomCssVars,
  committedHex,
  contrastForeground,
  isDarkColor,
  normalizeHex,
  relativeLuminance,
} from "./colorTheme";

describe("colorTheme", () => {
  it("normalizes short and full hex strings", () => {
    expect(normalizeHex("#000")).toBe("#000000");
    expect(normalizeHex("FFF")).toBe("#ffffff");
    expect(normalizeHex(" #2563EB ")).toBe("#2563eb");
    expect(normalizeHex("not-a-color")).toBeNull();
  });

  it("commits only a full hex while typing and any valid hex when the edit ends", () => {
    // Typing #112233 must not expand #112 to #111122 halfway through.
    expect(committedHex("#1", false)).toBeNull();
    expect(committedHex("#112", false)).toBeNull();
    expect(committedHex("#1122", false)).toBeNull();
    expect(committedHex("#112233", false)).toBe("#112233");
    expect(committedHex("AABBCC", false)).toBe("#aabbcc");
    expect(committedHex("#112", true)).toBe("#111122");
    expect(committedHex("#1122", true)).toBeNull();
    expect(committedHex("", true)).toBeNull();
  });

  it("picks crisp pure white text on black and dark backgrounds", () => {
    expect(isDarkColor("#000000")).toBe(true);
    expect(isDarkColor("#141518")).toBe(true);
    expect(isDarkColor("#ffffff")).toBe(false);
    expect(relativeLuminance("#000000")).toBe(0);
    expect(relativeLuminance("#ffffff")).toBeCloseTo(1, 5);
    expect(contrastForeground("#000000")).toBe("#ffffff");
    expect(contrastForeground("#111827")).toBe("#ffffff");
    expect(contrastForeground("#ffffff")).toBe("#111318");
  });

  it("derives pure white foreground tokens when pure black background is chosen", () => {
    const res = buildCustomCssVars({ background: "#000000", accent: "#3b82f6" }, false);
    expect(res.effectiveDark).toBe(true);
    expect(res.vars["--background"]).toBe("#000000");
    expect(res.vars["--foreground"]).toBe("#ffffff");
    expect(res.vars["--card-foreground"]).toBe("#ffffff");
    expect(res.vars["--message-foreground"]).toBe("#ffffff");
    expect(res.vars["--message-action"]).toBe("#3b82f6");
    expect(res.vars["--message-action-foreground"]).toBe("#ffffff");
  });

  it("derives dark foreground tokens on custom light backgrounds", () => {
    const res = buildCustomCssVars({ background: "#f8fafc", accent: "#facc15" }, true);
    expect(res.effectiveDark).toBe(false);
    expect(res.vars["--foreground"]).toBe("#111318");
    expect(res.vars["--message-action-foreground"]).toBe("#111318");
  });
});

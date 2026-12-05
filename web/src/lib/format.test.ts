import { afterEach, describe, expect, it, vi } from "vitest";

import { formatBytes, formatClock, formatElapsed, formatLiveDuration, formatPercent, formatTokens } from "./format";
import { resetSettings, setSetting } from "./settings";

describe("formatTokens", () => {
  it("groups thousands below 万 and counts in 万 from there", () => {
    expect(formatTokens(812)).toBe("812");
    expect(formatTokens(8948)).toBe("8,948");
    expect(formatTokens(225_000n)).toBe("22.5万");
    expect(formatTokens(60_000)).toBe("6万");
    expect(formatTokens(800_000)).toBe("80万");
  });
});

describe("formatPercent", () => {
  it("keeps one decimal", () => {
    expect(formatPercent(0.2812)).toBe("28.1%");
    expect(formatPercent(0)).toBe("0.0%");
  });
});

describe("formatElapsed", () => {
  it("reads in seconds, minutes or hours", () => {
    expect(formatElapsed(12.7)).toBe("12 秒");
    expect(formatElapsed(65)).toBe("1 分 05 秒");
    expect(formatElapsed(3720)).toBe("1 小时 02 分");
  });
});

describe("formatLiveDuration", () => {
  it("formats compact live durations across seconds, minutes and hours", () => {
    expect(formatLiveDuration(-3)).toBe("0s");
    expect(formatLiveDuration(0)).toBe("0s");
    expect(formatLiveDuration(42.9)).toBe("42s");
    expect(formatLiveDuration(65)).toBe("1m 05s");
    expect(formatLiveDuration(134)).toBe("2m 14s");
    expect(formatLiveDuration(3720)).toBe("1h 02m");
  });
});

describe("formatBytes", () => {
  it("picks the unit", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1536)).toBe("1.5 KB");
    expect(formatBytes(3n * 1024n * 1024n)).toBe("3 MB");
  });
});

describe("formatClock", () => {
  // Settings write through window.localStorage.
  const held = new Map<string, string>();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (k: string) => held.get(k) ?? null,
      setItem: (k: string, v: string) => void held.set(k, v),
      removeItem: (k: string) => void held.delete(k),
    },
  });
  afterEach(resetSettings);

  const now = new Date(2026, 10, 29, 18, 0);
  const at = new Date(2026, 10, 29, 14, 5);

  it("follows the time format setting", () => {
    expect(formatClock(at, now)).toBe(at.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" }));
    setSetting("timeFormat", "24h");
    expect(formatClock(at, now)).toBe("14:05");
    setSetting("timeFormat", "12h");
    expect(formatClock(at, now)).toBe("下午2:05");
  });

  it("names the day when it is not today", () => {
    setSetting("timeFormat", "24h");
    expect(formatClock(new Date(2026, 10, 28, 9, 30), now)).toBe("11月28日 09:30");
  });
});

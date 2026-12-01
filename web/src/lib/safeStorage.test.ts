import { beforeEach, describe, expect, it, vi } from "vitest";

import { isRecord, parseBigInt, parseNumber, readJSON, readText, writeJSON, writeText } from "./safeStorage";

let held: Map<string, string>;

beforeEach(() => {
  held = new Map();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (k: string) => held.get(k) ?? null,
      setItem: (k: string, v: string) => {
        if (v.length > 20) throw new DOMException("full", "QuotaExceededError");
        held.set(k, v);
      },
      removeItem: (k: string) => void held.delete(k),
    },
  });
});

const shape = (raw: unknown) => (isRecord(raw) && typeof raw.a === "number" ? { a: raw.a } : undefined);

describe("safeStorage", () => {
  it("reads nothing from malformed or misshapen JSON", () => {
    held.set("bad", "{not json");
    held.set("shape", '{"a":"x"}');
    held.set("good", '{"a":1}');
    expect(readJSON("bad", shape)).toBeUndefined();
    expect(readJSON("shape", shape)).toBeUndefined();
    expect(readJSON("missing", shape)).toBeUndefined();
    expect(readJSON("good", shape)).toEqual({ a: 1 });
  });

  it("keeps going when the storage is full", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    writeText("k", "x".repeat(30));
    writeJSON("j", { a: 1 });
    expect(held.has("k")).toBe(false);
    expect(readJSON("j", shape)).toEqual({ a: 1 });
    expect(warn).toHaveBeenCalledOnce();
  });

  it("reads nothing where the browser blocks the storage", () => {
    vi.stubGlobal("window", {
      get localStorage(): Storage {
        throw new DOMException("blocked", "SecurityError");
      },
    });
    expect(readText("k")).toBeNull();
    expect(() => writeText("k", "v")).not.toThrow();
  });

  it("parses numbers and bigints only when well formed", () => {
    expect(parseBigInt("42")).toBe(42n);
    expect(parseBigInt("4.2")).toBeUndefined();
    expect(parseBigInt("x")).toBeUndefined();
    expect(parseBigInt(null)).toBeUndefined();
    expect(parseNumber("240")).toBe(240);
    expect(parseNumber("NaN")).toBeUndefined();
    expect(parseNumber("")).toBeUndefined();
  });
});

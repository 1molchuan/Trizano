import { describe, expect, it } from "vitest";

import { parseBootstrapHash } from "./bootstrap";

describe("parseBootstrapHash", () => {
  it("extracts bootstrap token from simple hash", () => {
    expect(parseBootstrapHash("#bootstrap=abc123_XYZ-9")).toBe("abc123_XYZ-9");
  });

  it("extracts bootstrap token among multiple hash params", () => {
    expect(parseBootstrapHash("#foo=1&bootstrap=tok_42&bar=2")).toBe("tok_42");
  });

  it("accepts hash without leading #", () => {
    expect(parseBootstrapHash("bootstrap=plainToken")).toBe("plainToken");
  });

  it("returns null when missing or empty", () => {
    expect(parseBootstrapHash("")).toBeNull();
    expect(parseBootstrapHash("#")).toBeNull();
    expect(parseBootstrapHash("#other=1")).toBeNull();
    expect(parseBootstrapHash("#bootstrap=")).toBeNull();
    expect(parseBootstrapHash("#bootstrap=%20%20")).toBeNull();
  });
});

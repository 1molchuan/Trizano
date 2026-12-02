import { describe, expect, it, vi } from "vitest";

vi.mock("~/rpc/client", () => ({ nodeApi: () => ({}) }));

import { formatBinaryBytes, formatBinaryRate, formatCompactUptime, percentOf } from "./health";

describe("telemetry binary formatting", () => {
  it("formats IEC binary bytes", () => {
    expect(formatBinaryBytes(0)).toBe("0 B");
    expect(formatBinaryBytes(512)).toBe("512 B");
    expect(formatBinaryBytes(1536)).toBe("1.5 KiB");
    expect(formatBinaryBytes(562n * 1024n * 1024n)).toBe("562 MiB");
    expect(formatBinaryBytes(Math.round(4.3 * 1024 ** 3))).toBe("4.3 GiB");
    expect(formatBinaryBytes(252n * 1024n ** 3n)).toBe("252 GiB");
  });

  it("formats binary network rates", () => {
    expect(formatBinaryRate(0)).toBe("0 B/s");
    expect(formatBinaryRate(88.2 * 1024)).toBe("88.2 KiB/s");
    expect(formatBinaryRate(112 * 1024)).toBe("112 KiB/s");
    expect(formatBinaryRate(1.5 * 1024 * 1024)).toBe("1.5 MiB/s");
  });

  it("formats compact uptime and percentages", () => {
    expect(formatCompactUptime(0n)).toBe("—");
    expect(formatCompactUptime(30n)).toBe("1m");
    expect(formatCompactUptime(3660n)).toBe("1h 1m");
    expect(formatCompactUptime(BigInt(21 * 86400 + 22 * 3600 + 39 * 60))).toBe("21d 22h 39m");
    expect(percentOf(55n, 100n)).toBe(55);
    expect(percentOf(10n, 0n)).toBe(0);
  });
});

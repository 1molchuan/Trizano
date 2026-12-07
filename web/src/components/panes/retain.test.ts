import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { RETAIN_UNMOUNT_MS, RetainedPool } from "./retain";

describe("RetainedPool", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("unmounts an inactive retained pane after RETAIN_UNMOUNT_MS and renders it again when switched back", () => {
    const onEvict = vi.fn();
    const pool = new RetainedPool<"terminal" | "files">(onEvict);
    const retainable = ["terminal", "files"] as const;

    // Terminal starts active and mounted; files has not been shown yet.
    pool.sync("terminal", retainable);
    expect(pool.isMounted("terminal", "terminal")).toBe(true);
    expect(pool.isMounted("files", "terminal")).toBe(false);

    // Switching to files keeps terminal mounted until the timeout expires.
    pool.sync("files", retainable);
    expect(pool.isMounted("terminal", "files")).toBe(true);
    vi.advanceTimersByTime(RETAIN_UNMOUNT_MS - 1);
    expect(pool.isMounted("terminal", "files")).toBe(true);
    expect(onEvict).not.toHaveBeenCalled();

    // Past the timeout, terminal unmounts.
    vi.advanceTimersByTime(1);
    expect(pool.isMounted("terminal", "files")).toBe(false);
    expect(onEvict).toHaveBeenCalledTimes(1);

    // Switching back to terminal renders it again, and returning before expiry cancels eviction.
    expect(pool.isMounted("terminal", "terminal")).toBe(true);
    pool.sync("terminal", retainable);
    pool.sync("files", retainable);
    vi.advanceTimersByTime(RETAIN_UNMOUNT_MS - 1);
    pool.sync("terminal", retainable);
    vi.advanceTimersByTime(RETAIN_UNMOUNT_MS);
    expect(pool.isMounted("terminal", "terminal")).toBe(true);

    pool.dispose();
  });
});

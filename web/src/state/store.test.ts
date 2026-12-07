import { describe, expect, it, vi } from "vitest";
import { createStore } from "zustand";

import { MAX_HIDDEN_TIMELINES, oncePerTask, resetAppStore, showTimeline, TIMELINE_RETAIN_MS, useAppStore } from "./store";

describe("oncePerTask", () => {
  it("tells its listeners once of the changes made in one task", async () => {
    const store = createStore(() => ({ n: 0 }));
    const views = oncePerTask(store);
    const heard: [number, number][] = [];
    let plain = 0;
    views.subscribe((state, prev) => heard.push([state.n, prev.n]));
    store.subscribe(() => plain++);

    for (let i = 1; i <= 10; i++) store.setState({ n: i });
    expect(heard).toEqual([]);
    expect(plain).toBe(10);
    await vi.waitFor(() => expect(heard).toEqual([[10, 0]]));

    store.setState({ n: 11 });
    await vi.waitFor(() =>
      expect(heard).toEqual([
        [10, 0],
        [11, 10],
      ]),
    );
  });

  it("stops telling a listener that unsubscribed", async () => {
    const store = createStore(() => ({ n: 0 }));
    const views = oncePerTask(store);
    let heard = 0;
    let other = 0;
    const stop = views.subscribe(() => heard++);
    views.subscribe(() => other++);
    stop();
    store.setState({ n: 1 });
    await vi.waitFor(() => expect(other).toBe(1));
    expect(heard).toBe(0);
  });
});

describe("showTimeline", () => {
  const seed = (key: string) =>
    useAppStore.setState((s) => ({
      timelines: { ...s.timelines, [key]: { rev: 1n, items: [], earlier: 0 } },
      commands: { ...s.commands, [key]: [] },
    }));

  it("evicts hidden timelines after 90s unless shown again, and drops the oldest beyond 6", () => {
    vi.useFakeTimers();
    try {
      resetAppStore();
      seed("n1/sessions/a");
      const unshowA1 = showTimeline("n1/sessions/a");
      const unshowA2 = showTimeline("n1/sessions/a");
      unshowA1();
      vi.advanceTimersByTime(TIMELINE_RETAIN_MS);
      expect(useAppStore.getState().timelines["n1/sessions/a"]).toBeDefined();

      // Refcount reaches 0: stays before 90s, evicted at 90s along with its commands.
      unshowA2();
      vi.advanceTimersByTime(TIMELINE_RETAIN_MS - 1);
      expect(useAppStore.getState().timelines["n1/sessions/a"]).toBeDefined();
      vi.advanceTimersByTime(1);
      expect(useAppStore.getState().timelines["n1/sessions/a"]).toBeUndefined();
      expect(useAppStore.getState().commands["n1/sessions/a"]).toBeUndefined();

      // Shown again within 90s: retained past the original deadline.
      seed("n1/sessions/b");
      const hideB1 = showTimeline("n1/sessions/b");
      hideB1();
      vi.advanceTimersByTime(TIMELINE_RETAIN_MS / 2);
      const hideB2 = showTimeline("n1/sessions/b");
      vi.advanceTimersByTime(TIMELINE_RETAIN_MS);
      expect(useAppStore.getState().timelines["n1/sessions/b"]).toBeDefined();
      expect(useAppStore.getState().commands["n1/sessions/b"]).toBeDefined();
      hideB2();
      vi.advanceTimersByTime(TIMELINE_RETAIN_MS);
      expect(useAppStore.getState().timelines["n1/sessions/b"]).toBeUndefined();

      // More than 6 hidden timelines: evicts the least-recently-hidden one.
      const keys = Array.from({ length: MAX_HIDDEN_TIMELINES + 1 }, (_, i) => `n1/sessions/h${i}`);
      for (const k of keys.slice(0, MAX_HIDDEN_TIMELINES)) {
        seed(k);
        showTimeline(k)();
      }
      // Re-showing and hiding h0 makes h1 the least recently hidden.
      showTimeline(keys[0]!)();
      const extra = keys[MAX_HIDDEN_TIMELINES]!;
      seed(extra);
      showTimeline(extra)();

      const state = useAppStore.getState();
      expect(state.timelines[keys[1]!]).toBeUndefined();
      expect(state.commands[keys[1]!]).toBeUndefined();
      expect(state.timelines[keys[0]!]).toBeDefined();
      expect(state.timelines[extra]).toBeDefined();
      expect(Object.keys(state.timelines)).toHaveLength(MAX_HIDDEN_TIMELINES);
    } finally {
      resetAppStore();
      vi.useRealTimers();
    }
  });
});

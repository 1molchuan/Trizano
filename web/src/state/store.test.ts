import { describe, expect, it, vi } from "vitest";
import { createStore } from "zustand";

import { oncePerTask } from "./store";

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

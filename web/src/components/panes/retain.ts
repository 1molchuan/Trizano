import { useEffect, useState } from "react";

/** Unmount hidden retained panes after 3 min to reclaim xterm WebGL/canvas (~50 MB) and hidden browser/editor memory while surviving quick tab switches. */
export const RETAIN_UNMOUNT_MS = 3 * 60 * 1000;

/**
 * Tracks retainable keys that stay mounted while hidden, evicting each
 * unmountMs after it becomes inactive and canceling eviction if it returns.
 */
export class RetainedPool<K> {
  private readonly mounted = new Set<K>();
  private readonly timers = new Map<K, ReturnType<typeof setTimeout>>();

  constructor(
    private readonly onEvict: () => void = () => {},
    private readonly unmountMs = RETAIN_UNMOUNT_MS,
  ) {}

  /** Records active if retainable, starts timers for hidden retained keys, and drops removed keys. */
  sync(active: K | null, retainable: readonly K[]) {
    const keep = new Set(retainable);
    if (active !== null && keep.has(active)) {
      this.mounted.add(active);
      const timer = this.timers.get(active);
      if (timer !== undefined) {
        clearTimeout(timer);
        this.timers.delete(active);
      }
    }
    for (const key of this.mounted) {
      if (!keep.has(key)) {
        const timer = this.timers.get(key);
        if (timer !== undefined) {
          clearTimeout(timer);
          this.timers.delete(key);
        }
        this.mounted.delete(key);
      } else if (key !== active && !this.timers.has(key)) {
        this.timers.set(
          key,
          setTimeout(() => {
            this.timers.delete(key);
            this.mounted.delete(key);
            this.onEvict();
          }, this.unmountMs),
        );
      }
    }
  }

  /** Whether key should be rendered: always while active, or while retained in the pool. */
  isMounted(key: K, active: K | null): boolean {
    return key === active || this.mounted.has(key);
  }

  dispose() {
    for (const timer of this.timers.values()) clearTimeout(timer);
    this.timers.clear();
  }
}

/** Keeps retainable keys mounted for RETAIN_UNMOUNT_MS after they become inactive. */
export function useRetainedPool<K>(active: K | null, retainable: readonly K[]): RetainedPool<K> {
  const [, setTick] = useState(0);
  const [pool] = useState(() => new RetainedPool<K>(() => setTick((n) => n + 1)));
  useEffect(() => {
    pool.sync(active, retainable);
  });
  useEffect(() => () => pool.dispose(), [pool]);
  return pool;
}

import { readText } from "./safeStorage";

// Opt-in localStorage flag; set to "1" and reload to enable profiling logs.
const PERF_KEY = "trizano.perf";
// W3C Long Tasks threshold above which main-thread work perceptibly stalls input.
const LONG_TASK_MS = 50;
// One 60 Hz frame budget (16.67 ms); a sync event above this drops at least one frame.
const SYNC_EVENT_MS = 16;

export const perfEnabled = readText(PERF_KEY) === "1";

let lastSync: { type: string; start: number; end: number } | undefined;

export function initPerf(): void {
  if (!perfEnabled) return;
  if (typeof PerformanceObserver === "undefined" || !PerformanceObserver.supportedEntryTypes?.includes("longtask")) {
    return;
  }
  const observer = new PerformanceObserver((list) => {
    for (const entry of list.getEntries()) {
      if (entry.duration <= LONG_TASK_MS) continue;
      const end = entry.startTime + entry.duration;
      const event = lastSync && lastSync.start <= end && lastSync.end >= entry.startTime ? ` event=${lastSync.type}` : "";
      console.warn(`[perf] longtask ${entry.duration.toFixed(1)}ms${event}`);
    }
  });
  observer.observe({ entryTypes: ["longtask"] });
}

export async function measureSyncEvent(type: string, fn: () => Promise<void>): Promise<void> {
  const start = performance.now();
  const span = { type, start, end: Infinity };
  lastSync = span;
  try {
    await fn();
  } finally {
    span.end = performance.now();
    const duration = span.end - start;
    if (duration > SYNC_EVENT_MS) {
      console.warn(`[perf] sync ${type} ${duration.toFixed(1)}ms`);
    }
  }
}

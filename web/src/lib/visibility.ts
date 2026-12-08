/**
 * Runs `fn` every `ms` while the page is visible. Clears the interval while
 * hidden; when visibility returns, runs `fn` once immediately (unless
 * `onVisible` is false) and restarts the interval.
 */
export function visibleInterval(
  fn: () => void,
  ms: number,
  opts?: { immediate?: boolean; onVisible?: boolean },
): () => void {
  const immediate = opts?.immediate ?? false;
  const onVisible = opts?.onVisible ?? true;
  let timer: ReturnType<typeof setInterval> | undefined;

  const start = () => {
    if (timer !== undefined) return;
    timer = setInterval(fn, ms);
  };

  const stop = () => {
    if (timer === undefined) return;
    clearInterval(timer);
    timer = undefined;
  };

  const handleVisibility = () => {
    if (document.visibilityState === "visible") {
      if (timer !== undefined) return;
      start();
      if (onVisible) fn();
    } else {
      stop();
    }
  };

  if (document.visibilityState === "visible") {
    start();
    if (immediate) fn();
  }
  document.addEventListener("visibilitychange", handleVisibility);

  return () => {
    stop();
    document.removeEventListener("visibilitychange", handleVisibility);
  };
}

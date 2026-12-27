// How long each step of opening a terminal takes, in the browser console at
// the "verbose" level once localStorage has "trizano:terminal-debug" set: from the click, over the fonts and the WebSocket, to
// the first screen drawn. It tells which step hangs on a bad network.

let lastInput: number | undefined;
// The tests run without a page.
if (typeof window !== "undefined") {
  for (const type of ["pointerdown", "keydown"]) {
    window.addEventListener(type, () => (lastInput = performance.now()), { capture: true, passive: true });
  }
}

/** Logs a step of opening a terminal with how long it took since start. */
export function logStep(what: string, step: string, start: number) {
  if (typeof localStorage === "undefined" || !localStorage.getItem("trizano:terminal-debug")) return;
  console.debug(`[terminal] ${what} · ${step} ${Math.round(performance.now() - start)}ms`);
}

/** Logs when a terminal's view mounts: how long after the click or key that most likely asked for it. */
export function logOpen(name: string) {
  if (lastInput !== undefined) logStep(name, "last click or key → view mounted", lastInput);
}

/** Logs how long a request takes, however it ends. */
export async function timed<T>(what: string, request: Promise<T>): Promise<T> {
  const start = performance.now();
  try {
    return await request;
  } finally {
    logStep(what, "request settled", start);
  }
}

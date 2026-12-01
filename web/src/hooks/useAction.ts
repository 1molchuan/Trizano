import { useCallback, useEffect, useRef, useState } from "react";

import { ConnectError } from "@connectrpc/connect";

import { toast } from "~/state/toast";

/**
 * One user action at a time for a component, as `attempt` runs one: busy
 * while it runs, a second press ignored meanwhile, its requests aborted when
 * the component goes, and its failure toasted unless that abort caused it.
 * The action resolves to undefined when it failed.
 */
export function useAction() {
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const gone = useRef<AbortController>(null);
  useEffect(() => {
    const abort = new AbortController();
    gone.current = abort;
    return () => abort.abort();
  }, []);

  const run = useCallback(async <T>(title: string, action: (signal: AbortSignal) => Promise<T>): Promise<T | undefined> => {
    if (running.current) return undefined;
    running.current = true;
    setBusy(true);
    const { signal } = gone.current!;
    try {
      return await action(signal);
    } catch (err) {
      if (!signal.aborted) toast(title, ConnectError.from(err).rawMessage, { tone: "error" });
      return undefined;
    } finally {
      running.current = false;
      setBusy(false);
    }
  }, []);

  return [busy, run] as const;
}

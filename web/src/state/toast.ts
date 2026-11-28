import { ConnectError } from "@connectrpc/connect";
import { create } from "zustand";

export interface Toast {
  id: number;
  title: string;
  description?: string;
}

interface ToastState {
  toasts: Toast[];
}

export const useToastStore = create<ToastState>(() => ({ toasts: [] }));

const TOAST_MS = 6_000;
let nextId = 1;

export function toast(title: string, description?: string) {
  const id = nextId++;
  useToastStore.setState((s) => ({ toasts: [...s.toasts, { id, title, ...(description ? { description } : {}) }] }));
  setTimeout(() => dismissToast(id), TOAST_MS);
}

export function dismissToast(id: number) {
  useToastStore.setState((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }));
}

/**
 * Runs a user action and reports its failure as a toast, so every button
 * shows why it did not work. Resolves to undefined when the action failed.
 */
export async function attempt<T>(title: string, action: () => Promise<T>): Promise<T | undefined> {
  try {
    return await action();
  } catch (err) {
    toast(title, ConnectError.from(err).rawMessage);
    return undefined;
  }
}

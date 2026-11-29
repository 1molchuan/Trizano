import { ConnectError } from "@connectrpc/connect";
import { create } from "zustand";

export type ToastTone = "info" | "success" | "warning" | "error";

export interface ToastAction {
  label: string;
  run: () => void;
}

export interface Toast {
  id: number;
  title: string;
  description?: string;
  tone: ToastTone;
  action?: ToastAction;
}

interface ToastState {
  toasts: Toast[];
}

export const useToastStore = create<ToastState>(() => ({ toasts: [] }));

const TOAST_MS = 6_000;
let nextId = 1;

export function toast(
  title: string,
  description?: string,
  opts: { tone?: ToastTone; action?: ToastAction; duration?: number } = {},
) {
  const id = nextId++;
  const { tone = "info", action, duration = TOAST_MS } = opts;
  useToastStore.setState((s) => ({ toasts: [...s.toasts, { id, title, description, tone, action }] }));
  setTimeout(() => dismissToast(id), duration);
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
    toast(title, ConnectError.from(err).rawMessage, { tone: "error" });
    return undefined;
  }
}

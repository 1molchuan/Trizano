import { useSyncExternalStore } from "react";

export interface StashedPrompt {
  id: string;
  text: string;
  createdAt: number;
}

const STORAGE_KEY = "molchuan:prompt-stash:v1";
const MAX_STASH = 30;

const listeners = new Set<() => void>();
let cached: StashedPrompt[] | undefined;

function read(): StashedPrompt[] {
  if (cached) return cached;
  if (typeof window === "undefined") return [];
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) {
      cached = [];
      return cached;
    }
    const parsed = JSON.parse(raw);
    cached = Array.isArray(parsed)
      ? parsed.filter((x): x is StashedPrompt => typeof x?.id === "string" && typeof x?.text === "string" && typeof x?.createdAt === "number")
      : [];
    return cached;
  } catch {
    cached = [];
    return cached;
  }
}

function write(next: StashedPrompt[]) {
  cached = next.slice(0, MAX_STASH);
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(cached));
  } catch {
    // Ignore quota errors.
  }
  for (const l of listeners) l();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function stashPrompt(text: string): StashedPrompt | undefined {
  const trimmed = text.trim();
  if (!trimmed) return undefined;
  const entry: StashedPrompt = {
    id: `stash-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    text: trimmed,
    createdAt: Date.now(),
  };
  write([entry, ...read()]);
  return entry;
}

export function removeStashedPrompt(id: string) {
  write(read().filter((x) => x.id !== id));
}

export function clearStashedPrompts() {
  write([]);
}

export function usePromptStash(): StashedPrompt[] {
  return useSyncExternalStore(subscribe, read, () => []);
}

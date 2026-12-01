// The layers over the page that Esc closes, one per press: the topmost by
// level, the newest of a level first (after Paseo's OverlayLayerProvider).
// Base UI's dialogs, sheets, menus, selects and popovers close on Esc
// themselves and stop it on the document before it gets here, so they sit
// above every layer registered here; a field that handles Esc itself marks
// it handled (preventDefault), and a terminal keeps its Esc.

import { useEffect, useRef } from "react";

import { isComposing } from "~/lib/utils";

/** The registered levels, from the bottom up. */
export const LEVELS = {
  /** A running turn: Esc stops it. */
  composer: 10,
  /** A tool approval waiting over the composer: Esc denies it. */
  approval: 20,
  /** A pane floating over the chat, or maximized over it. */
  pane: 30,
  /** A bar over the conversation, such as its search. */
  bar: 40,
} as const;
export type OverlayLevel = keyof typeof LEVELS;

export interface OverlayLayer {
  level: OverlayLevel;
  /** What Esc does to the layer. */
  close: () => void;
  /** Whether the layer takes Esc now; one that does not lets it through to the next below. */
  active?: () => boolean;
}

interface Entry {
  layer: OverlayLayer;
  seq: number;
}

const entries: Entry[] = [];
let seq = 0;

/** Adds a layer until the returned function is called. */
export function pushOverlay(layer: OverlayLayer): () => void {
  const entry = { layer, seq: ++seq };
  if (entries.length === 0) window.addEventListener("keydown", onOverlayKeydown);
  entries.push(entry);
  return () => {
    entries.splice(entries.indexOf(entry), 1);
    if (entries.length === 0) window.removeEventListener("keydown", onOverlayKeydown);
  };
}

/** The layer the next Esc goes to, if any. */
export function topOverlay(): OverlayLayer | undefined {
  let top: Entry | undefined;
  for (const e of entries) {
    if (e.layer.active && !e.layer.active()) continue;
    const above = !top || LEVELS[e.layer.level] > LEVELS[top.layer.level] || (e.layer.level === top.layer.level && e.seq > top.seq);
    if (above) top = e;
  }
  return top?.layer;
}

/** Whether layer is the one the next Esc goes to: no popup over it, and no registered layer above it. */
export function isTopOverlay(layer: OverlayLevel): boolean {
  return !popupOpen() && topOverlay()?.level === layer;
}

// Tooltips are popups too but take no keys.
const POPUP = '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"], [data-slot="popover-popup"]';

/** Whether a Base UI popup (dialog, sheet, menu, select, popover) is open over the page. */
export function popupOpen(): boolean {
  return document.querySelector(POPUP) !== null;
}

export function onOverlayKeydown(e: KeyboardEvent) {
  if (e.key !== "Escape" || e.defaultPrevented || isComposing(e)) return;
  if (document.activeElement?.closest("[data-terminal]")) return;
  const top = topOverlay();
  if (!top) return;
  e.preventDefault();
  top.close();
}

/** Keeps a layer while open; close and active are read when Esc comes, so they may change every render. */
export function useOverlay(level: OverlayLevel, open: boolean, close: () => void, active?: () => boolean) {
  const latest = useRef({ close, active });
  useEffect(() => {
    latest.current = { close, active };
  });
  useEffect(() => {
    if (!open) return;
    return pushOverlay({
      level,
      close: () => latest.current.close(),
      active: () => latest.current.active?.() ?? true,
    });
  }, [level, open]);
}

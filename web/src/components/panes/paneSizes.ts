// The pane area's sizes: whether the columns dock beside the chat and how
// wide they are, kept pure so the drags can be tested without a layout.

import type { PaneColumn } from "~/state/panes";

export const COLUMN_MIN = 320;
export const CHAT_MIN = 360;
/** The least room for the chat and the panes in which the panes dock beside the chat rather than float over it. */
export const DOCK_MIN = 900;
/** The chat's target width in IDE mode (380-420 px); the panes take the remaining room. */
export const IDE_CHAT_WIDTH = 400;
/** The share of the room a column takes until it is resized. */
const COLUMN_SHARE = 0.45;

const sum = (xs: number[]) => xs.reduce((a, b) => a + b, 0);

/** Whether columns columns dock beside the chat in main px: from DOCK_MIN on, when each gets COLUMN_MIN and the chat CHAT_MIN. */
export function docks(columns: number, main: number): boolean {
  return main >= DOCK_MIN && columnRoom(columns, main) >= columns * COLUMN_MIN;
}

/** The room the columns may take of main px: all but the chat's CHAT_MIN and a 1px line per column. */
export function columnRoom(columns: number, main: number): number {
  return main - CHAT_MIN - columns;
}

/**
 * The columns' widths: as set or derived from main (leaving IDE_CHAT_WIDTH in
 * IDE mode, else COLUMN_SHARE of main) split evenly, at least COLUMN_MIN each,
 * narrowed from the left to leave the chat CHAT_MIN.
 */
export function columnWidths(columns: PaneColumn[], main: number, ide = false): number[] {
  const room = columnRoom(columns.length, main);
  const fallback = ide ? main - IDE_CHAT_WIDTH - columns.length : main * COLUMN_SHARE;
  const wanted = columns.map((c) => Math.max(COLUMN_MIN, c.width || Math.round(fallback / columns.length)));
  let over = sum(wanted) - room;
  return wanted.map((w) => {
    const cut = Math.max(0, Math.min(over, w - COLUMN_MIN));
    over -= cut;
    return w - cut;
  });
}

/**
 * The widths after dragging the line on column i's left by delta px (left is
 * negative, widening it). Widening takes the chat's spare room first, then
 * narrows the columns to its left, nearest first, none under COLUMN_MIN;
 * narrowing stops at COLUMN_MIN and gives the room to the chat.
 */
export function dragColumn(widths: number[], i: number, delta: number, room: number): number[] {
  const next = [...widths];
  if (delta >= 0) {
    next[i] = Math.min(widths[i]!, Math.max(COLUMN_MIN, widths[i]! - delta));
    return next;
  }
  let want = -delta;
  let gained = Math.min(want, Math.max(0, room - sum(widths)));
  want -= gained;
  for (let j = i - 1; j >= 0 && want > 0; j--) {
    const cut = Math.min(want, Math.max(0, next[j]! - COLUMN_MIN));
    next[j] = next[j]! - cut;
    want -= cut;
    gained += cut;
  }
  next[i] = widths[i]! + gained;
  return next;
}

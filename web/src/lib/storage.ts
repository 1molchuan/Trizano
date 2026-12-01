// Numbers the UI remembers across reloads, such as panel widths.

import { parseNumber, readText, writeText } from "./safeStorage";

export function readNumber(key: string): number | null {
  return parseNumber(readText(key)) ?? null;
}

export function writeNumber(key: string, value: number) {
  writeText(key, String(value));
}

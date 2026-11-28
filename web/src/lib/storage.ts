// Numbers the UI remembers across reloads, such as panel widths.

export function readNumber(key: string): number | null {
  const raw = window.localStorage.getItem(key);
  if (raw === null) return null;
  const value = Number(raw);
  return Number.isFinite(value) ? value : null;
}

export function writeNumber(key: string, value: number) {
  window.localStorage.setItem(key, String(value));
}

// How numbers, durations and times read across the app.

import { getSetting } from "./settings";

/** 8948 → "8,948"; from 10,000 on in 万 with one decimal: "22.5万", "80万". */
export function formatTokens(n: number | bigint): string {
  const v = Number(n);
  return v < 10_000 ? v.toLocaleString("en-US") : `${+(v / 10_000).toFixed(1)}万`;
}

/** A share in 0..1 as "28.1%". */
export function formatPercent(share: number): string {
  return `${(share * 100).toFixed(1)}%`;
}

/** "12 秒", "1 分 05 秒", "1 小时 02 分". */
export function formatElapsed(totalSeconds: number): string {
  const s = Math.floor(totalSeconds);
  const m = Math.floor(s / 60);
  const h = Math.floor(m / 60);
  if (h > 0) return `${h} 小时 ${pad(m % 60)} 分`;
  if (m > 0) return `${m} 分 ${pad(s % 60)} 秒`;
  return `${s} 秒`;
}

/** Compact live timer: "42s", "1m 05s", "2m 14s", "1h 02m". */
export function formatLiveDuration(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const m = Math.floor(s / 60);
  const h = Math.floor(m / 60);
  if (h > 0) return `${h}h ${pad(m % 60)}m`;
  if (m > 0) return `${m}m ${pad(s % 60)}s`;
  return `${s}s`;
}

const pad = (n: number) => String(n).padStart(2, "0");

/** The time of day as the device settings say, "11月28日 …" before it when not today. */
export function formatClock(date: Date, now = new Date()): string {
  const time = clockOf(date);
  return date.toDateString() === now.toDateString() ? time : `${date.getMonth() + 1}月${date.getDate()}日 ${time}`;
}

/** Relative time for reply footers: "刚刚", "3 分钟前", "2 小时前", "4 天前", then date. */
export function formatRelativeTime(date: Date, now = new Date()): string {
  const diffSec = Math.floor((now.getTime() - date.getTime()) / 1000);
  if (diffSec < 60) return "刚刚";
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return `${mins} 分钟前`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days} 天前`;
  const year = date.getFullYear() === now.getFullYear() ? "" : `${date.getFullYear()}年`;
  return `${year}${date.getMonth() + 1}月${date.getDate()}日`;
}

function clockOf(date: Date): string {
  switch (getSetting("timeFormat")) {
    case "system":
      return date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
    case "12h":
      return date.toLocaleTimeString("zh-CN", { hour: "numeric", minute: "2-digit", hour12: true });
    case "24h":
      return `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }
}

const UNITS = ["B", "KB", "MB", "GB", "TB"];

/** 512 → "512 B", 1536 → "1.5 KB". */
export function formatBytes(n: number | bigint): string {
  let v = Number(n);
  let unit = 0;
  while (v >= 1024 && unit < UNITS.length - 1) {
    v /= 1024;
    unit++;
  }
  return `${unit === 0 ? v : +v.toFixed(1)} ${UNITS[unit]}`;
}

// Word-level diff for paired deletion/addition lines, overlaid on Shiki tokens
// so changed spans keep their syntax foreground colors over a deeper tint.

import { splitRows, type DiffHunk, type DiffLine } from "~/lib/diff";
import { escapeHtml, type HighlightToken } from "~/lib/highlight";

export interface CharRange {
  start: number;
  end: number;
}

export interface DiffSpan {
  text: string;
  style: string;
  changed: boolean;
}

interface WordToken {
  text: string;
  start: number;
  end: number;
  ws: boolean;
}

/** Identifiers, numbers, whitespace runs, or single punctuation/CJK code points. */
const TOKEN_RE = /[A-Za-z_$][A-Za-z0-9_$]*|\d+|\s+|./gu;
const WS_RE = /^\s+$/;
/** Minimum shared non-whitespace character ratio (Dice coefficient) to mark word diffs. */
const MIN_SIMILARITY = 0.4;
/** Cap on the middle DP matrix size so huge diverging lines stay fast. */
const MAX_DP_CELLS = 20_000;

function tokenize(text: string): WordToken[] {
  const out: WordToken[] = [];
  for (const m of text.matchAll(TOKEN_RE)) {
    const tok = m[0];
    out.push({ text: tok, start: m.index, end: m.index + tok.length, ws: WS_RE.test(tok) });
  }
  return out;
}

function unmatchedRanges(tokens: readonly WordToken[], match: Uint8Array): CharRange[] {
  const ranges: CharRange[] = [];
  for (let i = 0; i < tokens.length; i++) {
    if (match[i]) continue;
    const { start, end } = tokens[i]!;
    const prev = ranges.at(-1);
    if (prev && prev.end === start) prev.end = end;
    else ranges.push({ start, end });
  }
  return ranges;
}

/** Word-level changed character ranges for a paired old/new line; empty when the pair is too dissimilar. */
export function diffLineWords(oldText: string, newText: string): { old: CharRange[]; new: CharRange[] } {
  if (oldText === newText) return { old: [], new: [] };
  const a = tokenize(oldText);
  const b = tokenize(newText);

  let pre = 0;
  const minLen = Math.min(a.length, b.length);
  while (pre < minLen && a[pre]!.text === b[pre]!.text) pre++;
  let suf = 0;
  while (suf < minLen - pre && a[a.length - 1 - suf]!.text === b[b.length - 1 - suf]!.text) suf++;

  const aMid = a.length - pre - suf;
  const bMid = b.length - pre - suf;
  if (aMid * bMid > MAX_DP_CELLS) return { old: [], new: [] };

  const aMatch = new Uint8Array(a.length);
  const bMatch = new Uint8Array(b.length);
  for (let i = 0; i < pre; i++) aMatch[i] = bMatch[i] = 1;
  for (let i = 0; i < suf; i++) aMatch[a.length - 1 - i] = bMatch[b.length - 1 - i] = 1;

  if (aMid > 0 && bMid > 0) {
    const cols = bMid + 1;
    const dp = new Int32Array((aMid + 1) * cols);
    for (let i = aMid - 1; i >= 0; i--) {
      const row = i * cols;
      const next = row + cols;
      const at = a[pre + i]!.text;
      for (let j = bMid - 1; j >= 0; j--) {
        dp[row + j] = at === b[pre + j]!.text ? dp[next + j + 1]! + 1 : Math.max(dp[next + j]!, dp[row + j + 1]!);
      }
    }
    let i = 0;
    let j = 0;
    while (i < aMid && j < bMid) {
      if (a[pre + i]!.text === b[pre + j]!.text) {
        aMatch[pre + i] = 1;
        bMatch[pre + j] = 1;
        i++;
        j++;
      } else if (dp[(i + 1) * cols + j]! >= dp[i * cols + j + 1]!) {
        i++;
      } else {
        j++;
      }
    }
  }

  let matched = 0;
  let totalA = 0;
  let totalB = 0;
  for (let i = 0; i < a.length; i++) {
    if (a[i]!.ws) continue;
    const len = a[i]!.text.length;
    totalA += len;
    if (aMatch[i]) matched += len;
  }
  for (let j = 0; j < b.length; j++) {
    if (!b[j]!.ws) totalB += b[j]!.text.length;
  }
  const total = totalA + totalB;
  if (total === 0 || (2 * matched) / total < MIN_SIMILARITY) return { old: [], new: [] };

  return { old: unmatchedRanges(a, aMatch), new: unmatchedRanges(b, bMatch) };
}

/** Word-diff ranges per line for every paired deletion/addition run across hunks. */
export function hunkWordDiffs(hunks: readonly DiffHunk[]): Map<DiffLine, CharRange[]> {
  const map = new Map<DiffLine, CharRange[]>();
  for (const hunk of hunks) {
    for (const { left, right } of splitRows(hunk)) {
      if (left?.kind !== "del" || right?.kind !== "add") continue;
      const diff = diffLineWords(left.text, right.text);
      if (diff.old.length > 0) map.set(left, diff.old);
      if (diff.new.length > 0) map.set(right, diff.new);
    }
  }
  return map;
}

/** Splits syntax tokens along changed character ranges while keeping each token's foreground style. */
export function overlayRanges(tokens: readonly HighlightToken[], ranges: readonly CharRange[]): DiffSpan[] {
  if (ranges.length === 0) return tokens.map((t) => ({ ...t, changed: false }));
  const out: DiffSpan[] = [];
  let pos = 0;
  let r = 0;
  for (const token of tokens) {
    let off = 0;
    const tokEnd = pos + token.text.length;
    while (off < token.text.length) {
      const abs = pos + off;
      while (r < ranges.length && ranges[r]!.end <= abs) r++;
      const cur = ranges[r];
      if (!cur || cur.start >= tokEnd) {
        out.push({ text: token.text.slice(off), style: token.style, changed: false });
        break;
      }
      if (abs < cur.start) {
        const cut = cur.start - pos;
        out.push({ text: token.text.slice(off, cut), style: token.style, changed: false });
        off = cut;
      } else {
        const cut = Math.min(cur.end, tokEnd) - pos;
        out.push({ text: token.text.slice(off, cut), style: token.style, changed: true });
        off = cut;
      }
    }
    pos = tokEnd;
  }
  return out;
}

/** Renders overlaid diff spans to HTML with <mark> on changed ranges so Shiki foreground colors stay intact. */
export function renderDiffSpans(spans: readonly DiffSpan[], kind: "add" | "del"): string {
  const cls = kind === "add" ? "diff-word-add" : "diff-word-del";
  return spans
    .map((s) => {
      const text = escapeHtml(s.text);
      if (s.changed) return s.style ? `<mark class="${cls}" style="${s.style}">${text}</mark>` : `<mark class="${cls}">${text}</mark>`;
      return s.style ? `<span style="${s.style}">${text}</span>` : text;
    })
    .join("");
}

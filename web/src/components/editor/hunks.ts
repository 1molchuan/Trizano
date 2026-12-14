import { diffTextLines, type DiffLine } from "~/lib/diff";

export interface HunkChange {
  readonly originalStartLineNumber: number;
  readonly originalEndLineNumber: number;
  readonly modifiedStartLineNumber: number;
  readonly modifiedEndLineNumber: number;
}

export interface ReviewBlock extends HunkChange {
  /** Half-open interval in the displayed inline rows, including deleted lines. */
  start: number;
  end: number;
  line: number;
  context: string;
}

/** Only consecutive changed rows form a decision, regardless of context folding. */
export function reviewDiff(baseText: string, text: string) {
  const rows = diffTextLines(baseText, text);
  const blocks: ReviewBlock[] = [];
  let original = 0;
  let modified = 0;
  let i = 0;
  while (i < rows.length) {
    if (rows[i]!.kind === "ctx") {
      original++;
      modified++;
      i++;
      continue;
    }
    const start = i;
    const oldStart = original;
    const newStart = modified;
    while (i < rows.length && rows[i]!.kind !== "ctx") {
      if (rows[i]!.kind === "del") original++;
      else modified++;
      i++;
    }
    // Text patches below use split("\n"). Include its final empty element
    // when a change reaches EOF, including transitions to/from an empty file.
    const oldEnd = original + Number(i === rows.length && (baseText === "" || baseText.endsWith("\n")));
    const newEnd = modified + Number(i === rows.length && (text === "" || text.endsWith("\n")));
    blocks.push({
      start,
      end: i,
      originalStartLineNumber: oldStart + Number(oldEnd > oldStart),
      originalEndLineNumber: oldEnd > oldStart ? oldEnd : 0,
      modifiedStartLineNumber: newStart + Number(newEnd > newStart),
      modifiedEndLineNumber: newEnd > newStart ? newEnd : 0,
      line: Math.max(1, Math.min(newStart + 1, i === rows.length ? modified : Infinity)),
      context: [rows[start - 1], rows[start], rows[i - 1], rows[i]].map((row) => row?.text.slice(0, 120)).join("\n"),
    });
  }
  return { rows, blocks };
}

export type BlockAnchor = Pick<ReviewBlock, "line" | "context">;

export function locateBlock(blocks: ReviewBlock[], anchor?: BlockAnchor): number {
  if (!anchor || !blocks.length) return 0;
  let closest = -1;
  for (const [index, block] of blocks.entries()) {
    if (block.context !== anchor.context) continue;
    if (closest < 0 || Math.abs(block.line - anchor.line) < Math.abs(blocks[closest]!.line - anchor.line)) closest = index;
  }
  if (closest !== -1) return closest;
  return Math.max(0, blocks.findIndex((b) => b.line >= anchor.line));
}

export function quoteBlock(rows: DiffLine[], block: ReviewBlock): string {
  return rows.slice(block.start, block.end).map((row) => (row.kind === "del" ? "- " : "+ ") + row.text).join("\n");
}

function applyLinePatch(
  targetText: string,
  targetStart: number,
  targetEnd: number,
  sourceText: string,
  sourceStart: number,
  sourceEnd: number,
): string {
  const target = targetText.split("\n");
  const start = targetEnd === 0 ? targetStart : targetStart - 1;
  const replacement = sourceEnd === 0 ? [] : sourceText.split("\n").slice(sourceStart - 1, sourceEnd);
  return target.slice(0, start).concat(replacement, target.slice(targetEnd || start)).join("\n");
}

/** Returns the updated baseline text after accepting one hunk from modifiedText. */
export function acceptHunk(originalText: string, modifiedText: string, change: HunkChange): string {
  return applyLinePatch(
    originalText,
    change.originalStartLineNumber,
    change.originalEndLineNumber,
    modifiedText,
    change.modifiedStartLineNumber,
    change.modifiedEndLineNumber,
  );
}

/** Returns the updated modified text after rejecting one hunk back to originalText. */
export function rejectHunk(originalText: string, modifiedText: string, change: HunkChange): string {
  return applyLinePatch(
    modifiedText,
    change.modifiedStartLineNumber,
    change.modifiedEndLineNumber,
    originalText,
    change.originalStartLineNumber,
    change.originalEndLineNumber,
  );
}

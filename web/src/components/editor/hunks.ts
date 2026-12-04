// Pure text transformations and Monaco edit builders for accepting or rejecting
// individual diff hunks (docs/ide.md §5.5).

export type EditorMode = "normal" | "review" | "review-new" | "disk-diff";

/** Chooses which editor widget shows a file: disk-conflict diff, inline review diff, new-file green review, or plain editor. */
export function resolveEditorMode(opts: {
  viewingDiskDiff: boolean;
  hasDiskText: boolean;
  reviewing: boolean;
  hasBaseModel: boolean;
  baseExists: boolean;
}): EditorMode {
  if (opts.viewingDiskDiff && opts.hasDiskText) return "disk-diff";
  if (!opts.reviewing || !opts.hasBaseModel) return "normal";
  return opts.baseExists ? "review" : "review-new";
}

export interface HunkChange {
  readonly originalStartLineNumber: number;
  readonly originalEndLineNumber: number;
  readonly modifiedStartLineNumber: number;
  readonly modifiedEndLineNumber: number;
}

export interface LineEditRange {
  startLineNumber: number;
  startColumn: number;
  endLineNumber: number;
  endColumn: number;
  text: string;
}

export interface LineModelLike {
  getEOL(): string;
  getLineCount(): number;
  getLineMaxColumn(lineNumber: number): number;
  getValueInRange(range: {
    startLineNumber: number;
    startColumn: number;
    endLineNumber: number;
    endColumn: number;
  }): string;
}

function detectEol(text: string): string {
  return text.includes("\r\n") ? "\r\n" : "\n";
}

function applyLinePatch(
  targetText: string,
  targetStart: number,
  targetEnd: number,
  sourceText: string,
  sourceStart: number,
  sourceEnd: number,
): string {
  const targetEol = detectEol(targetText);
  const sourceEol = detectEol(sourceText);
  const targetLines = targetText.split(targetEol);
  const sourceLines = sourceText.split(sourceEol);
  const replacement = sourceEnd === 0 ? [] : sourceLines.slice(sourceStart - 1, sourceEnd);

  if (targetEnd === 0) {
    targetLines.splice(targetStart, 0, ...replacement);
  } else {
    targetLines.splice(targetStart - 1, targetEnd - targetStart + 1, ...replacement);
  }
  return targetLines.join(targetEol);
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

/** Reads lines start..end from a model; end === 0 means an empty range. */
export function readLinesText(model: LineModelLike, start: number, end: number): string | null {
  if (end === 0) return null;
  return model.getValueInRange({
    startLineNumber: start,
    startColumn: 1,
    endLineNumber: end,
    endColumn: model.getLineMaxColumn(end),
  });
}

/** Builds a Monaco edit that replaces lines start..end with text (null deletes them). */
export function replaceLinesEdit(
  model: LineModelLike,
  start: number,
  end: number,
  text: string | null,
): LineEditRange {
  const eol = model.getEOL();
  if (end === 0) {
    if (start === 0) {
      return { startLineNumber: 1, startColumn: 1, endLineNumber: 1, endColumn: 1, text: text! + eol };
    }
    const col = model.getLineMaxColumn(start);
    return { startLineNumber: start, startColumn: col, endLineNumber: start, endColumn: col, text: eol + text! };
  }
  if (text !== null) {
    return {
      startLineNumber: start,
      startColumn: 1,
      endLineNumber: end,
      endColumn: model.getLineMaxColumn(end),
      text,
    };
  }
  if (end < model.getLineCount()) {
    return { startLineNumber: start, startColumn: 1, endLineNumber: end + 1, endColumn: 1, text: "" };
  }
  if (start > 1) {
    return {
      startLineNumber: start - 1,
      startColumn: model.getLineMaxColumn(start - 1),
      endLineNumber: end,
      endColumn: model.getLineMaxColumn(end),
      text: "",
    };
  }
  return {
    startLineNumber: 1,
    startColumn: 1,
    endLineNumber: end,
    endColumn: model.getLineMaxColumn(end),
    text: "",
  };
}

// Pure byte-chunk slicing for LargeTextView: aligns a contiguous window of
// Range-fetched byte chunks to newline boundaries, decodes UTF-8 across chunk
// splits with a streaming TextDecoder, and normalizes CRLF line endings.

/** 256 KiB per Range fetch: fast over remote links while covering several screens of lines. */
export const CHUNK_BYTES = 256 * 1024;
/** Keep at most 4 chunks (~1 MiB) in memory, matching ReadFile's cap with room for sliding overlap. */
export const MAX_CHUNKS = 4;

export interface ByteChunk {
  /** Byte offset in the file where `bytes` begins. */
  offset: number;
  bytes: Uint8Array;
}

export interface SlicedWindow {
  lines: string[];
  /** File byte offset where `lines[0]` begins. */
  startOffset: number;
  /** File byte offset right after the last decoded line (including its terminator if any). */
  endOffset: number;
  /** True when `startOffset` is byte 0 or immediately follows a `\n` byte. */
  alignedStart: boolean;
}

/** Finds the first 0x0A byte offset at or after `from`, or -1 if absent. */
function findFirstLF(chunks: readonly ByteChunk[], from: number): number {
  for (const chunk of chunks) {
    const end = chunk.offset + chunk.bytes.byteLength;
    if (end <= from) continue;
    const start = Math.max(0, from - chunk.offset);
    const idx = chunk.bytes.indexOf(0x0a, start);
    if (idx !== -1) return chunk.offset + idx;
  }
  return -1;
}

/** Finds the last 0x0A byte offset in `[from, to)`, or -1 if absent. */
function findLastLF(chunks: readonly ByteChunk[], from: number, to: number): number {
  for (let c = chunks.length - 1; c >= 0; c--) {
    const chunk = chunks[c]!;
    if (chunk.offset >= to) continue;
    const end = chunk.offset + chunk.bytes.byteLength;
    if (end <= from) break;
    const lo = Math.max(0, from - chunk.offset);
    const hi = Math.min(chunk.bytes.byteLength, to - chunk.offset);
    for (let i = hi - 1; i >= lo; i--) {
      if (chunk.bytes[i] === 0x0a) return chunk.offset + i;
    }
  }
  return -1;
}

/** Reads the single byte at file offset `at` from contiguous `chunks`. */
function byteAt(chunks: readonly ByteChunk[], at: number): number {
  for (const chunk of chunks) {
    const rel = at - chunk.offset;
    if (rel >= 0 && rel < chunk.bytes.byteLength) return chunk.bytes[rel]!;
  }
  return -1;
}

/** Skips up to 3 leading UTF-8 continuation bytes (10xxxxxx) when landing mid-character with no LF. */
function skipUtf8Continuation(chunks: readonly ByteChunk[], from: number, limit: number): number {
  let pos = from;
  const max = Math.min(limit, from + 3);
  while (pos < max && (byteAt(chunks, pos) & 0xc0) === 0x80) pos++;
  return pos;
}

/**
 * Slices a contiguous window of raw byte chunks into complete lines:
 * - Drops leading partial lines when `atStart` is false and trailing partial lines when `atEnd` is false.
 * - Joins lines and multi-byte UTF-8 characters split across adjacent chunk boundaries.
 * - Strips `\r` from CRLF endings without splitting on lone `\r`.
 */
export function sliceChunksToLines(
  chunks: readonly ByteChunk[],
  opts: { atStart: boolean; atEnd: boolean },
): SlicedWindow {
  if (chunks.length === 0) {
    return { lines: [], startOffset: 0, endOffset: 0, alignedStart: opts.atStart };
  }
  const winStart = chunks[0]!.offset;
  const last = chunks[chunks.length - 1]!;
  const winEnd = last.offset + last.bytes.byteLength;
  if (winEnd === winStart) {
    return { lines: [], startOffset: winStart, endOffset: winStart, alignedStart: opts.atStart };
  }

  let sliceStart = winStart;
  let alignedStart = true;
  if (!opts.atStart) {
    const firstLF = findFirstLF(chunks, winStart);
    if (firstLF !== -1) {
      sliceStart = firstLF + 1;
    } else {
      sliceStart = skipUtf8Continuation(chunks, winStart, winEnd);
      alignedStart = false;
    }
  }

  let sliceEnd = winEnd;
  let endedOnLF = false;
  if (!opts.atEnd) {
    const lastLF = findLastLF(chunks, sliceStart, winEnd);
    if (lastLF !== -1) {
      sliceEnd = lastLF + 1;
      endedOnLF = true;
    } else if (sliceStart === winEnd) {
      return { lines: [], startOffset: sliceStart, endOffset: sliceStart, alignedStart };
    }
  }

  const decoder = new TextDecoder("utf-8");
  let text = "";
  for (const chunk of chunks) {
    const chunkEnd = chunk.offset + chunk.bytes.byteLength;
    if (chunkEnd <= sliceStart || chunk.offset >= sliceEnd) continue;
    const lo = Math.max(0, sliceStart - chunk.offset);
    const hi = Math.min(chunk.bytes.byteLength, sliceEnd - chunk.offset);
    const view = lo === 0 && hi === chunk.bytes.byteLength ? chunk.bytes : chunk.bytes.subarray(lo, hi);
    text += decoder.decode(view, { stream: true });
  }
  // Flush remaining bytes at EOF or a newline boundary; hold back incomplete trailing UTF-8 mid-line.
  if (opts.atEnd || endedOnLF) {
    text += decoder.decode();
  }

  if (text.length === 0) {
    return { lines: [], startOffset: sliceStart, endOffset: sliceEnd, alignedStart };
  }
  // A trailing LF terminates the last line rather than starting an empty one.
  const body = text.endsWith("\n") ? text.slice(0, -1) : text;
  const lines = body.split("\n");
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]!;
    if (line.endsWith("\r")) lines[i] = line.slice(0, -1);
  }
  return { lines, startOffset: sliceStart, endOffset: sliceEnd, alignedStart };
}

/** Counts newline bytes (`0x0A`) in `[fromOffset, toOffset)` within `chunks`, used to keep scroll and line numbers exact across evictions. */
export function countNewlinesBetween(chunks: readonly ByteChunk[], fromOffset: number, toOffset: number): number {
  if (toOffset <= fromOffset) return 0;
  let count = 0;
  for (const chunk of chunks) {
    const chunkEnd = chunk.offset + chunk.bytes.byteLength;
    if (chunkEnd <= fromOffset) continue;
    if (chunk.offset >= toOffset) break;
    const lo = Math.max(0, fromOffset - chunk.offset);
    const hi = Math.min(chunk.bytes.byteLength, toOffset - chunk.offset);
    for (let i = lo; i < hi; i++) {
      if (chunk.bytes[i] === 0x0a) count++;
    }
  }
  return count;
}

import { describe, expect, it } from "vitest";

import { sliceChunksToLines, type ByteChunk } from "./largeText";

const enc = new TextEncoder();

function splitAt(bytes: Uint8Array, cuts: number[], baseOffset = 0): ByteChunk[] {
  const chunks: ByteChunk[] = [];
  let prev = 0;
  for (const cut of [...cuts, bytes.byteLength]) {
    chunks.push({ offset: baseOffset + prev, bytes: bytes.subarray(prev, cut) });
    prev = cut;
  }
  return chunks;
}

describe("sliceChunksToLines", () => {
  it("joins lines split across chunk boundaries and trims unaligned outer edges", () => {
    const full = enc.encode("alpha\nbeta-gamma\ndelta\nepsilon\n");
    // Cut right inside "beta-gamma" and inside "epsilon".
    const chunks = splitAt(full, [11, 25]);

    // Full file window: every line joined cleanly.
    expect(sliceChunksToLines(chunks, { atStart: true, atEnd: true }).lines).toEqual([
      "alpha",
      "beta-gamma",
      "delta",
      "epsilon",
    ]);

    // Middle window (neither start nor end of file): drops leading "alpha" and trailing partial "eps".
    const mid = sliceChunksToLines(splitAt(full.subarray(0, 26), [11], 100), { atStart: false, atEnd: false });
    expect(mid.lines).toEqual(["beta-gamma", "delta"]);
    expect(mid.alignedStart).toBe(true);

    // When the next chunk arrives, the previously dropped trailing partial line joins cleanly.
    const raw = enc.encode("head-frag\nline1\npartA");
    const next = enc.encode("partB\nline3\ntail-frag");
    const joined = sliceChunksToLines(
      [
        { offset: 50, bytes: raw },
        { offset: 50 + raw.byteLength, bytes: next },
      ],
      { atStart: false, atEnd: false },
    );
    expect(joined.lines).toEqual(["line1", "partApartB", "line3"]);
  });

  it("decodes multi-byte UTF-8 characters split across chunk boundaries", () => {
    // 3-byte CJK ("中文测试") and 4-byte emoji ("🚀🎉").
    const text = "prefix-中文测试\nemoji-🚀🎉-end\n";
    const bytes = enc.encode(text);

    // Try every 1-byte and 2-byte split inside the multi-byte sequences.
    for (let cut = 1; cut < bytes.byteLength; cut++) {
      const chunks = splitAt(bytes, [cut]);
      expect(sliceChunksToLines(chunks, { atStart: true, atEnd: true }).lines).toEqual([
        "prefix-中文测试",
        "emoji-🚀🎉-end",
      ]);
    }

    // Split a single 4-byte emoji across 3 consecutive chunks (1 + 2 + 1 bytes).
    const emojiStart = bytes.indexOf(0xf0);
    const threeWay = splitAt(bytes, [emojiStart + 1, emojiStart + 3]);
    expect(sliceChunksToLines(threeWay, { atStart: true, atEnd: true }).lines).toEqual([
      "prefix-中文测试",
      "emoji-🚀🎉-end",
    ]);
  });

  it("normalizes CRLF line endings including CRLF split across chunks", () => {
    const crlf = enc.encode("first\r\nsecond\r\n\r\nfourth\r\n");
    // Cut right between '\r' and '\n' of the first line, and between '\r' and '\n' of the empty line.
    const chunks = splitAt(crlf, [6, 16]);
    expect(sliceChunksToLines(chunks, { atStart: true, atEnd: true }).lines).toEqual([
      "first",
      "second",
      "",
      "fourth",
    ]);

    // CRLF at EOF without trailing newline.
    const noFinalNl = enc.encode("a\r\nb");
    expect(sliceChunksToLines(splitAt(noFinalNl, [2]), { atStart: true, atEnd: true }).lines).toEqual(["a", "b"]);

    // Mid-file window ending right after '\r' holds back that incomplete line until the next chunk arrives.
    const part1 = enc.encode("one\r\ntwo\r");
    const part2 = enc.encode("\nthree\r\n");
    expect(sliceChunksToLines([{ offset: 0, bytes: part1 }], { atStart: true, atEnd: false }).lines).toEqual(["one"]);
    expect(
      sliceChunksToLines(
        [
          { offset: 0, bytes: part1 },
          { offset: part1.byteLength, bytes: part2 },
        ],
        { atStart: true, atEnd: true },
      ).lines,
    ).toEqual(["one", "two", "three"]);
  });
});

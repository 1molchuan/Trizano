import { describe, expect, it } from "vitest";

import { acceptHunk, rejectHunk, reviewDiff, type HunkChange } from "./hunks";

describe("acceptHunk and rejectHunk", () => {
  it("handles a modification hunk in the middle", () => {
    const original = "a\nb\nc\nd";
    const modified = "a\nB1\nB2\nd";
    const change: HunkChange = {
      originalStartLineNumber: 2,
      originalEndLineNumber: 3,
      modifiedStartLineNumber: 2,
      modifiedEndLineNumber: 3,
    };

    expect(acceptHunk(original, modified, change)).toBe("a\nB1\nB2\nd");
    expect(rejectHunk(original, modified, change)).toBe("a\nb\nc\nd");
  });

  it("handles a pure insertion hunk", () => {
    const original = "a\nc";
    const modified = "a\nb1\nb2\nc";
    const change: HunkChange = {
      originalStartLineNumber: 1,
      originalEndLineNumber: 0,
      modifiedStartLineNumber: 2,
      modifiedEndLineNumber: 3,
    };

    expect(acceptHunk(original, modified, change)).toBe("a\nb1\nb2\nc");
    expect(rejectHunk(original, modified, change)).toBe("a\nc");
  });

  it("handles a pure deletion hunk", () => {
    const original = "a\nb1\nb2\nc";
    const modified = "a\nc";
    const change: HunkChange = {
      originalStartLineNumber: 2,
      originalEndLineNumber: 3,
      modifiedStartLineNumber: 1,
      modifiedEndLineNumber: 0,
    };

    expect(acceptHunk(original, modified, change)).toBe("a\nc");
    expect(rejectHunk(original, modified, change)).toBe("a\nb1\nb2\nc");
  });

  it("handles hunks at the start of a file (insertion, deletion, modification)", () => {
    // Pure insertion before line 1
    const insertStart: HunkChange = {
      originalStartLineNumber: 0,
      originalEndLineNumber: 0,
      modifiedStartLineNumber: 1,
      modifiedEndLineNumber: 1,
    };
    expect(acceptHunk("b\nc", "a\nb\nc", insertStart)).toBe("a\nb\nc");
    expect(rejectHunk("b\nc", "a\nb\nc", insertStart)).toBe("b\nc");

    // Pure deletion of line 1
    const deleteStart: HunkChange = {
      originalStartLineNumber: 1,
      originalEndLineNumber: 1,
      modifiedStartLineNumber: 0,
      modifiedEndLineNumber: 0,
    };
    expect(acceptHunk("a\nb\nc", "b\nc", deleteStart)).toBe("b\nc");
    expect(rejectHunk("a\nb\nc", "b\nc", deleteStart)).toBe("a\nb\nc");

    // Modification of line 1
    const modifyStart: HunkChange = {
      originalStartLineNumber: 1,
      originalEndLineNumber: 1,
      modifiedStartLineNumber: 1,
      modifiedEndLineNumber: 1,
    };
    expect(acceptHunk("a\nb", "A\nb", modifyStart)).toBe("A\nb");
    expect(rejectHunk("a\nb", "A\nb", modifyStart)).toBe("a\nb");
  });

  it("handles hunks at the end of a file (insertion, deletion, modification)", () => {
    // Pure insertion after last line
    const insertEnd: HunkChange = {
      originalStartLineNumber: 2,
      originalEndLineNumber: 0,
      modifiedStartLineNumber: 3,
      modifiedEndLineNumber: 4,
    };
    expect(acceptHunk("a\nb", "a\nb\nc\nd", insertEnd)).toBe("a\nb\nc\nd");
    expect(rejectHunk("a\nb", "a\nb\nc\nd", insertEnd)).toBe("a\nb");

    // Pure deletion of last line
    const deleteEnd: HunkChange = {
      originalStartLineNumber: 3,
      originalEndLineNumber: 3,
      modifiedStartLineNumber: 2,
      modifiedEndLineNumber: 0,
    };
    expect(acceptHunk("a\nb\nc", "a\nb", deleteEnd)).toBe("a\nb");
    expect(rejectHunk("a\nb\nc", "a\nb", deleteEnd)).toBe("a\nb\nc");

    // Modification of last line
    const modifyEnd: HunkChange = {
      originalStartLineNumber: 2,
      originalEndLineNumber: 2,
      modifiedStartLineNumber: 2,
      modifiedEndLineNumber: 2,
    };
    expect(acceptHunk("a\nb", "a\nB", modifyEnd)).toBe("a\nB");
    expect(rejectHunk("a\nb", "a\nB", modifyEnd)).toBe("a\nb");
  });
});

describe("reviewDiff", () => {
  it.each([
    ["", "a\n"],
    ["a\n", ""],
    ["a", "a\n"],
    ["a\n", "a"],
    ["\n", ""],
    ["", "\n"],
    ["a\n", "a\nb"],
    ["a\nb", "a\n"],
    ["a\nb\nc\n", "a\nb\n"],
    ["a\nb\n", "a\nb\nc\n"],
    ["a\r\nb\nc\r\n", "a\r\nB\nc\r\n"],
  ])("preserves the exact text for %j → %j", (base, disk) => {
    const { blocks } = reviewDiff(base, disk);
    expect(blocks).toHaveLength(1);
    expect(acceptHunk(base, disk, blocks[0]!)).toBe(disk);
    expect(rejectHunk(base, disk, blocks[0]!)).toBe(base);
  });

  it("separates changes with just one unchanged line, including a pure deletion", () => {
    const base = "one\nx\ntwo\ny\nthree\n";
    const disk = "ONE\nx\ny\nTHREE\n";
    const { blocks } = reviewDiff(base, disk);
    expect(blocks).toHaveLength(3);
    expect(acceptHunk(base, disk, blocks[0]!)).toBe("ONE\nx\ntwo\ny\nthree\n");
    expect(rejectHunk(base, disk, blocks[1]!)).toBe("ONE\nx\ntwo\ny\nTHREE\n");
  });
});

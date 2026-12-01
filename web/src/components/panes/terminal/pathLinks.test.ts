import { describe, expect, it } from "vitest";

import { pathLinks, type Cell } from "./pathLinks";

/** The cells a terminal lays text out in: CJK takes two, the second empty. */
function cells(text: string): Cell[] {
  const out: Cell[] = [];
  for (const ch of text) {
    if (/[　-鿿＀-￯]/.test(ch)) out.push({ chars: ch, width: 2 }, { chars: "", width: 0 });
    else out.push({ chars: ch, width: 1 });
  }
  return out;
}

describe("pathLinks", () => {
  it("finds a path with its line", () => {
    expect(pathLinks(cells("error at src/app.ts:12:3 here"))).toEqual([
      { text: "src/app.ts:12:3", path: "src/app.ts", line: 12, start: 10, end: 24 },
    ]);
  });

  it("finds Windows paths, with either slash", () => {
    expect(pathLinks(cells("at C:\\Users\\me\\app\\main.go:7 and D:/src/a.ts"))).toEqual([
      { text: "C:\\Users\\me\\app\\main.go:7", path: "C:\\Users\\me\\app\\main.go", line: 7, start: 4, end: 28 },
      { text: "D:/src/a.ts", path: "D:/src/a.ts", line: undefined, start: 34, end: 44 },
    ]);
  });

  it("counts a wide character before the path as two columns", () => {
    // "错误：" is three wide characters, six columns.
    const [link] = pathLinks(cells("错误：src/main.go:7"));
    expect(link).toMatchObject({ path: "src/main.go", line: 7, start: 7, end: 19 });
  });

  it("places each path of a line mixing wide and narrow text", () => {
    // "a/b.ts" 6 columns, " " 1, "和" 2, " " 1: c/d.ts starts at column 11.
    expect(pathLinks(cells("a/b.ts 和 c/d.ts:3"))).toMatchObject([
      { path: "a/b.ts", start: 1, end: 6 },
      { path: "c/d.ts", line: 3, start: 11, end: 18 },
    ]);
  });

  it("reads empty cells as spaces", () => {
    const line: Cell[] = [{ chars: "", width: 1 }, ...cells("/etc/hosts")];
    expect(pathLinks(line)).toMatchObject([{ path: "/etc/hosts", start: 2, end: 11 }]);
  });
});

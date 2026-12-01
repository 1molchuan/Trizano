// The paths a line of terminal output shows, located by screen column: a
// wide character (CJK, most emoji) takes two cells but one or two UTF-16
// units of the text, so a string index is not a column.

export interface Cell {
  /** The cell's characters: "" for an empty cell and for the right half of a wide character. */
  chars: string;
  /** 2 for a wide character, 0 for its right half, 1 otherwise. */
  width: number;
}

export interface PathLink {
  text: string;
  path: string;
  line?: number;
  /** 1-based columns of the first and last cell the link covers. */
  start: number;
  end: number;
}

// A path, maybe with :line[:column], not inside a URL: src/app.ts:12, ./a/b, /etc/hosts, main.go:7,
// and on Windows C:\Users\me\a.go or C:/Users/me/a.go.
const PATH =
  /(?<![\w:/.@~-])(?:[A-Za-z]:[\\/][\w@.-]+(?:[\\/][\w@.-]+)*|(?:\.{1,2}\/|\/)?[\w@.-]+(?:\/[\w@.-]+)+|[\w.-]+\.\w+(?=:\d))(?::(\d+))?(?::\d+)?/g;

/** The paths in a line given by its cells, with the columns they cover. */
export function pathLinks(cells: Cell[]): PathLink[] {
  let text = "";
  // For each UTF-16 unit of text, the first and last column of its cell.
  const first: number[] = [];
  const last: number[] = [];
  cells.forEach((cell, x) => {
    if (cell.width === 0) return;
    const chars = cell.chars || " ";
    for (let i = 0; i < chars.length; i++) {
      first.push(x + 1);
      last.push(x + cell.width);
    }
    text += chars;
  });
  return [...text.matchAll(PATH)].map((m) => ({
    text: m[0],
    path: m[0].replace(/(?::\d+)+$/, ""),
    line: m[1] ? Number(m[1]) : undefined,
    start: first[m.index]!,
    end: last[m.index + m[0].length - 1]!,
  }));
}

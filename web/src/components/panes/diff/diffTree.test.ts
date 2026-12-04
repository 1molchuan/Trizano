import { describe, expect, it } from "vitest";

import {
  adjacentFile,
  buildDiffTree,
  dirPaths,
  isLargeDiff,
  jumpTarget,
  LARGE_DIFF_FILES,
  LARGE_DIFF_LINES,
  orderedFileIds,
  sectionAt,
  type TreeEntry,
  type TreeNode,
} from "./diffTree";

const entries = (...paths: string[]): TreeEntry[] => paths.map((path) => ({ id: path, path }));

/** The tree as indented lines, folders ending in a slash. */
function outline(nodes: TreeNode[], depth = 0): string[] {
  return nodes.flatMap((n) =>
    n.kind === "dir" ? [`${"  ".repeat(depth)}${n.name}/`, ...outline(n.children, depth + 1)] : [`${"  ".repeat(depth)}${n.name}`],
  );
}

describe("buildDiffTree", () => {
  it("merges folders that hold only one folder into one row", () => {
    const tree = buildDiffTree(entries("web/src/components/panes/a.ts", "web/src/components/panes/b.ts"));
    expect(outline(tree)).toEqual(["web/src/components/panes/", "  a.ts", "  b.ts"]);
    expect(tree[0]).toMatchObject({ kind: "dir", path: "web/src/components/panes" });
  });

  it("stops merging where a folder holds a file or more than one folder", () => {
    const tree = buildDiffTree(entries("src/lib/x.ts", "src/lib/y/z.ts", "src/main.ts"));
    expect(outline(tree)).toEqual(["src/", "  lib/", "    y/", "      z.ts", "    x.ts", "  main.ts"]);
  });

  it("tells same-named files apart by their folders, folders first and by name", () => {
    const tree = buildDiffTree(entries("b/index.ts", "a/index.ts", "README.md", "a/c/index.ts"));
    expect(outline(tree)).toEqual(["a/", "  c/", "    index.ts", "  index.ts", "b/", "  index.ts", "README.md"]);
    const paths = (nodes: TreeNode[]): string[] => nodes.flatMap((n) => (n.kind === "dir" ? paths(n.children) : [n.path]));
    expect(paths(tree)).toEqual(["a/c/index.ts", "a/index.ts", "b/index.ts", "README.md"]);
  });

  it("keeps each file's id, and gives every folder its full path", () => {
    const tree = buildDiffTree([{ id: "sub/pkg/a.go", path: "pkg/a.go" }, { id: "sub/pkg/util/b.go", path: "pkg/util/b.go" }]);
    expect(dirPaths(tree)).toEqual(["pkg", "pkg/util"]);
    expect(tree[0]!.kind === "dir" && tree[0]!.children.at(-1)).toMatchObject({ kind: "file", id: "sub/pkg/a.go", name: "a.go" });
  });

  it("places an absolute path from its first folder", () => {
    expect(outline(buildDiffTree(entries("/tmp/plan.md")))).toEqual(["tmp/", "  plan.md"]);
  });
});

describe("jumpTarget", () => {
  const files: TreeEntry[] = [
    { id: "web/index.ts", path: "index.ts" },
    { id: "web/src/index.ts", path: "src/index.ts" },
  ];

  it("finds the file by the path shown or the diff's own", () => {
    expect(jumpTarget(files, "src/index.ts")).toBe("web/src/index.ts");
    expect(jumpTarget(files, "web/index.ts")).toBe("web/index.ts");
  });

  it("takes a tool's absolute path by the longest shown path it ends with", () => {
    expect(jumpTarget(files, "/home/me/repo/web/src/index.ts")).toBe("web/src/index.ts");
    expect(jumpTarget(files, "/home/me/repo/web/index.ts")).toBe("web/index.ts");
  });

  it("finds nothing for a file the diff does not have", () => {
    expect(jumpTarget(files, "/elsewhere/main.go")).toBeUndefined();
    expect(jumpTarget(files, "/x/myindex.ts")).toBeUndefined();
  });
});

describe("sectionAt", () => {
  const tops = [0, 120, 400, 900];
  const at = (top: number) => sectionAt(tops.length, (i) => tops[i]!, top);

  it("names the last section starting at or above the line", () => {
    expect(at(0)).toBe(0);
    expect(at(119)).toBe(0);
    expect(at(120)).toBe(1);
    expect(at(899)).toBe(2);
    expect(at(5000)).toBe(3);
  });

  it("names the first when all start below", () => {
    expect(sectionAt(2, (i) => [50, 100][i]!, 10)).toBe(0);
  });
});

describe("single-file navigation", () => {
  it("steps through prev and next in file tree order across sections without duplicates", () => {
    const sections = [
      { entries: entries("src/b.ts", "src/a/x.ts", "README.md") },
      { entries: entries("src/b.ts", "docs/guide.md") },
    ];
    const order = orderedFileIds(sections);
    // Folders before files within each section, then remaining files from later sections.
    expect(order).toEqual(["src/a/x.ts", "src/b.ts", "README.md", "docs/guide.md"]);

    // Walking forward with next visits every file in tree order and stops at the end.
    const walked: string[] = [];
    for (let cur: string | undefined = order[0]; cur; cur = adjacentFile(order, cur, 1)) walked.push(cur);
    expect(walked).toEqual(order);

    // Walking backward with prev reverses the exact same order and stops at the start.
    const reversed: string[] = [];
    for (let cur: string | undefined = order.at(-1); cur; cur = adjacentFile(order, cur, -1)) reversed.push(cur);
    expect(reversed).toEqual([...order].reverse());
  });

  it("enters single-file mode only when file count or changed lines exceed the thresholds", () => {
    expect(isLargeDiff(LARGE_DIFF_FILES, LARGE_DIFF_LINES)).toBe(false);
    expect(isLargeDiff(LARGE_DIFF_FILES + 1, 0)).toBe(true);
    expect(isLargeDiff(1, LARGE_DIFF_LINES + 1)).toBe(true);
  });
});

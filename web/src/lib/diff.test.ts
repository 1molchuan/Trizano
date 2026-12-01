import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { FileChangeKind, FileChangeSchema, ItemSchema, ToolCallSchema } from "@molchuan/proto/node/v1/item";

import { hunkPatch, parsePatch, patchSections, sessionPatch, splitRows, type DiffLine } from "./diff";

const modified = `diff --git a/src/main.go b/src/main.go
index 3b18e51..a2f9c3d 100644
--- a/src/main.go
+++ b/src/main.go
@@ -1,4 +1,5 @@ package main
 package main

-import "fmt"
+import (
+	"fmt"
+)

@@ -10,3 +11,2 @@ func main() {
 	a()
--- x
 	b()
`;

describe("parsePatch", () => {
  it("reads a modified file's hunks with line numbers", () => {
    const [f] = parsePatch(modified);
    expect(f).toMatchObject({ path: "src/main.go", change: "modified", binary: false, adds: 3, dels: 2 });
    expect(f!.hunks.map((h) => h.header)).toEqual(["@@ -1,4 +1,5 @@ package main", "@@ -10,3 +11,2 @@ func main() {"]);
    expect(f!.hunks[0]!.lines.slice(1, 4)).toEqual([
      { kind: "ctx", old: 2, new: 2, text: "" },
      { kind: "del", old: 3, text: 'import "fmt"' },
      { kind: "add", new: 3, text: "import (" },
    ]);
  });

  it("counts lines off the header, so a deleted '-- x' line stays a line", () => {
    const [f] = parsePatch(modified);
    expect(parsePatch(modified)).toHaveLength(1);
    expect(f!.hunks[1]!.lines).toEqual([
      { kind: "ctx", old: 10, new: 11, text: "\ta()" },
      { kind: "del", old: 11, text: "-- x" },
      { kind: "ctx", old: 12, new: 12, text: "\tb()" },
    ]);
  });

  it("reads added, deleted, renamed and binary files", () => {
    const patch = `diff --git a/new file.txt b/new file.txt
new file mode 100644
index 0000000..e69de29
--- /dev/null
+++ b/new file.txt\t
@@ -0,0 +1 @@
+hello
\\ No newline at end of file
diff --git a/old.txt b/old.txt
deleted file mode 100644
--- a/old.txt
+++ /dev/null
@@ -1,2 +0,0 @@
-a
-b
diff --git a/docs/a.md b/notes/b.md
similarity index 90%
rename from docs/a.md
rename to notes/b.md
--- a/docs/a.md
+++ b/notes/b.md
@@ -1 +1 @@
-x
+y
diff --git a/shot.png b/shot.png
new file mode 100644
Binary files /dev/null and b/shot.png differ
diff --git "a/\\344\\270\\255\\"q.txt" "b/\\344\\270\\255\\"q.txt"
new file mode 100644
--- /dev/null
+++ "b/\\344\\270\\255\\"q.txt"
@@ -0,0 +1 @@
+z
`;
    const files = parsePatch(patch);
    expect(files.map(({ path, fromPath, change, binary, adds, dels }) => ({ path, fromPath, change, binary, adds, dels }))).toEqual([
      { path: "new file.txt", fromPath: undefined, change: "added", binary: false, adds: 1, dels: 0 },
      { path: "old.txt", fromPath: undefined, change: "deleted", binary: false, adds: 0, dels: 2 },
      { path: "notes/b.md", fromPath: "docs/a.md", change: "renamed", binary: false, adds: 1, dels: 1 },
      { path: "shot.png", fromPath: undefined, change: "added", binary: true, adds: 0, dels: 0 },
      { path: '中"q.txt', fromPath: undefined, change: "added", binary: false, adds: 1, dels: 0 },
    ]);
    expect(files[0]!.hunks[0]!.lines).toEqual([{ kind: "add", new: 1, text: "hello" }]);
    const sections = patchSections(patch);
    expect(sections.join("")).toBe(patch);
    expect(sections.map((s) => parsePatch(s))).toEqual(files.map((f) => [f]));
  });

  it("reads bare sections, one after another", () => {
    const patch = `--- a/notes.md
+++ b/notes.md
@@ -1,1 +1,1 @@
-old
+new
--- a/notes.md
+++ b/notes.md
@@ -3,1 +3,2 @@
 keep
+more
`;
    const files = parsePatch(patch);
    expect(files.map((f) => [f.path, f.adds, f.dels])).toEqual([
      ["notes.md", 1, 1],
      ["notes.md", 1, 0],
    ]);
  });

  it("reads a merge's combined diff", () => {
    const [f] = parsePatch(`diff --cc a.txt
index 1,2..3
--- a/a.txt
+++ b/a.txt
@@@ -1,2 -1,2 +1,3 @@@
  same
 +ours
+ theirs
- gone
`);
    expect(f).toMatchObject({ path: "a.txt", adds: 2, dels: 1 });
    expect(f!.hunks[0]!.lines.map((l) => l.kind)).toEqual(["ctx", "add", "add", "del"]);
  });
});

describe("splitRows", () => {
  it("pairs each run of deletions with the additions after it", () => {
    const [f] = parsePatch(modified);
    const text = (l: DiffLine | undefined) => l?.text;
    expect(splitRows(f!.hunks[0]!).map((r) => [text(r.left), text(r.right)])).toEqual([
      ["package main", "package main"],
      ["", ""],
      ['import "fmt"', "import ("],
      [undefined, '\t"fmt"'],
      [undefined, ")"],
      ["", ""],
    ]);
  });

  it("starts a new pair after additions when deletions follow", () => {
    const [f] = parsePatch("--- a/x\n+++ b/x\n@@ -1,2 +1,1 @@\n+a\n-b\n-c\n");
    expect(splitRows(f!.hunks[0]!).map((r) => [r.left?.text, r.right?.text])).toEqual([
      [undefined, "a"],
      ["b", undefined],
      ["c", undefined],
    ]);
  });
});

describe("sessionPatch", () => {
  const edit = (...changes: { path: string; unifiedDiff: string; kind?: FileChangeKind }[]) =>
    create(ItemSchema, {
      body: {
        case: "tool",
        value: create(ToolCallSchema, { detail: { case: "fileChanges", value: { changes: changes.map((c) => create(FileChangeSchema, { kind: FileChangeKind.UPDATE, ...c })) } } }),
      },
    });

  it("merges the changes by path, in order", () => {
    const items = [
      edit({ path: "/w/a.go", kind: FileChangeKind.ADD, unifiedDiff: "--- /dev/null\n+++ b/a.go\n@@ -0,0 +1,2 @@\n+x\n+y\n" }),
      edit({ path: "/w/b.go", unifiedDiff: "--- a/b.go\n+++ b/b.go\n@@ -1 +1 @@\n-p\n+q\n" }),
      edit({ path: "/w/a.go", unifiedDiff: "--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n x\n-y\n+z\n--- a/a.go\n+++ b/a.go\n@@ -2 +2 @@\n-z\n+w\n" }),
    ];
    const files = parsePatch(sessionPatch(items));
    expect(files.map(({ path, change, adds, dels }) => ({ path, change, adds, dels }))).toEqual([
      { path: "/w/a.go", change: "added", adds: 4, dels: 2 },
      { path: "/w/b.go", change: "modified", adds: 1, dels: 1 },
    ]);
    expect(files[0]!.hunks).toHaveLength(3);
  });

  it("takes hunks without headers, an added file's content and a deletion", () => {
    const items = [
      edit({ path: "c.ts", unifiedDiff: "@@ -1 +1 @@\n-a\n+b" }),
      edit({ path: "d.ts", kind: FileChangeKind.ADD, unifiedDiff: "one\ntwo\n" }),
      edit({ path: "e.ts", kind: FileChangeKind.DELETE, unifiedDiff: "--- a/e.ts\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n" }),
    ];
    expect(parsePatch(sessionPatch(items)).map(({ path, change, adds, dels }) => [path, change, adds, dels])).toEqual([
      ["c.ts", "modified", 1, 1],
      ["d.ts", "added", 2, 0],
      ["e.ts", "deleted", 0, 1],
    ]);
  });
});

describe("patchSections", () => {
  it("takes each conflicted file of a merge for a section", () => {
    const conflicted = (name: string) =>
      `diff --cc ${name}\nindex 1111111,2222222..0000000\n--- a/${name}\n+++ b/${name}\n@@@ -1,1 -1,1 +1,5 @@@\n++<<<<<<< HEAD\n +ours\n++=======\n+ theirs\n++>>>>>>> other\n`;
    const patch = `${conflicted("a.txt")}${conflicted("b.txt")}diff --git a/c.txt b/c.txt\n--- a/c.txt\n+++ b/c.txt\n@@ -1 +1 @@\n-c\n+C\n`;
    const sections = patchSections(patch);
    expect(sections.join("")).toBe(patch);
    expect(sections.map((s) => parsePatch(s)[0]!.path)).toEqual(["a.txt", "b.txt", "c.txt"]);
  });
});

describe("hunkPatch", () => {
  // Without "new file mode", git takes "--- /dev/null" for a file named dev/null.
  it("keeps the header git wrote for an added file", () => {
    const added = `diff --git a/new.txt b/new.txt
new file mode 100644
index 0000000..814f4a4
--- /dev/null
+++ b/new.txt
@@ -0,0 +1,2 @@
+one
+two
`;
    const [f] = parsePatch(added);
    expect(hunkPatch(f!, f!.hunks[0]!)).toBe(added);
  });

  it("keeps that a file ends without a newline", () => {
    const noEol = `diff --git a/a.txt b/a.txt
index 1e2a6a5..3b1b3f4 100644
--- a/a.txt
+++ b/a.txt
@@ -1,2 +1,2 @@
 a
-b
\\ No newline at end of file
+B
\\ No newline at end of file
`;
    const [f] = parsePatch(noEol);
    expect(f!.hunks[0]!.lines.map((l) => l.kind)).toEqual(["ctx", "del", "add"]);
    expect(hunkPatch(f!, f!.hunks[0]!)).toBe(noEol);
  });

  it("builds a valid single-hunk unified patch for git apply --cached", () => {
    const [f] = parsePatch(modified);
    const patch = hunkPatch(f!, f!.hunks[1]!);
    expect(patch).toContain("diff --git a/src/main.go b/src/main.go");
    expect(patch).toContain("--- a/src/main.go\n+++ b/src/main.go\n@@ -10,3 +11,2 @@ func main() {");
    const reparsed = parsePatch(patch);
    expect(reparsed).toHaveLength(1);
    expect(reparsed[0]!.hunks).toHaveLength(1);
    expect(reparsed[0]!.dels).toBe(1);
  });
});

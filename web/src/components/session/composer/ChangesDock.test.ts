import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { ItemSchema } from "@molchuan/proto/node/v1/item";
import { FileChangeTotalsSchema } from "@molchuan/proto/node/v1/session";

import { sessionChangedFiles, summarizeSessionChanges } from "./ChangesDock";

const edit = (path: string, unifiedDiff: string) =>
  create(ItemSchema, { id: path, body: { case: "tool", value: { detail: { case: "fileChanges", value: { changes: [{ path, unifiedDiff }] } } } } });

describe("sessionChangedFiles", () => {
  it("lists each file once, the one changed last first, with the counts of all its loaded changes", () => {
    const items = [edit("a.go", "+x\n+y\n"), edit("src/b.ts", "-z\n"), edit("a.go", "-w\n")];
    expect(sessionChangedFiles(items)).toEqual([
      { path: "a.go", adds: 2, dels: 1 },
      { path: "src/b.ts", adds: 0, dels: 1 },
    ]);
  });

  it("puts the files changed only in the earlier turns last, latest first, without counts", () => {
    const earlier = create(FileChangeTotalsSchema, { paths: ["old.go", "a.go", "older.md"], additions: 9, deletions: 9 });
    expect(sessionChangedFiles([edit("a.go", "+x\n")], earlier)).toEqual([
      { path: "a.go", adds: 1, dels: 0 },
      { path: "older.md", adds: 0, dels: 0 },
      { path: "old.go", adds: 0, dels: 0 },
    ]);
    expect(sessionChangedFiles(undefined)).toEqual([]);
  });
});

describe("summarizeSessionChanges", () => {
  it("adds the changes of the earlier turns not loaded to the items'", () => {
    const earlier = create(FileChangeTotalsSchema, { paths: ["a.go", "b.go"], additions: 3, deletions: 1 });
    expect(summarizeSessionChanges([edit("a.go", "+x\n"), edit("c.go", "-y\n")], earlier)).toEqual({ files: 3, adds: 4, dels: 2, latestFile: "c.go" });
    expect(summarizeSessionChanges([], earlier)).toEqual({ files: 2, adds: 3, dels: 1, latestFile: "b.go" });
  });
});

import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { ItemSchema } from "@molchuan/proto/node/v1/item";
import { FileChangeTotalsSchema } from "@molchuan/proto/node/v1/session";

import { summarizeSessionChanges } from "./ChangesDock";

const edit = (path: string, unifiedDiff: string) =>
  create(ItemSchema, { id: path, body: { case: "tool", value: { detail: { case: "fileChanges", value: { changes: [{ path, unifiedDiff }] } } } } });

describe("summarizeSessionChanges", () => {
  it("adds the changes of the earlier turns not loaded to the items'", () => {
    const earlier = create(FileChangeTotalsSchema, { paths: ["a.go", "b.go"], additions: 3, deletions: 1 });
    expect(summarizeSessionChanges([edit("a.go", "+x\n"), edit("c.go", "-y\n")], earlier)).toEqual({ files: 3, adds: 4, dels: 2, latestFile: "c.go" });
    expect(summarizeSessionChanges([], earlier)).toEqual({ files: 2, adds: 3, dels: 1, latestFile: "b.go" });
  });
});

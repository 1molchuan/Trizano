import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { GetReviewFileResponseSchema, ReviewSchema } from "@trizano/proto/node/v1/review";
import { reviewDiff } from "~/components/editor/hunks";
import { panes, usePanes } from "./panes";
import { applyReviewChanged, putReview, resetReviews, useReviewStore } from "./review";
import { adjacentFile, decideReview, rememberOrder, rememberPosition, undoReview, getReviewSession } from "./reviewSession";
import { ReviewChangedSchema } from "@trizano/proto/node/v1/event";

const rpc = vi.hoisted(() => ({
  decideReview: vi.fn(),
  undoReview: vi.fn(),
  getReview: vi.fn(),
  dirty: [] as string[],
}));
vi.mock("~/rpc/client", () => ({ nodeApi: () => ({ review: rpc }) }));
vi.mock("~/components/editor/models", () => ({ editorModels: { dirtyPaths: () => rpc.dirty }, modelPool: { invalidateClean: vi.fn() } }));

const workspace = "workspaces/review";
const nodeId = "n";
const key = nodeId + "/" + workspace;
const makeReview = (rev: bigint, ...paths: string[]) => create(ReviewSchema, {
  workspace, rev, files: paths.map((path) => ({ path })),
});
const initial = makeReview(1n, "A", "B", "C");
const action = { nodeId, workspace, review: initial, files: [initial.files[1]!], reject: true };

const state = () => getReviewSession(key);

beforeEach(() => {
  rpc.dirty = [];
  vi.resetAllMocks();
  resetReviews();
  rememberOrder(key, makeReview(0n));
  panes.showReview(key, "B");
  putReview(nodeId, workspace, initial);
  rpc.getReview.mockResolvedValue({ review: initial });
});

describe("directory review", () => {
  it("uses the original successor after B disappears, appending newcomers and skipping resolved paths", () => {
    rememberOrder(key, initial);
    const after = makeReview(2n, "A", "C", "AA");
    rememberOrder(key, after);
    expect(state().order).toEqual(["A", "B", "C", "AA"]);
    expect(adjacentFile(state().order, after.files, "B")).toBe("C");
    expect(adjacentFile(state().order, after.files, "B", true)).toBe("A");
    expect(adjacentFile(state().order, makeReview(3n, "A").files, "C")).toBe("A");
    rememberOrder(key, makeReview(4n));
    rememberOrder(key, makeReview(5n, "Z"));
    expect(state().order).toEqual(["Z"]);
  });

  it("sends one guarded patch with both hashes, then returns undo to the original location", async () => {
    const pair = create(GetReviewFileResponseSchema, {
      exists: true, baseExists: true, baseSha256: "old", sha256: "disk", baseText: "a\nx\nb\n", text: "A\nx\nB\n",
    });
    const [block, next] = reviewDiff(pair.baseText, pair.text).blocks;
    rememberPosition(key, "B", block);
    rpc.decideReview.mockResolvedValue({ review: makeReview(2n, "A", "B", "C"), undoToken: "token" });
    expect(await decideReview({ ...action, pair, block, next })).toBe(true);
    expect(rpc.decideReview).toHaveBeenCalledWith(expect.objectContaining({
      paths: ["B"], reject: true, expectedRev: 1n, expectedBaseSha256: "old", expectedSha256: "disk", resultText: "a\nx\nB\n",
    }));
    expect(state().position?.anchor).toEqual(next);
    panes.showReview(key, "C");
    rpc.undoReview.mockResolvedValue({ review: makeReview(3n, "A", "B", "C") });
    await undoReview(nodeId, workspace);
    expect(rpc.undoReview).toHaveBeenCalledWith({ workspace, undoToken: "token" });
    expect(usePanes.getState().files[key]?.review?.path).toBe("B");
    expect(state().position?.anchor).toEqual(block);
    expect(state().undo).toBeUndefined();
  });

  it("rejects empty batches and dirty paths before sending an action", async () => {
    await decideReview({ ...action, files: [], batch: true });
    rpc.dirty = ["B"];
    expect(await decideReview(action)).toBe(false);
    expect(rpc.decideReview).not.toHaveBeenCalled();
    expect(state().error?.message).toContain("草稿");
  });

  it("keeps newer events and a user's source navigation while a request is in flight", async () => {
    let resolve!: (response: unknown) => void;
    rpc.decideReview.mockReturnValue(new Promise((done) => { resolve = done; }));
    const first = decideReview(action);
    expect(await decideReview(action)).toBe(false);
    expect(rpc.decideReview).toHaveBeenCalledTimes(1);
    applyReviewChanged(nodeId, create(ReviewChangedSchema, { workspace, rev: 3n, files: 2 }));
    panes.showFile(key, "source.ts");
    resolve({ review: makeReview(2n, "A", "C"), undoToken: "token" });
    expect(await first).toBe(false);
    expect(useReviewStore.getState().byWs[key]?.rev).toBe(3n);
    expect(usePanes.getState().files[key]?.review).toBeUndefined();
    expect(usePanes.getState().files[key]?.active).toBe("source.ts");
  });

  it("keeps a failed command at B, and rereads before allowing a retry", async () => {
    rpc.decideReview.mockRejectedValue(new Error("磁盘冲突"));
    await decideReview(action);
    expect(rpc.getReview).toHaveBeenCalledTimes(1);
    expect(state().error).toMatchObject({ path: "B", message: "磁盘冲突" });
    expect(usePanes.getState().files[key]?.review?.path).toBe("B");
    expect(state().busy).toBe(false);
  });
});

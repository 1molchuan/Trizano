import { Code, ConnectError } from "@connectrpc/connect";
import { create } from "zustand";

import type { GetReviewFileResponse, Review, ReviewFile } from "@trizano/proto/node/v1/review";

import { acceptHunk, rejectHunk, type BlockAnchor, type ReviewBlock } from "~/components/editor/hunks";
import { editorModels, modelPool } from "~/components/editor/models";
import { filesView, nextReviewFile } from "~/components/panes/files/files";
import { confirm } from "~/components/ui/confirm";
import { nodeApi } from "~/rpc/client";
import { panes, usePanes, wsKey } from "~/state/panes";
import { loadReview, putReview, useReviewStore } from "~/state/review";
import { onAppStoreReset, storeEpoch } from "~/state/store";
import { toast } from "~/state/toast";

interface Position {
  path: string;
  anchor?: BlockAnchor;
}

interface ReviewSession {
  order: string[];
  position?: Position;
  busy?: boolean;
  error?: { path: string; message: string };
  undo?: { token: string; paths: string[]; position: Position; order: string[] };
}

const empty: ReviewSession = { order: [] };
const sessions = create<Record<string, ReviewSession>>(() => ({}));
onAppStoreReset(() => sessions.setState({}, true));

export function getReviewSession(key: string): ReviewSession {
  return sessions.getState()[key] ?? empty;
}

export function useReviewSession(key: string): ReviewSession {
  return sessions((s) => s[key] ?? empty);
}

function update(key: string, patch: Partial<ReviewSession>) {
  sessions.setState((s) => ({ [key]: { ...(s[key] ?? empty), ...patch } }));
}

export function rememberPosition(key: string, path: string, anchor?: BlockAnchor) {
  update(key, { position: { path, anchor } });
}

/** Keep resolved files in their original slots. New paths join at the end. */
export function rememberOrder(key: string, review: Review) {
  const order = getReviewSession(key).order;
  if (!review.files.length && order.length) {
    update(key, { order: [], position: undefined });
    return;
  }
  const known = new Set(order);
  const added = review.files.map((f) => f.path).filter((p) => !known.has(p));
  if (added.length) update(key, { order: [...order, ...added] });
}

export function adjacentFile(order: string[], files: ReviewFile[], current: string, backward = false) {
  const pending = new Set(files.map((f) => f.path));
  const paths = order.filter((p) => p === current || pending.has(p));
  return nextReviewFile(backward ? paths.reverse() : paths, current);
}

interface ReviewAction {
  nodeId: string;
  workspace: string;
  review: Review;
  files: ReviewFile[];
  reject: boolean;
  pair?: GetReviewFileResponse;
  block?: ReviewBlock;
  next?: BlockAnchor;
  batch?: boolean;
}

function currentPage(key: string) {
  return usePanes.getState().files[key]?.review;
}

function protectDrafts(key: string, paths: string[]) {
  const dirty = new Set(editorModels.dirtyPaths(key));
  const blocked = paths.find((p) => dirty.has(p));
  if (blocked) throw new Error("请先保存草稿或跳过文件 " + blocked);
}

/** One in-flight write per directory, shared by the list, page, shortcuts and undo. */
async function write(
  nodeId: string,
  workspace: string,
  operation: (key: string, session: ReviewSession, page: ReturnType<typeof currentPage>) => Promise<boolean>,
) {
  const key = wsKey(nodeId, workspace);
  const session = getReviewSession(key);
  if (session.busy) return false;
  const page = currentPage(key);
  const epoch = storeEpoch();
  update(key, { busy: true, error: undefined });
  try {
    return await operation(key, session, page);
  } catch (err) {
    if (epoch !== storeEpoch()) return false;
    const error = ConnectError.from(err);
    const message = error.code === Code.Unimplemented ? "请更新节点以使用可撤销的审阅操作。" : error.rawMessage;
    if (page && currentPage(key) === page) update(key, { error: { path: page.path, message } });
    else toast("审阅操作失败", message, { tone: "error" });
    // A timeout may follow a successful write. Never replay it automatically.
    await loadReview(nodeId, workspace).catch(() => {});
    return false;
  } finally {
    if (epoch === storeEpoch()) update(key, { busy: false });
  }
}

export function decideReview(action: ReviewAction) {
  const { nodeId, workspace, review, files, reject, pair, block, batch } = action;
  return write(nodeId, workspace, async (key, session, page) => {
    if (!files.length || (!batch && files.length !== 1)) return false;
    const epoch = storeEpoch();
    const paths = files.map((f) => f.path);
    const path = page && paths.includes(page.path) ? page.path : paths[0]!;
    const position = session.position?.path === path ? session.position : { path };
    rememberOrder(key, review);
    const order = getReviewSession(key).order;
    protectDrafts(key, paths);

    const conflict = reject && files.some((f) => f.manualConflict);
    if (conflict && !batch) {
      const accepted = await confirm({
        title: block ? "还原此处可能覆盖手改" : "还原本文件将覆盖手改",
        description: path + " 有手动保存与待审改动重叠。还原会将所选范围写回基线内容。",
        action: "确认还原",
        destructive: true,
      });
      if (!accepted || currentPage(key) !== page || epoch !== storeEpoch()) return false;
    }
    protectDrafts(key, paths);
    if (useReviewStore.getState().byWs[key]?.rev !== review.rev) throw new Error("待审阅内容已变化，请刷新后重新核对。");
    if (block && (!pair || !pair.exists || !pair.baseExists || pair.binary || pair.truncated)) return false;

    const patch = reject ? rejectHunk : acceptHunk;
    const text = pair && !pair.binary && !pair.truncated ? pair : undefined;
    const response = await nodeApi(nodeId).review.decideReview({
      workspace,
      paths,
      expectedRev: review.rev,
      reject,
      allowManualConflict: conflict,
      expectedBaseSha256: text?.baseSha256,
      expectedSha256: text?.sha256,
      resultText: block && pair ? patch(pair.baseText, pair.text, block) : undefined,
    });
    if (epoch !== storeEpoch()) return false;
    if (!response.review) throw new Error("节点未返回审阅结果，请刷新后重新核对。");
    if (reject) modelPool.invalidateClean(key, paths);
    putReview(nodeId, workspace, response.review);
    const samePage = page && currentPage(key) === page;
    const latest = useReviewStore.getState().byWs[key]?.review;
    if (latest) rememberOrder(key, latest);
    update(key, {
      undo: response.undoToken ? { token: response.undoToken, paths, position, order } : undefined,
      ...(samePage && block ? { position: { path, anchor: action.next } } : {}),
    });
    if (reject) filesView.refresh(key);
    return Boolean(samePage);
  });
}

export function undoReview(nodeId: string, workspace: string) {
  return write(nodeId, workspace, async (key, session, page) => {
    if (!session.undo) return false;
    const epoch = storeEpoch();
    const { token, paths, position, order } = session.undo;
    protectDrafts(key, paths);
    const response = await nodeApi(nodeId).review.undoReview({ workspace, undoToken: token });
    if (epoch !== storeEpoch()) return false;
    if (!response.review) throw new Error("节点未返回撤销结果，请刷新后重新核对。");
    modelPool.invalidateClean(key, paths);
    putReview(nodeId, workspace, response.review);
    update(key, { undo: undefined });
    filesView.refresh(key);
    if (page && currentPage(key) === page) {
      update(key, { position, order });
      panes.showReview(key, position.path);
    }
    return true;
  });
}

export async function retryReview(nodeId: string, workspace: string) {
  const key = wsKey(nodeId, workspace);
  try {
    await loadReview(nodeId, workspace);
    update(key, { error: undefined });
  } catch (err) {
    toast("无法刷新审阅", ConnectError.from(err).rawMessage, { tone: "error" });
  }
}

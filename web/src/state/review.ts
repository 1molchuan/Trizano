// Per-workspace review state, keyed by wsKey. ReviewChanged events update the
// summary counts and rev at once; workspaces whose review is watched on screen
// fetch the full Review via ReviewService.GetReview and reload on node reconnect.

import { ConnectError } from "@connectrpc/connect";
import { useEffect } from "react";
import { create } from "zustand";

import type { ReviewChanged } from "@molchuan/proto/node/v1/event";
import type { Review } from "@molchuan/proto/node/v1/review";

import { nodeApi } from "~/rpc/client";
import { wsKey } from "~/state/panes";
import { onAppStoreReset } from "~/state/store";
import { attempt, toast } from "~/state/toast";

export interface ReviewEntry {
  rev: bigint;
  files: number;
  added: number;
  removed: number;
  review?: Review;
}

interface ReviewState {
  byWs: Record<string, ReviewEntry>;
}

export const useReviewStore = create<ReviewState>(() => ({ byWs: {} }));

interface Watched {
  nodeId: string;
  workspace: string;
  count: number;
}

/** Workspaces currently viewed on screen, by wsKey. */
const watched = new Map<string, Watched>();
/** Latest fetch sequence per wsKey so slower responses never overwrite newer ones. */
const reqSeq = new Map<string, number>();
let epoch = 0;

function bumpSeq(key: string): number {
  const next = (reqSeq.get(key) ?? 0) + 1;
  reqSeq.set(key, next);
  return next;
}

/** Replaces a workspace's review entry with a full Review snapshot. */
export function putReview(nodeId: string, review: Review) {
  const key = wsKey(nodeId, review.workspace);
  let added = 0;
  let removed = 0;
  for (const f of review.files) {
    added += f.added;
    removed += f.removed;
  }
  useReviewStore.setState((s) => ({
    byWs: {
      ...s.byWs,
      [key]: { rev: review.rev, files: review.files.length, added, removed, review },
    },
  }));
}

/** Applies a ReviewChanged event, and fetches the full Review when watched. */
export function applyReviewChanged(nodeId: string, ev: ReviewChanged) {
  const key = wsKey(nodeId, ev.workspace);
  const held = useReviewStore.getState().byWs[key];
  useReviewStore.setState((s) => ({
    byWs: {
      ...s.byWs,
      [key]: {
        ...(s.byWs[key]?.review ? { review: s.byWs[key]!.review } : {}),
        rev: ev.rev,
        files: ev.files,
        added: ev.added,
        removed: ev.removed,
      },
    },
  }));
  if (watched.has(key) && held?.review?.rev !== ev.rev) {
    void attempt("无法加载审阅状态", () => loadReview(nodeId, ev.workspace));
  }
}

/** Fetches the full Review for one workspace and stores it unless superseded. */
export async function loadReview(nodeId: string, workspace: string): Promise<void> {
  const key = wsKey(nodeId, workspace);
  const myEpoch = epoch;
  const seq = bumpSeq(key);
  const res = await nodeApi(nodeId).review.getReview({ workspace });
  if (myEpoch !== epoch || reqSeq.get(key) !== seq) return;
  if (res.review) putReview(nodeId, res.review);
}

/** Keeps a workspace's full Review loaded until the returned cleanup is called. */
export function watchReview(nodeId: string, workspace: string): () => void {
  const key = wsKey(nodeId, workspace);
  const existing = watched.get(key);
  if (existing) {
    existing.count += 1;
  } else {
    watched.set(key, { nodeId, workspace, count: 1 });
    const held = useReviewStore.getState().byWs[key];
    if (!held?.review || held.review.rev !== held.rev) {
      void attempt("无法加载审阅状态", () => loadReview(nodeId, workspace));
    }
  }
  return () => {
    const entry = watched.get(key);
    if (!entry) return;
    if (--entry.count === 0) watched.delete(key);
  };
}

/** Subscribes to a workspace's review state and keeps its full list fresh while mounted. */
export function useReview(nodeId: string, workspace: string): ReviewEntry | undefined {
  useEffect(() => (workspace ? watchReview(nodeId, workspace) : undefined), [nodeId, workspace]);
  return useReviewStore((s) => (workspace ? s.byWs[wsKey(nodeId, workspace)] : undefined));
}

/** Drops unwatched or removed workspaces of nodeId and reloads every watched one. */
export async function reloadNodeReviews(nodeId: string, workspaces: Set<string>): Promise<void> {
  const prefix = `${nodeId}/`;
  const keep = (key: string) => {
    const w = watched.get(key);
    return w !== undefined && workspaces.has(w.workspace);
  };
  useReviewStore.setState((s) => {
    const next: Record<string, ReviewEntry> = {};
    for (const [k, v] of Object.entries(s.byWs)) {
      if (!k.startsWith(prefix) || keep(k)) next[k] = v;
      else bumpSeq(k);
    }
    return { byWs: next };
  });
  const toLoad = [...watched.values()].filter((w) => w.nodeId === nodeId && workspaces.has(w.workspace));
  if (toLoad.length === 0) return;
  const results = await Promise.allSettled(toLoad.map((w) => loadReview(nodeId, w.workspace)));
  for (const r of results) {
    if (r.status === "rejected") toast("无法加载审阅状态", ConnectError.from(r.reason).rawMessage, { tone: "error" });
  }
}

/** Loads watched reviews of nodeId that have not yet fetched their full Review. */
export function loadMissingReviews(nodeId: string, workspaces: Set<string>) {
  const { byWs } = useReviewStore.getState();
  for (const [key, w] of watched) {
    if (w.nodeId === nodeId && workspaces.has(w.workspace) && !byWs[key]?.review) {
      void attempt("无法加载审阅状态", () => loadReview(nodeId, w.workspace));
    }
  }
}

export function forgetWorkspaceReview(nodeId: string, workspace: string) {
  const key = wsKey(nodeId, workspace);
  bumpSeq(key);
  useReviewStore.setState((s) => {
    if (!(key in s.byWs)) return s;
    const { [key]: _, ...byWs } = s.byWs;
    return { byWs };
  });
}

export function forgetNodeReviews(nodeId: string) {
  const prefix = `${nodeId}/`;
  useReviewStore.setState((s) => {
    const byWs: Record<string, ReviewEntry> = {};
    for (const [k, v] of Object.entries(s.byWs)) {
      if (k.startsWith(prefix)) bumpSeq(k);
      else byWs[k] = v;
    }
    return { byWs };
  });
}

export function resetReviews() {
  epoch += 1;
  reqSeq.clear();
  useReviewStore.setState({ byWs: {} });
}

onAppStoreReset(resetReviews);

// The git status of workspaces, one shared copy per workspace. The node
// pushes no git changes (spec §2.2), so the status is fetched when it likely
// changed: when someone starts watching, when the window comes back, when a
// session of the workspace ends a turn or edits during one, after a branch
// switch, and every 10 s while the diff pane is visible.

import { equals } from "@bufbuild/protobuf";
import { ConnectError } from "@connectrpc/connect";
import { useCallback, useEffect } from "react";
import { create } from "zustand";

import { GitStatusSchema, type GitStatus } from "@molchuan/proto/node/v1/git";
import { SessionState } from "@molchuan/proto/node/v1/session";

import { nodeApi } from "~/rpc/client";
import { wsKey } from "~/state/panes";
import { useAppStore, type AppState } from "~/state/store";
import { attempt } from "~/state/toast";

interface Entry {
  status?: GitStatus;
  error?: string;
  /** Bumped by every fetch that answered, changed or not: the diff pane fetches again on it. */
  fetched: number;
}

const useGit = create<Record<string, Entry>>(() => ({}));

const POLL_MS = 10_000;
/** While a turn runs, how long its edits settle before the status is fetched. */
const SETTLE_MS = 1_500;

interface Watched {
  nodeId: string;
  workspace: string;
  watchers: number;
  loading: boolean;
  again: boolean;
  settle?: ReturnType<typeof setTimeout>;
}

/** The workspaces someone shows, by wsKey. Only these are kept fresh. */
const watched = new Map<string, Watched>();

async function load(w: Watched) {
  if (w.loading) {
    w.again = true;
    return;
  }
  w.loading = true;
  const key = wsKey(w.nodeId, w.workspace);
  try {
    const { status } = await nodeApi(w.nodeId).git.getGitStatus({ workspace: w.workspace });
    put(key, status, true);
  } catch (err) {
    put(key, useGit.getState()[key]?.status, false, ConnectError.from(err).rawMessage);
  }
  w.loading = false;
  if (w.again) {
    w.again = false;
    void load(w);
  }
}

/** An unchanged status keeps its identity, so whoever shows only the status draws nothing again. */
function put(key: string, next: GitStatus | undefined, fetched: boolean, error?: string) {
  const held = useGit.getState()[key];
  const status = held?.status && next && equals(GitStatusSchema, held.status, next) ? held.status : next;
  useGit.setState({ [key]: { status, error, fetched: (held?.fetched ?? 0) + (fetched ? 1 : 0) } });
}

/** The window came back: "focus" and "visibilitychange" both say so, and one fetch answers both. */
function loadAll() {
  for (const w of watched.values()) if (!w.loading) void load(w);
}

/** A session of a watched workspace ended its turn: fetch now; it changed something during one: fetch once that settles. */
function onSessions(s: AppState, prev: AppState) {
  for (const w of watched.values()) {
    const sessions = s.nodes[w.nodeId]?.sessions;
    const before = prev.nodes[w.nodeId]?.sessions;
    if (!sessions || sessions === before) continue;
    for (const session of Object.values(sessions)) {
      const old = before?.[session.name];
      if (session.workspace !== w.workspace || old === session) continue;
      if (old?.state === SessionState.RUNNING && session.state !== SessionState.RUNNING) {
        clearTimeout(w.settle);
        void load(w);
        break;
      }
      if (session.state === SessionState.RUNNING && old?.rev !== session.rev) {
        clearTimeout(w.settle);
        w.settle = setTimeout(() => void load(w), SETTLE_MS);
      }
    }
  }
}

let listening = false;

function listen() {
  listening = true;
  window.addEventListener("focus", loadAll);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") loadAll();
  });
  useAppStore.subscribe(onSessions);
}

/** Keeps a workspace's status fresh until the returned function is called; the first watcher fetches it. */
export function watchGit(nodeId: string, workspace: string): () => void {
  if (!listening) listen();
  const key = wsKey(nodeId, workspace);
  const w = watched.get(key) ?? { nodeId, workspace, watchers: 0, loading: false, again: false };
  if (w.watchers++ === 0) {
    watched.set(key, w);
    void load(w);
  }
  return () => {
    if (--w.watchers > 0) return;
    clearTimeout(w.settle);
    watched.delete(key);
  };
}

/** The status last fetched for whoever watches the workspace, fetching none of its own. */
export function useCachedGitStatus(nodeId: string, workspace: string): GitStatus | undefined {
  return useGit((s) => s[wsKey(nodeId, workspace)]?.status);
}

/**
 * How many fetches of the workspace's status answered. A file rewritten with
 * as many lines leaves the status as it was; whoever shows the content (the
 * diff pane) reads it again on every fetch instead.
 */
export function useGitFetched(nodeId: string, workspace: string): number {
  return useGit((s) => s[wsKey(nodeId, workspace)]?.fetched ?? 0);
}

export function useGitStatus(
  nodeId: string,
  workspace: string,
  opts?: { poll?: boolean },
): { status: GitStatus | undefined; error: string | undefined; refresh(): void } {
  const key = wsKey(nodeId, workspace);
  const status = useGit((s) => s[key]?.status);
  const error = useGit((s) => s[key]?.error);
  const poll = opts?.poll ?? false;

  useEffect(() => watchGit(nodeId, workspace), [nodeId, workspace]);

  // Between a workspace switch and its watch taking effect, nothing is watched under the key yet.
  const refresh = useCallback(() => {
    const w = watched.get(key);
    if (w) void load(w);
  }, [key]);

  useEffect(() => {
    if (!poll) return;
    const id = setInterval(refresh, POLL_MS);
    return () => clearInterval(id);
  }, [poll, refresh]);

  return { status, error, refresh };
}

/** Checks out branch, or creates it from HEAD; the node answers with the new status. Undefined when it failed, which a toast says. */
export async function switchBranch(nodeId: string, workspace: string, branch: string, create?: boolean): Promise<GitStatus | undefined> {
  const res = await attempt(create ? "无法创建分支" : "无法切换分支", () =>
    nodeApi(nodeId).git.switchBranch({ workspace, branch, create }),
  );
  if (!res) return undefined;
  put(wsKey(nodeId, workspace), res.status, true);
  return res.status;
}

export async function stageFiles(
  nodeId: string,
  workspace: string,
  opts: { paths?: string[]; all?: boolean; patch?: string },
): Promise<GitStatus | undefined> {
  const res = await attempt("暂存失败", () =>
    nodeApi(nodeId).git.stageFiles({
      workspace,
      paths: opts.paths ?? [],
      all: opts.all ?? false,
      patch: opts.patch ?? "",
    }),
  );
  if (!res) return undefined;
  put(wsKey(nodeId, workspace), res.status, true);
  return res.status;
}

export async function unstageFiles(
  nodeId: string,
  workspace: string,
  opts: { paths?: string[]; all?: boolean; patch?: string },
): Promise<GitStatus | undefined> {
  const res = await attempt("取消暂存失败", () =>
    nodeApi(nodeId).git.unstageFiles({
      workspace,
      paths: opts.paths ?? [],
      all: opts.all ?? false,
      patch: opts.patch ?? "",
    }),
  );
  if (!res) return undefined;
  put(wsKey(nodeId, workspace), res.status, true);
  return res.status;
}

export async function discardFiles(
  nodeId: string,
  workspace: string,
  opts: { paths: string[] },
): Promise<GitStatus | undefined> {
  const res = await attempt("放弃改动失败", () =>
    nodeApi(nodeId).git.discardFiles({
      workspace,
      paths: opts.paths,
    }),
  );
  if (!res) return undefined;
  put(wsKey(nodeId, workspace), res.status, true);
  return res.status;
}

export async function commitChanges(
  nodeId: string,
  workspace: string,
  message: string,
  amend = false,
): Promise<{ sha?: string; status?: GitStatus } | undefined> {
  const res = await attempt("提交失败", () =>
    nodeApi(nodeId).git.commitChanges({ workspace, message, amend }),
  );
  if (!res) return undefined;
  put(wsKey(nodeId, workspace), res.status, true);
  return { sha: res.commit?.shortSha, status: res.status };
}

export async function pushBranch(
  nodeId: string,
  workspace: string,
  setUpstream = false,
): Promise<{ output: string; status?: GitStatus } | undefined> {
  const res = await attempt("推送失败", () =>
    nodeApi(nodeId).git.pushBranch({ workspace, setUpstream }),
  );
  if (!res) return undefined;
  put(wsKey(nodeId, workspace), res.status, true);
  return { output: res.output, status: res.status };
}

/** A path as the files pane takes it: relative to dir when inside it, else as given. */
export function relativeTo(dir: string, path: string): string {
  return path.startsWith(`${dir}/`) ? path.slice(dir.length + 1) : path;
}

/** A GitService path (relative to the work tree's top) as absolute and as the files pane takes it, which is relative to the workspace when inside it. */
export function gitPath(status: GitStatus, path: string): { absolute: string; relative: string } {
  const absolute = `${status.root}/${path}`;
  return { absolute, relative: path.startsWith(status.prefix) ? path.slice(status.prefix.length) : absolute };
}

// What the files pane shows of a workspace: directory listings, which
// folders are open in the tree, the row the keyboard is on, and a counter
// that refreshes the tree and the preview. Listings live here for the page's
// lifetime, so reopening the pane draws at once and then catches up.

import { Code, ConnectError } from "@connectrpc/connect";
import { create } from "zustand";

import type { FileInfo } from "@molchuan/proto/node/v1/file";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { nodeApi } from "~/rpc/client";
import { uploadWorkspaceFile } from "~/lib/uploads";
import { toast } from "~/state/toast";

export interface Listing {
  entries: FileInfo[];
  truncated: boolean;
  /** The refresh it was loaded at. */
  version: number;
}

interface FilesView {
  /** By listingKey. */
  listings: Record<string, Listing>;
  /** By wsKey: open directories. */
  expanded: Record<string, string[]>;
  /** By wsKey: the tree row the keyboard is on. */
  cursor: Record<string, string>;
  /** By wsKey: bumped by every refresh. */
  version: Record<string, number>;
}

export const useFilesView = create<FilesView>(() => ({ listings: {}, expanded: {}, cursor: {}, version: {} }));

const NONE: string[] = [];

export function listingKey(wsKey: string, dir: string): string {
  return `${wsKey}:${dir}`;
}

export function useExpanded(wsKey: string): string[] {
  return useFilesView((s) => s.expanded[wsKey] ?? NONE);
}

export function useVersion(wsKey: string): number {
  return useFilesView((s) => s.version[wsKey] ?? 0);
}

export function baseName(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}

/** "" for a top-level entry. */
export function dirName(path: string): string {
  return path.slice(0, Math.max(0, path.lastIndexOf("/")));
}

/** The directories holding path, outermost first: "a/b/c" → ["a", "a/b"]. */
export function ancestors(path: string): string[] {
  const parts = path.split("/").slice(0, -1);
  return parts.map((_, i) => parts.slice(0, i + 1).join("/"));
}

export function absolutePath(workspace: Workspace, path: string): string {
  return path === "" ? workspace.path : `${workspace.path}/${path}`;
}

/** path relative to the workspace, as an agent may give it either way; null when it lies outside. */
export function relativePath(workspace: Workspace, path: string): string | null {
  if (!path.startsWith("/")) return path.replace(/^\.\//, "");
  if (path === workspace.path) return "";
  return path.startsWith(`${workspace.path}/`) ? path.slice(workspace.path.length + 1) : null;
}

/** The node gives matches as byte offsets into the UTF-8 path; these are its characters' indexes. */
export function charPositions(path: string, bytes: number[]): number[] {
  const wanted = new Set(bytes);
  const encoder = new TextEncoder();
  const out: number[] = [];
  let offset = 0;
  [...path].forEach((char, i) => {
    if (wanted.has(offset)) out.push(i);
    offset += encoder.encode(char).length;
  });
  return out;
}

export function rawUrl(nodeId: string, workspace: string, path: string, opts: { download?: boolean } = {}): string {
  const query = `workspace=${encodeURIComponent(workspace)}&path=${encodeURIComponent(path)}`;
  return `/nodes/${nodeId}/raw?${query}${opts.download ? "&download=1" : ""}`;
}

export function mediaUrl(nodeId: string, absPath: string, opts: { download?: boolean } = {}): string {
  const query = `path=${encodeURIComponent(absPath)}`;
  return `/nodes/${nodeId}/media?${query}${opts.download ? "&download=1" : ""}`;
}

/**
 * Resolves any image/media reference (remote URL, workspace-relative path, or
 * absolute node path outside the workspace such as ~/.gemini/... or /tmp/...)
 * into an authenticated browser-loadable URL on the target node.
 */
export function resolveNodeMediaUrl(
  nodeId: string,
  workspace: Workspace | undefined,
  filePath: string,
  opts: { download?: boolean } = {},
): string | null {
  const trimmed = filePath.trim();
  if (!trimmed) return null;
  if (/^(https?:|data:image\/|blob:)/i.test(trimmed) || trimmed.startsWith("/nodes/")) {
    return trimmed;
  }
  const isAbs = trimmed.startsWith("/") || trimmed.startsWith("~/") || /^[A-Za-z]:[\\/]/.test(trimmed);
  if (workspace) {
    const rel = relativePath(workspace, trimmed);
    if (rel !== null && rel !== "") {
      return rawUrl(nodeId, workspace.name, rel, opts);
    }
  }
  if (isAbs) {
    return mediaUrl(nodeId, trimmed, opts);
  }
  return workspace ? rawUrl(nodeId, workspace.name, trimmed.replace(/^\.\//, ""), opts) : null;
}

export function download(url: string) {
  const a = document.createElement("a");
  a.href = url;
  a.download = "";
  a.click();
}

function setOf<K extends "expanded" | "cursor">(key: K, wsKey: string, value: FilesView[K][string]) {
  useFilesView.setState((s) => ({ [key]: { ...s[key], [wsKey]: value } }));
}

const loading = new Set<string>();

export const filesView = {
  /** Lists dir unless this refresh already did; a directory gone meanwhile just closes. */
  async load(nodeId: string, wsKey: string, workspace: string, dir: string) {
    const key = listingKey(wsKey, dir);
    const version = useFilesView.getState().version[wsKey] ?? 0;
    const flight = `${key}@${version}`;
    if (useFilesView.getState().listings[key]?.version === version || loading.has(flight)) return;
    loading.add(flight);
    try {
      const res = await nodeApi(nodeId).files.listDirectory({ workspace, path: dir });
      useFilesView.setState((s) => ({
        listings: { ...s.listings, [key]: { entries: res.entries, truncated: res.truncated, version } },
      }));
    } catch (err) {
      const e = ConnectError.from(err);
      if (e.code === Code.NotFound) filesView.collapse(wsKey, dir);
      else toast("无法列出目录", e.rawMessage, { tone: "error" });
    } finally {
      loading.delete(flight);
    }
  },
  toggle(wsKey: string, dir: string) {
    const expanded = useFilesView.getState().expanded[wsKey] ?? NONE;
    if (expanded.includes(dir)) filesView.collapse(wsKey, dir);
    else setOf("expanded", wsKey, [...expanded, dir]);
  },
  /** Closes dir and everything under it. */
  collapse(wsKey: string, dir: string) {
    const expanded = useFilesView.getState().expanded[wsKey] ?? NONE;
    setOf("expanded", wsKey, expanded.filter((d) => d !== dir && !d.startsWith(`${dir}/`)));
  },
  collapseAll(wsKey: string) {
    setOf("expanded", wsKey, NONE);
  },
  setCursor(wsKey: string, path: string) {
    setOf("cursor", wsKey, path);
  },
  /** Opens the directories above path, and with open path itself, and puts the cursor on it. */
  reveal(wsKey: string, path: string, open = false) {
    const expanded = useFilesView.getState().expanded[wsKey] ?? NONE;
    setOf("expanded", wsKey, [...new Set([...expanded, ...ancestors(path), ...(open ? [path] : [])])]);
    setOf("cursor", wsKey, path);
  },
  /** Marks the workspace's listings outdated: they stay on screen until listed again. */
  expire(wsKey: string) {
    useFilesView.setState((s) => ({
      listings: Object.fromEntries(
        Object.entries(s.listings).map(([k, listing]) => [k, k.startsWith(`${wsKey}:`) ? { ...listing, version: -1 } : listing]),
      ),
    }));
  },
  /** Lists the open directories and reads the open file again. */
  refresh(wsKey: string) {
    useFilesView.setState((s) => ({ version: { ...s.version, [wsKey]: (s.version[wsKey] ?? 0) + 1 } }));
  },
  /** Uploads local files into dir of the workspace, then reveals and refreshes it. */
  async upload(nodeId: string, wsKey: string, workspace: string, dir: string, files: File[]) {
    if (files.length === 0) return;
    let uploaded = 0;
    let lastPath = "";
    for (const file of files) {
      try {
        const res = await uploadWorkspaceFile(nodeId, workspace, dir, file);
        uploaded++;
        lastPath = res.path;
      } catch (err) {
        toast(`上传 ${file.name} 失败`, err instanceof Error ? err.message : String(err), { tone: "error" });
      }
    }
    if (uploaded > 0) {
      if (dir !== "") filesView.reveal(wsKey, dir, true);
      if (lastPath) filesView.setCursor(wsKey, lastPath);
      filesView.refresh(wsKey);
      toast(uploaded === 1 ? `已上传 ${baseName(lastPath)}` : `已上传 ${uploaded} 个文件`, dir ? `目录：${dir}` : undefined);
    }
  },
};

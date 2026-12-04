// The diff pane's file tree, kept pure so it can be tested without a layout:
// folders first, a folder holding only one folder shown as one row
// (src/components/panes), and which file a jump from elsewhere names.

export interface TreeEntry {
  /** The file's key in the diff: its path there. */
  id: string;
  /** The path the pane shows, which places it in the tree. */
  path: string;
}

export type TreeNode =
  | { kind: "dir"; path: string; name: string; children: TreeNode[] }
  | { kind: "file"; id: string; path: string; name: string };

interface Dir {
  dirs: Map<string, Dir>;
  files: TreeEntry[];
}

/** The tree of entries, sorted folders first then files, by name; a folder of one folder merges into one row. */
export function buildDiffTree(entries: TreeEntry[]): TreeNode[] {
  const root: Dir = { dirs: new Map(), files: [] };
  for (const entry of entries) {
    // An absolute path (a session's file outside the workspace) starts at its first folder.
    const parts = entry.path.split("/").filter(Boolean);
    let dir = root;
    for (const part of parts.slice(0, -1)) {
      let next = dir.dirs.get(part);
      if (!next) dir.dirs.set(part, (next = { dirs: new Map(), files: [] }));
      dir = next;
    }
    dir.files.push(entry);
  }
  return nodesOf(root, "");
}

const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name);

function nodesOf(dir: Dir, prefix: string): TreeNode[] {
  const dirs = [...dir.dirs].map(([name, sub]) => {
    let path = prefix + name;
    // Down through folders that hold one folder and nothing else.
    while (sub.files.length === 0 && sub.dirs.size === 1) {
      const [next, only] = [...sub.dirs][0]!;
      name = `${name}/${next}`;
      path = `${path}/${next}`;
      sub = only;
    }
    return { kind: "dir" as const, path, name, children: nodesOf(sub, `${path}/`) };
  });
  const files = dir.files.map((f) => ({ kind: "file" as const, id: f.id, path: f.path, name: f.path.split("/").at(-1)! }));
  return [...dirs.sort(byName), ...files.sort(byName)];
}

/** Thresholds past which the diff pane shows one file at a time. */
export const LARGE_DIFF_FILES = 40;
export const LARGE_DIFF_LINES = 3000;

export function isLargeDiff(files: number, lines: number): boolean {
  return files > LARGE_DIFF_FILES || lines > LARGE_DIFF_LINES;
}

/** The file ids of nodes in the order the tree shows them. */
export function treeFileIds(nodes: TreeNode[]): string[] {
  return nodes.flatMap((n) => (n.kind === "dir" ? treeFileIds(n.children) : [n.id]));
}

/** Unique file ids across tree sections in the order the tree shows them. */
export function orderedFileIds(sections: readonly { entries: TreeEntry[] }[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const s of sections) {
    for (const id of treeFileIds(buildDiffTree(s.entries))) {
      if (!seen.has(id)) {
        seen.add(id);
        out.push(id);
      }
    }
  }
  return out;
}

/** The file before or after current in order, or undefined at either end. */
export function adjacentFile(order: readonly string[], current: string, delta: -1 | 1): string | undefined {
  const i = order.indexOf(current);
  return i === -1 ? undefined : order[i + delta];
}

/** The folders of nodes, nested ones too, by path. */
export function dirPaths(nodes: TreeNode[]): string[] {
  return nodes.flatMap((n) => (n.kind === "dir" ? [n.path, ...dirPaths(n.children)] : []));
}

/**
 * The file a jump names, a path as the pane shows it, as the diff has it, or
 * as a tool wrote it (absolute, or relative to the workspace): an exact match
 * first, else the longest shown path the jump's ends with.
 */
export function jumpTarget(entries: TreeEntry[], jump: string): string | undefined {
  const exact = entries.find((e) => e.path === jump || e.id === jump);
  if (exact) return exact.id;
  let best: TreeEntry | undefined;
  for (const e of entries) {
    if (jump.endsWith(`/${e.path}`) && e.path.length > (best?.path.length ?? -1)) best = e;
  }
  return best?.id;
}

/**
 * Of count sections stacked in order, topOf(i) the offset each starts at, the
 * last one starting at or above top; the first when all start below. A binary
 * search: it reads the offsets of a few sections, not of all.
 */
export function sectionAt(count: number, topOf: (i: number) => number, top: number): number {
  let lo = 0;
  let hi = count - 1;
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2);
    if (topOf(mid) <= top) lo = mid;
    else hi = mid - 1;
  }
  return lo;
}

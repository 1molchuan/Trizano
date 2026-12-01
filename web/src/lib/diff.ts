// Git patches as files, hunks and lines, for the diff pane and the timeline.

import { FileChangeKind, ToolStatus, type FileChange, type Item } from "@molchuan/proto/node/v1/item";

import { changesOf } from "~/lib/workLog";

export interface DiffLine {
  kind: "add" | "del" | "ctx";
  old?: number;
  new?: number;
  text: string;
  /** The patch marked the line "\ No newline at end of file". */
  noNewline?: true;
}
export interface DiffHunk {
  header: string;
  lines: DiffLine[];
  /** The hunk as the patch wrote it, with its "\ No newline at end of file" lines. */
  raw: string;
}
export interface DiffFile {
  path: string;
  fromPath?: string;
  change: "modified" | "added" | "deleted" | "renamed";
  /** The lines before the file's first hunk as the patch wrote them: names, modes, renames. */
  header: string;
  binary: boolean;
  hunks: DiffHunk[];
  adds: number;
  dels: number;
}

/**
 * Splits a patch into files. Takes git's "diff --git" sections, combined
 * "diff --cc" ones (merges), and bare "--- / +++" sections as agents write
 * them. A hunk's lines are counted off its header, so a deleted line that
 * reads "-- x" is never taken for a file header.
 */
export function parsePatch(patch: string): DiffFile[] {
  const files: DiffFile[] = [];
  let file: DiffFile | undefined;
  let hunk: DiffHunk | undefined;
  // A combined diff has one sign column per parent and no usable counts.
  let combined = false;
  let oldLine = 0;
  let newLine = 0;
  let oldLeft = 0;
  let newLeft = 0;

  const start = (path: string, isCombined = false) => {
    file = { path, change: "modified", header: "", binary: false, hunks: [], adds: 0, dels: 0 };
    files.push(file);
    hunk = undefined;
    combined = isCombined;
  };
  const inHunk = (line: string) => (combined ? /^[ +-]{2}/.test(line) : oldLeft > 0 || newLeft > 0);

  for (const line of patch.split("\n")) {
    // "\ No newline at end of file" belongs to the line before it, which may be the hunk's last.
    if (hunk && (inHunk(line) || line.startsWith("\\"))) {
      hunk.raw += `${line}\n`;
      if (line.startsWith("\\")) {
        const last = hunk.lines.at(-1);
        if (last) last.noNewline = true;
        continue;
      }
      const width = combined ? 2 : 1;
      const signs = line.slice(0, width);
      const text = line.slice(width);
      if (signs.includes("+")) {
        hunk.lines.push({ kind: "add", new: newLine++, text });
        newLeft--;
        file!.adds++;
      } else if (signs.includes("-")) {
        hunk.lines.push({ kind: "del", old: oldLine++, text });
        oldLeft--;
        file!.dels++;
      } else {
        hunk.lines.push({ kind: "ctx", old: oldLine++, new: newLine++, text });
        oldLeft--;
        newLeft--;
      }
      continue;
    }
    if (line.startsWith("diff --git ")) {
      start(gitHeaderPath(line.slice("diff --git ".length)));
    } else if (line.startsWith("diff --cc ") || line.startsWith("diff --combined ")) {
      start(unquote(line.slice(line.indexOf(" ", 5) + 1)), true);
    } else if (line.startsWith("--- ") && (!file || file.hunks.length > 0)) {
      // A bare section: no "diff --git" line opened it.
      start(stripPrefix(unquote(trimTab(line.slice(4)))));
      if (line === "--- /dev/null") file!.change = "added";
    } else if (!file) {
      continue;
    } else if (line.startsWith("@@")) {
      // A header without both spans opens no hunk: its lines are not counted off it.
      const spans = hunkSpans(line);
      if (!spans) {
        hunk = undefined;
        continue;
      }
      const [from, to] = spans;
      [oldLine, oldLeft, newLine, newLeft] = [from.start, from.count, to.start, to.count];
      hunk = { header: line, lines: [], raw: `${line}\n` };
      file.hunks.push(hunk);
    } else if (line.startsWith("new file mode")) {
      file.change = "added";
    } else if (line.startsWith("deleted file mode")) {
      file.change = "deleted";
    } else if (line.startsWith("rename from ")) {
      file.change = "renamed";
      file.fromPath = unquote(line.slice("rename from ".length));
    } else if (line.startsWith("rename to ")) {
      file.path = unquote(line.slice("rename to ".length));
    } else if (line.startsWith("Binary files ") || line === "GIT binary patch") {
      file.binary = true;
    } else if (line === "--- /dev/null") {
      file.change = "added";
    } else if (line === "+++ /dev/null") {
      file.change = "deleted";
    } else if (line.startsWith("+++ ") && file.change !== "renamed") {
      file.path = stripPrefix(unquote(trimTab(line.slice(4))));
    }
    if (line && file!.hunks.length === 0) file!.header += `${line}\n`;
  }
  return files;
}

/** A git patch's sections, one per file: "diff --git", or "diff --cc" and "diff --combined" of a merge. */
export function patchSections(patch: string): string[] {
  return patch.split(/^(?=diff --(?:git|cc|combined) )/m).filter(Boolean);
}

type Span = { start: number; count: number };

/** "@@ -12,3 +12,4 @@ f()" → its old and new spans; undefined when either is missing or not numbers. */
function hunkSpans(header: string): [Span, Span] | undefined {
  const spans = /^@+ (.*?) @+/.exec(header)?.[1]?.split(" ") ?? [];
  const from = range(spans.find((s) => s.startsWith("-")));
  const to = range(spans.findLast((s) => s.startsWith("+")));
  return from && to ? [from, to] : undefined;
}

/** "-12,3" → line 12, 3 lines; a missing count means one line. */
function range(span: string | undefined): Span | undefined {
  const m = span && /^[-+](\d+)(?:,(\d+))?$/.exec(span);
  return m ? { start: Number(m[1]), count: m[2] === undefined ? 1 : Number(m[2]) } : undefined;
}

/** "a/x b/x": both halves name the same path unless renamed, and then "rename to" names it. */
function gitHeaderPath(rest: string): string {
  if (rest.startsWith('"')) return stripPrefix(unquote(rest.slice(0, rest.indexOf('" ') + 1)));
  return rest.slice(2, 2 + (rest.length - 5) / 2);
}

/** git appends a tab to ---/+++ names holding a space. */
function trimTab(s: string): string {
  return s.endsWith("\t") ? s.slice(0, -1) : s;
}

function stripPrefix(path: string): string {
  return path.startsWith("a/") || path.startsWith("b/") ? path.slice(2) : path;
}

const ESCAPES: Record<string, number> = { n: 10, t: 9, r: 13, a: 7, b: 8, f: 12, v: 11, '"': 34, "\\": 92 };

/** git C-quotes a name holding control characters, quotes or backslashes, other bytes as octal. */
function unquote(s: string): string {
  if (!s.startsWith('"')) return s;
  const bytes: number[] = [];
  for (let i = 1; i < s.length - 1; i++) {
    if (s[i] !== "\\") bytes.push(...new TextEncoder().encode(s[i]));
    else if (/[0-7]/.test(s[i + 1]!)) {
      bytes.push(parseInt(s.slice(i + 1, i + 4), 8));
      i += 3;
    } else bytes.push(ESCAPES[s[++i]!]!);
  }
  return new TextDecoder().decode(new Uint8Array(bytes));
}

/** Side-by-side rows: context on both sides, each run of deletions paired in order with the additions after it. */
export function splitRows(h: DiffHunk): { left?: DiffLine; right?: DiffLine }[] {
  const rows: { left?: DiffLine; right?: DiffLine }[] = [];
  let dels: DiffLine[] = [];
  let adds: DiffLine[] = [];
  const flush = () => {
    for (let i = 0; i < Math.max(dels.length, adds.length); i++) rows.push({ left: dels[i], right: adds[i] });
    dels = [];
    adds = [];
  };
  for (const line of h.lines) {
    if (line.kind === "ctx") {
      flush();
      rows.push({ left: line, right: line });
    } else if (line.kind === "del") {
      if (adds.length > 0) flush();
      dels.push(line);
    } else {
      adds.push(line);
    }
  }
  flush();
  return rows;
}

const SIGN = { add: "+", del: "-", ctx: " " } as const;
const NO_NEWLINE = "\n\\ No newline at end of file";

/**
 * One hunk of a file as a patch for `git apply --cached` (or `-R`): the file's
 * header and the hunk, both as git wrote them.
 */
export function hunkPatch(file: DiffFile, hunk: DiffHunk): string {
  return file.header + hunk.raw;
}

/**
 * The session's own changes as one patch, one section per path holding the
 * hunks of all its FileChanges in order. A path the session created counts
 * as added, one it deleted last as deleted.
 */
export function sessionPatch(items: Item[]): string {
  const byPath = new Map<string, { kinds: FileChangeKind[]; hunks: DiffHunk[] }>();
  for (const it of items) {
    // A failed or canceled edit changed nothing.
    if (it.body.case !== "tool" || it.body.value.status === ToolStatus.FAILED || it.body.value.status === ToolStatus.CANCELED) continue;
    for (const c of changesOf(it.body.value)) {
      const entry = byPath.get(c.path) ?? { kinds: [], hunks: [] };
      entry.kinds.push(c.kind);
      entry.hunks.push(...parsePatch(patchOf(c)).flatMap((f) => f.hunks));
      byPath.set(c.path, entry);
    }
  }
  return [...byPath]
    .map(([path, { kinds, hunks }]) => {
      const from = kinds[0] === FileChangeKind.ADD ? "/dev/null" : `a/${path}`;
      const to = kinds.at(-1) === FileChangeKind.DELETE ? "/dev/null" : `b/${path}`;
      const body = hunks
        .map((h) => [h.header, ...h.lines.map((l) => SIGN[l.kind] + l.text + (l.noNewline ? NO_NEWLINE : ""))].join("\n"))
        .join("\n");
      return `diff --git a/${path} b/${path}\n--- ${from}\n+++ ${to}\n${body}\n`;
    })
    .join("");
}

/**
 * A FileChange as a bare section. Some agents give hunks without file headers,
 * and an added file's content instead of a diff. Only how it starts tells
 * them apart: the content of a file may hold lines that read like headers.
 */
export function patchOf(c: FileChange): string {
  const diff = c.unifiedDiff;
  if (diff === "") return "";
  if (/^(---|diff) /.test(diff)) return diff;
  if (diff.startsWith("@@ ")) return `--- a/${c.path}\n+++ b/${c.path}\n${diff}`;
  const lines = diff.replace(/\n$/, "").split("\n");
  return `--- /dev/null\n+++ b/${c.path}\n@@ -0,0 +1,${lines.length} @@\n${lines.map((l) => `+${l}`).join("\n")}\n`;
}

/** The annotation a line of the diff pane adds names it "diff:<path as shown>:<line>". */
export function diffAnnotationId(path: string, line: number): string {
  return `diff:${path}:${line}`;
}

/** The path and line a diff pane annotation names; undefined for one of the timeline. */
export function diffAnnotationLine(id: string): { path: string; line: number } | undefined {
  const m = /^diff:(.+):(\d+)$/.exec(id);
  return m ? { path: m[1]!, line: Number(m[2]) } : undefined;
}

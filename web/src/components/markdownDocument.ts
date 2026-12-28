// What a Markdown file shown as a document needs beyond a message: the
// source line of each block, for scrolling along with the editor, and
// anchors on its headings.

import type { Options } from "react-markdown";

interface HastNode {
  type: string;
  tagName?: string;
  value?: string;
  properties?: Record<string, unknown>;
  children?: HastNode[];
  position?: { start: { line: number } };
}

/** What ids in rendered markdown start with, as remark-rehype has it for footnotes. */
const ID_PREFIX = "user-content-";

const LINED = new Set(["p", "h1", "h2", "h3", "h4", "h5", "h6", "li", "pre", "tr", "hr"]);
const HEADING_RE = /^h[1-6]$/;

const textOf = (node: HastNode): string => node.value ?? (node.children ?? []).map(textOf).join("");

/** The anchor GitHub gives a heading. */
export function headingSlug(text: string): string {
  return text
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}\p{Pc}\- ]/gu, "")
    .replace(/ /g, "-");
}

function rehypeDocument() {
  return (tree: unknown) => {
    const taken = new Set<string>();
    const visit = (node: HastNode) => {
      const tag = node.tagName;
      if (tag) {
        const props = (node.properties ??= {});
        const math = Array.isArray(props.className) && props.className.includes("math-display");
        if (node.position && (LINED.has(tag) || math)) props.dataLine = node.position.start.line;
        if (HEADING_RE.test(tag) && !props.id) {
          const base = headingSlug(textOf(node));
          let slug = base;
          for (let n = 1; taken.has(slug); n++) slug = `${base}-${n}`;
          taken.add(slug);
          props.id = ID_PREFIX + slug;
        }
      }
      node.children?.forEach(visit);
    };
    visit(tree as HastNode);
  };
}

export const documentPlugin = rehypeDocument as NonNullable<Options["rehypePlugins"]>[number];

/** The element a link to hash leads to within the rendered markdown root. */
export function anchorTarget(root: Element, hash: string): Element | null {
  let id = hash;
  try {
    id = decodeURIComponent(hash);
  } catch {
    // Not percent-encoded: taken as written.
  }
  const find = (value: string) => root.querySelector(`[id="${CSS.escape(value)}"]`);
  return find(id) ?? find(ID_PREFIX + id) ?? find(ID_PREFIX + id.toLowerCase());
}

/** Front matter as a YAML block, on the same lines. */
function frontMatter(lines: string[]): string[] {
  if (lines[0]?.trimEnd() !== "---" || !/^[\w-]+\s*:/.test(lines[1] ?? "")) return lines;
  const end = lines.findIndex((l, i) => i > 0 && /^(?:---|\.\.\.)\s*$/.test(l));
  return end < 0 ? lines : lines.with(0, "```yaml").with(end, "```");
}

/** Blanks the import and export statements of MDX between its blocks. */
function withoutEsm(lines: string[]): string[] {
  const out: string[] = [];
  let fence = "";
  let esm = false;
  let afterBlank = true;
  for (const line of lines) {
    const mark = /^\s*(`{3,}|~{3,})/.exec(line)?.[1];
    if (fence) {
      if (mark?.startsWith(fence) && line.trim() === mark) fence = "";
    } else if (!esm && mark) fence = mark;
    else if (line.trim() === "") esm = false;
    else if (afterBlank && /^(?:import|export)\s/.test(line)) esm = true;
    out.push(esm ? "" : line);
    // Statements follow one another without a blank line.
    afterBlank = line.trim() === "";
  }
  return out;
}

/** The markdown of a file as the preview renders it, each line where the file has it. */
export function documentText(path: string, text: string): string {
  const lines = frontMatter(text.split(/\r?\n/));
  return (/\.mdx$/i.test(path) ? withoutEsm(lines) : lines).join("\n");
}

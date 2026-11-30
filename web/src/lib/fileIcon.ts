// A file's icon and highlighting language, both read from its name. The icons
// are the four Claude Desktop's file tree uses (research2/desktop-panes.md §6.4).

import { CodeXmlIcon, FileIcon, FileImageIcon, FilePenLineIcon, type LucideIcon } from "lucide-react";

const IMAGE = new Set(["png", "jpg", "jpeg", "gif", "webp", "avif", "svg", "ico", "bmp", "tif", "tiff", "heic", "heif"]);
const MARKDOWN = new Set(["md", "markdown", "mdx"]);
const CODE = new Set(
  (
    "go mod sum ts tsx mts cts js jsx mjs cjs json jsonc json5 yaml yml toml ini conf cfg env proto kt kts java scala groovy gradle " +
    "py rb php pl lua r swift m mm dart rs zig c h cc cpp cxx hpp hh cs fs ex exs erl hs ml clj sh bash zsh fish ps1 bat " +
    "css scss sass less html htm xml xsl vue svelte astro sql graphql gql tf hcl nix lock dockerfile makefile cmake vim"
  ).split(" "),
);

/** Files known by their whole name. */
const NAMED: Record<string, string> = {
  makefile: "makefile",
  gnumakefile: "makefile",
  dockerfile: "dockerfile",
  containerfile: "dockerfile",
  justfile: "just",
  ".bashrc": "bash",
  ".zshrc": "zsh",
  ".env": "dotenv",
};

/** Extensions Shiki knows under another name. */
const ALIASES: Record<string, string> = {
  h: "c",
  hh: "cpp",
  hpp: "cpp",
  cc: "cpp",
  cxx: "cpp",
  mts: "typescript",
  cts: "typescript",
  htm: "html",
  conf: "ini",
  cfg: "ini",
  gql: "graphql",
  svg: "xml",
};

function nameOf(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1).toLowerCase();
}

function extOf(path: string): string {
  const name = nameOf(path);
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(dot + 1) : "";
}

export function isMarkdown(path: string): boolean {
  return MARKDOWN.has(extOf(path));
}

export function isImagePath(path: string): boolean {
  const clean = (path.split(/[?#]/, 1)[0] ?? "").replace(/\\/g, "/");
  return IMAGE.has(extOf(clean));
}

export function fileIcon(path: string): LucideIcon {
  const ext = extOf(path);
  if (IMAGE.has(ext)) return FileImageIcon;
  if (MARKDOWN.has(ext)) return FilePenLineIcon;
  if (CODE.has(ext)) return CodeXmlIcon;
  return FileIcon;
}

/** The Shiki language id the name suggests; highlight.ts falls back to plain text for one Shiki does not know. */
export function langOf(path: string): string | undefined {
  const name = nameOf(path);
  if (name in NAMED) return NAMED[name];
  const ext = extOf(path);
  return ext === "" ? undefined : (ALIASES[ext] ?? ext);
}

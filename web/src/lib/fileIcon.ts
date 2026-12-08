// A file's Seti icon and highlighting language, both read from its name.
// Seti font and icon theme come from microsoft/vscode extensions/theme-seti (MIT, web/LICENSE-seti).

import { createElement, type ComponentType, type CSSProperties } from "react";

import "~/assets/seti/seti.css";
import setiTheme from "~/assets/seti/vs-seti-icon-theme.json";
import { cn } from "~/lib/utils";

const IMAGE = new Set(["png", "jpg", "jpeg", "gif", "webp", "avif", "svg", "ico", "bmp", "tif", "tiff", "heic", "heif"]);
const MARKDOWN = new Set(["md", "markdown", "mdx"]);

/** Files known by their whole name. Ignore lists have no Shiki grammar; ini colors their comments. */
const NAMED: Record<string, string> = {
  makefile: "makefile",
  gnumakefile: "makefile",
  "cmakelists.txt": "cmake",
  dockerfile: "dockerfile",
  containerfile: "dockerfile",
  justfile: "just",
  jenkinsfile: "groovy",
  gemfile: "ruby",
  rakefile: "ruby",
  vagrantfile: "ruby",
  codeowners: "codeowners",
  ".bashrc": "bash",
  ".bash_profile": "bash",
  ".profile": "bash",
  ".zshrc": "zsh",
  ".zprofile": "zsh",
  ".vimrc": "viml",
  ".env": "dotenv",
  ".gitconfig": "ini",
  ".gitmodules": "ini",
  ".gitattributes": "ini",
  ".gitignore": "ini",
  ".dockerignore": "ini",
  ".editorconfig": "ini",
  ".npmrc": "ini",
  ".babelrc": "json",
  ".prettierrc": "json",
  commit_editmsg: "git-commit",
  merge_msg: "git-commit",
  tag_editmsg: "git-commit",
  "git-rebase-todo": "git-rebase",
  "nginx.conf": "nginx",
};

/** Files known by their parent directory and name. */
const NAMED_IN_DIR: Record<string, string> = {
  ".git/config": "ini",
  ".ssh/config": "ssh-config",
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
  service: "systemd",
  timer: "systemd",
  gql: "graphql",
  svg: "xml",
  star: "python",
};

/** Shiki language ids whose VS Code Seti languageIds key differs. */
const SHIKI_TO_SETI_LANG: Record<string, string> = {
  ts: "typescript",
  tsx: "typescriptreact",
  js: "javascript",
  mjs: "javascript",
  cjs: "javascript",
  jsx: "javascriptreact",
  py: "python",
  rs: "rust",
  rb: "ruby",
  cs: "csharp",
  fs: "fsharp",
  md: "markdown",
  mdx: "markdown",
  yml: "yaml",
  sh: "shellscript",
  bash: "shellscript",
  zsh: "shellscript",
  fish: "shellscript",
  ps1: "powershell",
  kt: "kotlin",
  kts: "kotlin",
  pl: "perl",
  ex: "elixir",
  exs: "elixir",
  hs: "haskell",
  clj: "clojure",
  tf: "terraform",
  hcl: "terraform",
  ml: "ocaml",
  ini: "properties",
  viml: "properties",
};

const IGNORE_FILES = new Set([".gitignore", ".dockerignore", ".npmignore", ".eslintignore", ".prettierignore", ".cursorignore"]);
const DOCKER_COMPOSE = /^(?:docker-)?compose(?:\.[^/]+)?\.ya?ml$/;

interface SetiTable {
  file: string;
  fileNames: Record<string, string>;
  fileExtensions: Record<string, string>;
  languageIds: Record<string, string>;
}

interface SetiThemeJson extends SetiTable {
  iconDefinitions: Record<string, { fontCharacter: string; fontColor?: string }>;
  light: SetiTable;
}

const SETI = setiTheme as SetiThemeJson;

export interface SetiIcon {
  id: string;
  glyph: string;
  color: string | undefined;
}

export type FileIconComponent = ComponentType<{ className?: string }>;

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

export function isPdf(path: string): boolean {
  return extOf(path) === "pdf";
}

export function isDocx(path: string): boolean {
  return extOf(path) === "docx";
}

export function isImagePath(path: string): boolean {
  const clean = (path.split(/[?#]/, 1)[0] ?? "").replace(/\\/g, "/");
  return IMAGE.has(extOf(clean));
}

/** The Shiki language id the name suggests; highlight.ts falls back to plain text for one Shiki does not know. */
export function langOf(path: string): string | undefined {
  const name = nameOf(path);
  if (name in NAMED) return NAMED[name];
  const inDir = path.toLowerCase().split("/").slice(-2).join("/");
  if (inDir in NAMED_IN_DIR) return NAMED_IN_DIR[inDir];
  if (name.startsWith(".env.")) return "dotenv";
  const ext = extOf(path);
  return ext === "" ? undefined : (ALIASES[ext] ?? ext);
}

function setiLangOf(path: string, name: string): string | undefined {
  if (IGNORE_FILES.has(name)) return "ignore";
  if (DOCKER_COMPOSE.test(name)) return "dockercompose";
  const lang = langOf(path);
  return lang === undefined ? undefined : (SHIKI_TO_SETI_LANG[lang] ?? lang);
}

function lookupSetiId(path: string, table: SetiTable, fallback?: SetiTable): string {
  const name = nameOf(path);
  const byName = table.fileNames[name] ?? fallback?.fileNames[name];
  if (byName) return byName;
  for (let i = name.indexOf("."); i !== -1; i = name.indexOf(".", i + 1)) {
    const ext = name.slice(i + 1);
    const byExt = table.fileExtensions[ext] ?? fallback?.fileExtensions[ext];
    if (byExt) return byExt;
  }
  const lang = setiLangOf(path, name);
  if (lang) {
    const byLang = table.languageIds[lang] ?? fallback?.languageIds[lang];
    if (byLang) return byLang;
  }
  return table.file;
}

/** Resolves the Seti icon id, glyph character, and hex color for path under dark or light theme. */
export function setiIconOf(path: string, theme: "dark" | "light" = "dark"): SetiIcon {
  const id = theme === "light" ? lookupSetiId(path, SETI.light, SETI) : lookupSetiId(path, SETI);
  const def = SETI.iconDefinitions[id]!;
  return {
    id,
    glyph: String.fromCodePoint(parseInt(def.fontCharacter.slice(1), 16)),
    color: def.fontColor,
  };
}

const iconComponents = new Map<string, FileIconComponent>();

export function fileIcon(path: string): FileIconComponent {
  const dark = setiIconOf(path, "dark");
  const light = setiIconOf(path, "light");
  const key = `${dark.id}:${light.id}`;
  let Comp = iconComponents.get(key);
  if (!Comp) {
    const style = {
      "--seti-dark": dark.color ?? "currentColor",
      "--seti-light": light.color ?? "currentColor",
    } as CSSProperties;
    Comp = function SetiFileIcon({ className }) {
      return createElement("span", { "aria-hidden": true, className: cn("seti-icon", className), style }, dark.glyph);
    };
    iconComponents.set(key, Comp);
  }
  return Comp;
}

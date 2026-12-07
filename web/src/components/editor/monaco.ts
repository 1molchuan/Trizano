// Monaco bootstrap (loaded lazily inside the editor chunk): sets up the slim
// editor worker, connects the shared Shiki highlighter via @shikijs/monaco,
// loads Monaco language configurations on demand, and keeps themes in sync
// with index.css CSS variables.

import { textmateThemeToMonacoTheme } from "@shikijs/monaco";
import type { BundledLanguage, Highlighter } from "shiki";
import { EncodedTokenMetadata, INITIAL, type StateStack } from "shiki/textmate";

import EditorWorker from "monaco-esm/editor/editor.worker.js?worker";

import { SHIKI_THEMES, sharedHighlighter } from "~/lib/highlight";

import { detectLanguage } from "./language";
import * as monaco from "./monaco-core";
import { buildMonacoTheme, readCssVars } from "./theme";

export { monaco };

self.MonacoEnvironment = {
  getWorker: (_id, label) =>
    label === "json"
      ? import("monaco-esm/language/json/json.worker.js?worker").then((m) => new m.default())
      : new EditorWorker(),
};

const JSON_CONF: monaco.languages.LanguageConfiguration = {
  comments: { lineComment: "//", blockComment: ["/*", "*/"] },
  brackets: [
    ["{", "}"],
    ["[", "]"],
  ],
  autoClosingPairs: [
    { open: "{", close: "}" },
    { open: "[", close: "]" },
    { open: '"', close: '"', notIn: ["string"] },
  ],
  surroundingPairs: [
    { open: "{", close: "}" },
    { open: "[", close: "]" },
    { open: '"', close: '"' },
  ],
};

type ConfLoader = () => Promise<{ conf: monaco.languages.LanguageConfiguration }>;

const MONACO_CONF_LOADERS: Record<string, ConfLoader> = {
  bat: () => import("monaco-esm/languages/definitions/bat/bat.js"),
  clojure: () => import("monaco-esm/languages/definitions/clojure/clojure.js"),
  cpp: () => import("monaco-esm/languages/definitions/cpp/cpp.js"),
  csharp: () => import("monaco-esm/languages/definitions/csharp/csharp.js"),
  css: () => import("monaco-esm/languages/definitions/css/css.js"),
  dart: () => import("monaco-esm/languages/definitions/dart/dart.js"),
  dockerfile: () => import("monaco-esm/languages/definitions/dockerfile/dockerfile.js"),
  elixir: () => import("monaco-esm/languages/definitions/elixir/elixir.js"),
  go: () => import("monaco-esm/languages/definitions/go/go.js"),
  graphql: () => import("monaco-esm/languages/definitions/graphql/graphql.js"),
  hcl: () => import("monaco-esm/languages/definitions/hcl/hcl.js"),
  html: () => import("monaco-esm/languages/definitions/html/html.js"),
  ini: () => import("monaco-esm/languages/definitions/ini/ini.js"),
  java: () => import("monaco-esm/languages/definitions/java/java.js"),
  javascript: () => import("monaco-esm/languages/definitions/javascript/javascript.js"),
  julia: () => import("monaco-esm/languages/definitions/julia/julia.js"),
  kotlin: () => import("monaco-esm/languages/definitions/kotlin/kotlin.js"),
  less: () => import("monaco-esm/languages/definitions/less/less.js"),
  lua: () => import("monaco-esm/languages/definitions/lua/lua.js"),
  markdown: () => import("monaco-esm/languages/definitions/markdown/markdown.js"),
  mdx: () => import("monaco-esm/languages/definitions/mdx/mdx.js"),
  perl: () => import("monaco-esm/languages/definitions/perl/perl.js"),
  php: () => import("monaco-esm/languages/definitions/php/php.js"),
  powershell: () => import("monaco-esm/languages/definitions/powershell/powershell.js"),
  protobuf: () => import("monaco-esm/languages/definitions/protobuf/protobuf.js"),
  python: () => import("monaco-esm/languages/definitions/python/python.js"),
  r: () => import("monaco-esm/languages/definitions/r/r.js"),
  ruby: () => import("monaco-esm/languages/definitions/ruby/ruby.js"),
  rust: () => import("monaco-esm/languages/definitions/rust/rust.js"),
  scala: () => import("monaco-esm/languages/definitions/scala/scala.js"),
  scss: () => import("monaco-esm/languages/definitions/scss/scss.js"),
  shell: () => import("monaco-esm/languages/definitions/shell/shell.js"),
  sql: () => import("monaco-esm/languages/definitions/sql/sql.js"),
  swift: () => import("monaco-esm/languages/definitions/swift/swift.js"),
  typescript: () => import("monaco-esm/languages/definitions/typescript/typescript.js"),
  xml: () => import("monaco-esm/languages/definitions/xml/xml.js"),
  yaml: () => import("monaco-esm/languages/definitions/yaml/yaml.js"),
};

/** Maps Shiki language ids to the Monaco definition directory providing brackets/comments/indentation. */
const SHIKI_TO_MONACO_CONF: Record<string, string> = {
  ts: "typescript",
  tsx: "typescript",
  typescript: "typescript",
  js: "javascript",
  jsx: "javascript",
  mjs: "javascript",
  cjs: "javascript",
  javascript: "javascript",
  go: "go",
  rs: "rust",
  rust: "rust",
  py: "python",
  python: "python",
  c: "cpp",
  cpp: "cpp",
  cs: "csharp",
  csharp: "csharp",
  java: "java",
  kt: "kotlin",
  kts: "kotlin",
  kotlin: "kotlin",
  scala: "scala",
  swift: "swift",
  dart: "dart",
  rb: "ruby",
  ruby: "ruby",
  php: "php",
  lua: "lua",
  pl: "perl",
  perl: "perl",
  r: "r",
  ex: "elixir",
  exs: "elixir",
  elixir: "elixir",
  clj: "clojure",
  clojure: "clojure",
  julia: "julia",
  css: "css",
  scss: "scss",
  less: "less",
  html: "html",
  vue: "html",
  svelte: "html",
  astro: "html",
  xml: "xml",
  md: "markdown",
  markdown: "markdown",
  mdx: "mdx",
  yaml: "yaml",
  yml: "yaml",
  ini: "ini",
  toml: "ini",
  dotenv: "ini",
  sh: "shell",
  bash: "shell",
  zsh: "shell",
  fish: "shell",
  shell: "shell",
  sql: "sql",
  graphql: "graphql",
  proto: "protobuf",
  protobuf: "protobuf",
  dockerfile: "dockerfile",
  hcl: "hcl",
  tf: "hcl",
  ps1: "powershell",
  powershell: "powershell",
  bat: "bat",
};

const JSON_LANGS = new Set(["json", "jsonc", "json5"]);
/** Matches @shikijs/monaco's default line-length cap so minified lines skip TextMate tokenization. */
const TOKENIZE_MAX_LINE_LENGTH = 20_000;
/** Matches @shikijs/monaco's default per-line budget so pathological grammars cannot stall the main thread. */
const TOKENIZE_TIME_LIMIT_MS = 500;

class TokenizerState implements monaco.languages.IState {
  constructor(readonly ruleStack: StateStack) {}
  clone() {
    return new TokenizerState(this.ruleStack);
  }
  equals(other: monaco.languages.IState) {
    return other instanceof TokenizerState && this.ruleStack.equals(other.ruleStack);
  }
}

function normalizeColor(color: string): string {
  const raw = (color.charCodeAt(0) === 35 ? color.slice(1) : color).toLowerCase();
  return raw.length === 3 || raw.length === 4 ? raw.replace(/./g, (c) => c + c) : raw;
}

/** Matches @shikijs/vscode-textmate FontStyle bitmask values (ambient const enum unavailable under isolatedModules). */
const FONT_STYLE_BITS = [
  [1, "italic"],
  [2, "bold"],
  [4, "underline"],
  [8, "strikethrough"],
] as const;

function fontStyleBits(style: number): string {
  if (style <= 0) return "";
  const parts: string[] = [];
  for (const [bit, name] of FONT_STYLE_BITS) if (style & bit) parts.push(name);
  return parts.join(" ");
}

const baseShikiThemes: Partial<Record<string, monaco.editor.IStandaloneThemeData>> = {};
const registeredLangs = new Set<string>(["plaintext"]);
const pendingLangs = new Map<string, Promise<string>>();
const tokenProviders = new Map<string, { dispose(): void }>();
const langConfigs = new Map<string, { dispose(): void }>();
const colorMap: string[] = [];
const colorStyleToScopeMap = new Map<string, string>();

let activeHighlighter: Highlighter | undefined;
let readyPromise: Promise<Highlighter> | undefined;
let jsonSchemaPromise: Promise<void> | undefined;
let themeObserverStarted = false;

function currentThemeId(): string {
  return document.documentElement.classList.contains("dark") ? SHIKI_THEMES.dark : SHIKI_THEMES.light;
}

/** Rebuilds both Monaco themes from index.css variables and activates the current dark/light theme. */
export function syncMonacoTheme() {
  const vars = readCssVars();
  for (const id of Object.values(SHIKI_THEMES)) {
    const base = baseShikiThemes[id];
    if (base) monaco.editor.defineTheme(id, buildMonacoTheme(base, vars));
  }
  const themeId = currentThemeId();
  if (activeHighlighter) {
    const ret = activeHighlighter.setTheme(themeId);
    colorMap.length = ret.colorMap.length;
    for (let i = 0; i < ret.colorMap.length; i++) colorMap[i] = ret.colorMap[i]!;
    colorStyleToScopeMap.clear();
    for (const rule of baseShikiThemes[themeId]?.rules ?? []) {
      if (!rule.foreground) continue;
      const key = rule.fontStyle ? `${rule.foreground}|${rule.fontStyle}` : rule.foreground;
      if (!colorStyleToScopeMap.has(key)) colorStyleToScopeMap.set(key, rule.token);
    }
  }
  monaco.editor.setTheme(themeId);
}

/** Registers a Shiki tokens provider for a single language, disposing any replaced registration. */
function registerShikiTokens(highlighter: Highlighter, lang: string) {
  tokenProviders.get(lang)?.dispose();
  tokenProviders.set(
    lang,
    monaco.languages.setTokensProvider(lang, {
      getInitialState: () => new TokenizerState(INITIAL),
      tokenize(line, state) {
        if (line.length >= TOKENIZE_MAX_LINE_LENGTH) {
          return { endState: state, tokens: [{ startIndex: 0, scopes: "" }] };
        }
        const result = highlighter
          .getLanguage(lang)
          .tokenizeLine2(line, (state as TokenizerState).ruleStack, TOKENIZE_TIME_LIMIT_MS);
        const tokens: monaco.languages.IToken[] = [];
        for (let j = 0; j < result.tokens.length; j += 2) {
          const startIndex = result.tokens[j]!;
          const metadata = result.tokens[j + 1]!;
          const color = normalizeColor(colorMap[EncodedTokenMetadata.getForeground(metadata)] ?? "");
          const fontStyle = fontStyleBits(EncodedTokenMetadata.getFontStyle(metadata));
          const key = fontStyle ? `${color}|${fontStyle}` : color;
          tokens.push({ startIndex, scopes: color ? (colorStyleToScopeMap.get(key) ?? "") : "" });
        }
        return { endState: new TokenizerState(result.ruleStack), tokens };
      },
    }),
  );
}

/** Initializes the shared Shiki highlighter and theme observer once. */
export function ensureMonacoReady(): Promise<Highlighter> {
  readyPromise ??= sharedHighlighter()
    .then((highlighter) => {
      activeHighlighter = highlighter;
      for (const id of Object.values(SHIKI_THEMES)) {
        baseShikiThemes[id] = textmateThemeToMonacoTheme(
          highlighter.getTheme(id),
        ) as unknown as monaco.editor.IStandaloneThemeData;
      }
      syncMonacoTheme();
      if (!themeObserverStarted) {
        themeObserverStarted = true;
        new MutationObserver(() => syncMonacoTheme()).observe(document.documentElement, {
          attributes: true,
          attributeFilter: ["class", "data-theme", "style"],
        });
      }
      return highlighter;
    })
    .catch((err: unknown) => {
      readyPromise = undefined;
      throw err;
    });
  return readyPromise;
}

async function loadConf(langId: string): Promise<monaco.languages.LanguageConfiguration | undefined> {
  if (JSON_LANGS.has(langId)) return JSON_CONF;
  const monacoName = SHIKI_TO_MONACO_CONF[langId];
  const loader = monacoName ? MONACO_CONF_LOADERS[monacoName] : undefined;
  return loader ? (await loader()).conf : undefined;
}

/** Loads a specific Shiki language grammar and Monaco language configuration on demand. */
export async function ensureLanguageId(langId: string): Promise<string> {
  const candidate = langId.trim().toLowerCase();
  if (!candidate || candidate === "plaintext") return "plaintext";
  const shiki = await import("shiki");
  if (!Object.hasOwn(shiki.bundledLanguages, candidate)) return "plaintext";
  if (registeredLangs.has(candidate)) return candidate;

  let inflight = pendingLangs.get(candidate);
  if (!inflight) {
    inflight = (async () => {
      const highlighter = await ensureMonacoReady();
      monaco.languages.register({ id: candidate });
      const [, conf] = await Promise.all([
        highlighter.loadLanguage(candidate as BundledLanguage),
        loadConf(candidate),
      ]);
      if (conf) {
        langConfigs.get(candidate)?.dispose();
        langConfigs.set(candidate, monaco.languages.setLanguageConfiguration(candidate, conf));
      }
      registerShikiTokens(highlighter, candidate);
      registeredLangs.add(candidate);
      return candidate;
    })().finally(() => {
      pendingLangs.delete(candidate);
    });
    pendingLangs.set(candidate, inflight);
  }
  return inflight;
}

/** Lazily loads Monaco's JSON language service and binds a JSON Schema to uri without eagerly pulling json.worker. */
export function ensureJsonSchema(uri: string, schema: Record<string, unknown>): Promise<void> {
  jsonSchemaPromise ??= (async () => {
    const alreadyActive = registeredLangs.has("json");
    const { jsonDefaults } = await import("monaco-esm/language/json/monaco.contribution.js");
    jsonDefaults.setModeConfiguration({ ...jsonDefaults.modeConfiguration, tokens: false });
    jsonDefaults.setDiagnosticsOptions({
      validate: true,
      allowComments: false,
      comments: "error",
      trailingCommas: "error",
      schemaValidation: "error",
      enableSchemaRequest: false,
      schemas: [{ uri: "trizano-settings://schema.json", fileMatch: [uri], schema }],
    });
    if (alreadyActive) {
      const { setupMode } = await import("monaco-esm/languages/features/json/jsonMode.js");
      setupMode(jsonDefaults);
    }
  })().catch((err: unknown) => {
    jsonSchemaPromise = undefined;
    throw err;
  });
  return jsonSchemaPromise;
}

/** Resolves the file's Shiki language id (path first, then shebang), lazily loading its grammar and Monaco configuration. */
export async function ensureLanguage(path: string, plainOnly = false, firstLine?: string): Promise<string> {
  if (plainOnly) return "plaintext";
  const candidate = detectLanguage(path, firstLine);
  return candidate ? ensureLanguageId(candidate) : "plaintext";
}

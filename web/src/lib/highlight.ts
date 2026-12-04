// Syntax highlighting with Shiki, loaded on first use with each language in a
// chunk of its own. Lines come back as HTML whose spans carry both themes'
// colors as --shiki-light/--shiki-dark; index.css picks one under .shiki.

import { useEffect, useMemo, useRef, useState } from "react";
import type { Highlighter } from "shiki";

export const SHIKI_THEMES = { light: "github-light", dark: "github-dark-dimmed" } as const;
/** Code that keeps changing (a streaming reply) is highlighted again at most this often. */
const STREAM_THROTTLE_MS = 100;

let highlighter: Promise<Highlighter> | undefined;

const ESCAPES: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };

export function escapeHtml(text: string): string {
  return text.replace(/[&<>"]/g, (c) => ESCAPES[c]!);
}

export interface HighlightToken {
  text: string;
  style: string;
}

function plainLine(line: string): HighlightToken[] {
  return line ? [{ text: line, style: "" }] : [];
}

function plainTokens(code: string): HighlightToken[][] {
  return code.split("\n").map(plainLine);
}

/** Renders a line's Shiki tokens as HTML spans (unstyled tokens stay escaped plain text). */
export function renderTokens(tokens: readonly HighlightToken[]): string {
  return tokens
    .map((t) => (t.style ? `<span style="${t.style}">${escapeHtml(t.text)}</span>` : escapeHtml(t.text)))
    .join("");
}

/** The highlighter, created once; one that failed to start is created afresh next time. */
function getHighlighter(shiki: typeof import("shiki")): Promise<Highlighter> {
  highlighter ??= shiki.createHighlighter({ themes: Object.values(SHIKI_THEMES), langs: [] }).catch((err: unknown) => {
    highlighter = undefined;
    throw err;
  });
  return highlighter;
}

/** Shared Shiki highlighter reused by the Monaco editor. */
export async function sharedHighlighter(): Promise<Highlighter> {
  return getHighlighter(await import("shiki"));
}

/** One token list per line of code; plain unstyled tokens for a language Shiki does not know. */
export async function highlightTokens(code: string, lang: string | undefined): Promise<HighlightToken[][]> {
  const name = lang?.trim().toLowerCase();
  if (!name) return plainTokens(code);
  const shiki = await import("shiki");
  if (!Object.hasOwn(shiki.bundledLanguages, name)) return plainTokens(code);
  const language = name as keyof typeof shiki.bundledLanguages;
  const h = await getHighlighter(shiki);
  await h.loadLanguage(language);
  const { tokens } = h.codeToTokens(code, { lang: language, themes: SHIKI_THEMES, defaultColor: false });
  return tokens.map((line) =>
    line.map((t) => ({
      text: t.content,
      style: Object.entries(t.htmlStyle ?? {})
        .map(([k, v]) => `${k}:${v}`)
        .join(";"),
    })),
  );
}

/** One HTML string per line of code; plain escaped lines for a language Shiki does not know. */
export async function highlightLines(code: string, lang: string | undefined): Promise<string[]> {
  return (await highlightTokens(code, lang)).map(renderTokens);
}

/**
 * The lines of code as Shiki tokens, plain at first and highlighted once Shiki
 * is done. While code grows (a streaming reply), lines that did not change keep
 * their colors until the new pass lands, and passes come at most every
 * STREAM_THROTTLE_MS with the latest code last. No lang leaves the code plain,
 * and so does a pass that fails.
 */
export function useHighlightedTokens(code: string, lang: string | undefined): HighlightToken[][] {
  const [done, setDone] = useState<{ lang: string; source: string[]; tokens: HighlightToken[][] }>();
  const lastPass = useRef(0);
  const passes = useRef({ started: 0, shown: 0 });
  useEffect(() => {
    if (!lang) return;
    const pass = () => {
      lastPass.current = Date.now();
      const n = ++passes.current.started;
      highlightTokens(code, lang).then(
        // A pass for code that has grown since still colors the lines it shares; an older one never replaces a newer.
        (tokens) => {
          if (n <= passes.current.shown) return;
          passes.current.shown = n;
          setDone({ lang, source: code.split("\n"), tokens });
        },
        // The code stays as it is drawn; the next change tries again.
        () => undefined,
      );
    };
    const wait = lastPass.current + STREAM_THROTTLE_MS - Date.now();
    if (wait <= 0) {
      pass();
      return;
    }
    const timer = setTimeout(pass, wait);
    return () => clearTimeout(timer);
  }, [code, lang]);
  return useMemo(
    () =>
      code
        .split("\n")
        .map((line, i) => (lang && done?.lang === lang && done.source[i] === line ? done.tokens[i]! : plainLine(line))),
    [code, lang, done],
  );
}

/** The lines of code as HTML; thin wrapper over useHighlightedTokens. */
export function useHighlightedLines(code: string, lang: string | undefined): string[] {
  const tokens = useHighlightedTokens(code, lang);
  return useMemo(() => tokens.map(renderTokens), [tokens]);
}

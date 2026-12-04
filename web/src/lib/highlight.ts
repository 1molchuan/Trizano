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

function plain(code: string): string[] {
  return code.split("\n").map(escapeHtml);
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

/** One HTML string per line of code; plain escaped lines for a language Shiki does not know. */
export async function highlightLines(code: string, lang: string | undefined): Promise<string[]> {
  const name = lang?.trim().toLowerCase();
  if (!name) return plain(code);
  const shiki = await import("shiki");
  if (!Object.hasOwn(shiki.bundledLanguages, name)) return plain(code);
  const language = name as keyof typeof shiki.bundledLanguages;
  const h = await getHighlighter(shiki);
  await h.loadLanguage(language);
  const { tokens } = h.codeToTokens(code, { lang: language, themes: SHIKI_THEMES, defaultColor: false });
  return tokens.map((line) =>
    line
      .map((t) => {
        const style = Object.entries(t.htmlStyle ?? {})
          .map(([k, v]) => `${k}:${v}`)
          .join(";");
        return `<span style="${style}">${escapeHtml(t.content)}</span>`;
      })
      .join(""),
  );
}

/**
 * The lines of code as HTML, plain at first and highlighted once Shiki is
 * done. While code grows (a streaming reply), lines that did not change keep
 * their colors until the new pass lands, and passes come at most every
 * STREAM_THROTTLE_MS with the latest code last. No lang leaves the code plain,
 * and so does a pass that fails.
 */
export function useHighlightedLines(code: string, lang: string | undefined): string[] {
  const [done, setDone] = useState<{ lang: string; source: string[]; html: string[] }>();
  const lastPass = useRef(0);
  const passes = useRef({ started: 0, shown: 0 });
  useEffect(() => {
    if (!lang) return;
    const pass = () => {
      lastPass.current = Date.now();
      const n = ++passes.current.started;
      highlightLines(code, lang).then(
        // A pass for code that has grown since still colors the lines it shares; an older one never replaces a newer.
        (html) => {
          if (n <= passes.current.shown) return;
          passes.current.shown = n;
          setDone({ lang, source: code.split("\n"), html });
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
        .map((line, i) => (lang && done?.lang === lang && done.source[i] === line ? done.html[i]! : escapeHtml(line))),
    [code, lang, done],
  );
}

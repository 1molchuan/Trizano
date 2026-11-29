// Syntax highlighting with Shiki, loaded on first use with each language in a
// chunk of its own. Lines come back as HTML whose spans carry both themes'
// colors as --shiki-light/--shiki-dark; index.css picks one under .shiki.

import { useEffect, useMemo, useState } from "react";
import type { Highlighter } from "shiki";

const THEMES = { light: "github-light", dark: "github-dark-dimmed" } as const;

let highlighter: Promise<Highlighter> | undefined;

const ESCAPES: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" };

export function escapeHtml(text: string): string {
  return text.replace(/[&<>"]/g, (c) => ESCAPES[c]!);
}

function plain(code: string): string[] {
  return code.split("\n").map(escapeHtml);
}

/** One HTML string per line of code; plain escaped lines for a language Shiki does not know. */
export async function highlightLines(code: string, lang: string | undefined): Promise<string[]> {
  if (!lang) return plain(code);
  const shiki = await import("shiki");
  if (!(lang in shiki.bundledLanguages)) return plain(code);
  const language = lang as keyof typeof shiki.bundledLanguages;
  const h = await (highlighter ??= shiki.createHighlighter({ themes: Object.values(THEMES), langs: [] }));
  await h.loadLanguage(language);
  const { tokens } = h.codeToTokens(code, { lang: language, themes: THEMES, defaultColor: false });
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
 * their colors until the new pass lands. No lang leaves the code plain.
 */
export function useHighlightedLines(code: string, lang: string | undefined): string[] {
  const [done, setDone] = useState<{ source: string[]; html: string[] }>();
  useEffect(() => {
    if (!lang) return;
    let live = true;
    void highlightLines(code, lang).then((html) => live && setDone({ source: code.split("\n"), html }));
    return () => {
      live = false;
    };
  }, [code, lang]);
  return useMemo(
    () => code.split("\n").map((line, i) => (lang && done?.source[i] === line ? done.html[i]! : escapeHtml(line))),
    [code, lang, done],
  );
}

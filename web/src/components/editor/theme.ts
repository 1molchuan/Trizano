// Maps the app's CSS custom properties (hex colors in index.css) to a Monaco
// theme definition, combining them with Shiki's token rules.

import type { editor } from "monaco-editor";

export const THEME_VARS = [
  "--background",
  "--foreground",
  "--muted-foreground",
  "--accent",
  "--accent-selected",
  "--border",
  "--border-line",
  "--border-strong",
  "--popover",
  "--popover-foreground",
  "--code-background",
  "--info-surface",
  "--ring",
  "--scrollbar-thumb",
  "--diff-addition",
  "--diff-deletion",
  "--diff-addition-foreground",
  "--diff-deletion-foreground",
] as const;

export type CssVars = Partial<Record<(typeof THEME_VARS)[number], string>>;

/** Replaces or appends the alpha channel on a #rrggbb / #rrggbbaa hex color. */
function withAlpha(hex: string, alpha: string): string {
  return `${hex.slice(0, 7)}${alpha}`;
}

/** #rgb and #rgba as #rrggbb and #rrggbbaa, the only forms Monaco takes (themes such as codex use #fff). */
export function longHex(color: string): string {
  return /^#[0-9a-f]{3,4}$/i.test(color) ? `#${[...color.slice(1)].map((c) => c + c).join("")}` : color;
}

/** Reads the active CSS theme variables from the document root. */
export function readCssVars(root: Element = document.documentElement): CssVars {
  const style = getComputedStyle(root);
  const vars: CssVars = {};
  for (const name of THEME_VARS) {
    const value = style.getPropertyValue(name).trim();
    if (value) vars[name] = longHex(value);
  }
  return vars;
}

const DARK_BRACKETS = ["#ffd700", "#da70d6", "#179fff", "#7ee787", "#ffa657", "#d2a8ff"] as const;
const LIGHT_BRACKETS = ["#0431fa", "#319331", "#7b3814", "#8250df", "#bf3989", "#0550ae"] as const;

/** Maps hex CSS variables from index.css to Monaco workbench/editor color keys. */
export function buildMonacoColors(vars: CssVars, dark: boolean): Record<string, string> {
  const colors: Record<string, string> = {};
  const set = (key: string, value: string | undefined) => {
    if (value) colors[key] = value;
  };

  set("editor.background", vars["--background"]);
  set("editor.foreground", vars["--foreground"]);
  set("editorGutter.background", vars["--background"]);
  set("editorLineNumber.foreground", vars["--muted-foreground"]);
  set("editorLineNumber.activeForeground", vars["--foreground"]);
  set("editorCursor.foreground", vars["--foreground"]);
  set("editor.lineHighlightBackground", vars["--accent"]);
  set("editor.selectionBackground", vars["--info-surface"]);
  set("editor.inactiveSelectionBackground", vars["--accent"]);
  set("editor.findMatchHighlightBackground", vars["--info-surface"]);
  set("editorIndentGuide.background1", vars["--border"]);
  set("editorIndentGuide.activeBackground1", vars["--border-strong"]);
  set("editorStickyScroll.background", vars["--background"]);
  set("editorStickyScrollHover.background", vars["--accent"]);
  set("editorStickyScroll.border", vars["--border-line"]);
  set("editorWidget.background", vars["--popover"]);
  set("editorWidget.foreground", vars["--popover-foreground"] ?? vars["--foreground"]);
  set("editorWidget.border", vars["--border-line"]);
  set("editorHoverWidget.background", vars["--popover"]);
  set("editorHoverWidget.border", vars["--border-line"]);
  set("editorSuggestWidget.background", vars["--popover"]);
  set("editorSuggestWidget.border", vars["--border-line"]);
  set("editorSuggestWidget.selectedBackground", vars["--accent-selected"]);
  set("focusBorder", vars["--ring"]);
  set("scrollbarSlider.background", vars["--scrollbar-thumb"]);

  // Diff highlights: soft line tint, deeper word tint derived from foregrounds, subtle gutter & overview ruler.
  set("diffEditor.insertedLineBackground", vars["--diff-addition"]);
  set("diffEditor.removedLineBackground", vars["--diff-deletion"]);
  set("diffEditorGutter.insertedLineBackground", vars["--diff-addition"]);
  // In the inline view the original side's gutter marks whole hunks, inserted lines included: left clear.
  colors["diffEditorGutter.removedLineBackground"] = "#00000000";
  set("diffEditorOverview.insertedForeground", vars["--diff-addition-foreground"]);
  set("diffEditorOverview.removedForeground", vars["--diff-deletion-foreground"]);
  if (vars["--diff-addition-foreground"]) {
    colors["diffEditor.insertedTextBackground"] = withAlpha(vars["--diff-addition-foreground"], "48");
  }
  if (vars["--diff-deletion-foreground"]) {
    colors["diffEditor.removedTextBackground"] = withAlpha(vars["--diff-deletion-foreground"], "48");
  }
  set("diffEditor.unchangedRegionBackground", vars["--code-background"]);
  set("diffEditor.unchangedRegionForeground", vars["--muted-foreground"]);
  set("diffEditor.unchangedCodeBackground", vars["--accent"]);

  const brackets = dark ? DARK_BRACKETS : LIGHT_BRACKETS;
  for (let i = 0; i < brackets.length; i++) {
    colors[`editorBracketHighlight.foreground${i + 1}`] = brackets[i]!;
  }

  return colors;
}

/** Merges Shiki's token rules and base colors with the app's CSS variable colors. */
export function buildMonacoTheme(
  baseTheme: editor.IStandaloneThemeData,
  vars: CssVars,
): editor.IStandaloneThemeData {
  return {
    base: baseTheme.base,
    inherit: baseTheme.inherit,
    rules: baseTheme.rules,
    colors: {
      ...baseTheme.colors,
      ...buildMonacoColors(vars, baseTheme.base !== "vs"),
    },
  };
}

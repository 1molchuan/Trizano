import type { ISearchDecorationOptions } from "@xterm/addon-search";
import type { ITheme } from "@xterm/xterm";

// Claude's ANSI palette (research/desktop-palette.md §2.6); cyan, which the
// palette lacks, is a cyan of the same saturation.
const light = {
  black: "#1a1a1a",
  brightBlack: "#666666",
  red: "#ff3a30",
  brightRed: "#ff5047",
  green: "#1e9e3c",
  brightGreen: "#1e9e3c",
  yellow: "#98801f",
  brightYellow: "#98801f",
  blue: "#0073e6",
  brightBlue: "#0078f0",
  magenta: "#cd2054",
  brightMagenta: "#8e6bd9",
  cyan: "#1b8da6",
  brightCyan: "#2aa9c4",
  white: "#999999",
  brightWhite: "#d6d6d6",
} satisfies ITheme;

const dark = {
  black: "#262626",
  brightBlack: "#525252",
  red: "#ff3a30",
  brightRed: "#ff5047",
  green: "#32d74b",
  brightGreen: "#32d74b",
  yellow: "#ffd014",
  brightYellow: "#ffd014",
  blue: "#0099ff",
  brightBlue: "#0087ee",
  magenta: "#ff2c56",
  brightMagenta: "#b796ff",
  cyan: "#3cc3db",
  brightCyan: "#5ad4e8",
  white: "#a6a6a6",
  brightWhite: "#ededed",
} satisfies ITheme;

function token(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(`--terminal-${name}`);
}

const hex = (n: number) => n.toString(16).padStart(2, "0");

let canvas: CanvasRenderingContext2D | undefined;

/**
 * Paints CSS colors, like the theme's oklch ones, over each other and gives
 * the result as the #rrggbbaa xterm reads. One 1×1 canvas serves every call.
 */
function paint(...colors: string[]): string {
  const ctx = (canvas ??= document.createElement("canvas").getContext("2d", { willReadFrequently: true })!);
  ctx.clearRect(0, 0, 1, 1);
  for (const color of colors) {
    ctx.fillStyle = color;
    ctx.fillRect(0, 0, 1, 1);
  }
  return `#${Array.from(ctx.getImageData(0, 0, 1, 1).data, hex).join("")}`;
}

/** The terminal's colors in the app's current theme: the page's own background and the --terminal-* tokens. */
export function xtermTheme(): ITheme {
  const background = paint(token("background"));
  return {
    ...(document.documentElement.classList.contains("dark") ? dark : light),
    background,
    foreground: paint(token("foreground")),
    cursor: paint(token("cursor")),
    cursorAccent: background,
    selectionBackground: paint(token("selection")),
  };
}

let decorations: { of: string; options: ISearchDecorationOptions } | undefined;

/**
 * Search highlights in the selection's tint; xterm wants them opaque, so they
 * are painted over the background. Painted again only when the theme's tokens
 * change: every keystroke in the find bar asks for them.
 */
export function searchDecorations(): ISearchDecorationOptions {
  const background = token("background");
  const selection = token("selection");
  const cursorToken = token("cursor");
  const of = `${background}|${selection}|${cursorToken}`;
  if (decorations?.of === of) return decorations.options;
  const cursor = paint(cursorToken).slice(0, 7);
  const options = {
    matchBackground: paint(background, selection).slice(0, 7),
    activeMatchBackground: paint(background, selection, selection).slice(0, 7),
    activeMatchBorder: cursor,
    matchOverviewRuler: cursor,
    activeMatchColorOverviewRuler: cursor,
  };
  decorations = { of, options };
  return options;
}

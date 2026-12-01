export interface CustomThemeColors {
  /** Custom page background hex (e.g. "#000000"), or undefined to use preset. */
  background?: string;
  /** Custom system accent hex (e.g. "#2563eb"), or undefined to use preset. */
  accent?: string;
}

const HEX_6_RE = /^#?([0-9a-f]{6})$/i;
const HEX_3_RE = /^#?([0-9a-f]{3})$/i;

/** Validates and normalizes `#rgb` / `#rrggbb` into canonical lowercase `#rrggbb`. */
export function normalizeHex(raw: string | null | undefined): string | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  const m6 = HEX_6_RE.exec(trimmed);
  if (m6) return `#${m6[1]!.toLowerCase()}`;
  const m3 = HEX_3_RE.exec(trimmed);
  if (m3) {
    const [r, g, b] = m3[1]!.toLowerCase().split("");
    return `#${r}${r}${g}${g}${b}${b}`;
  }
  return null;
}

/**
 * The color a hex text field commits: while typing only a complete #rrggbb,
 * so "#112" on its way to "#112233" is not expanded to "#111122"; once the
 * edit ends (blur, Enter) the short #rgb form too.
 */
export function committedHex(draft: string, done: boolean): string | null {
  return done || HEX_6_RE.test(draft.trim()) ? normalizeHex(draft) : null;
}

export function hexToRgb(hex: string): [number, number, number] {
  const clean = (normalizeHex(hex) ?? "#000000").slice(1);
  return [
    parseInt(clean.slice(0, 2), 16),
    parseInt(clean.slice(2, 4), 16),
    parseInt(clean.slice(4, 6), 16),
  ];
}

export function rgbToHex(r: number, g: number, b: number): string {
  const clamp = (n: number) => Math.max(0, Math.min(255, Math.round(n))).toString(16).padStart(2, "0");
  return `#${clamp(r)}${clamp(g)}${clamp(b)}`;
}

/** WCAG 2.1 relative luminance in [0, 1]. */
export function relativeLuminance(hex: string): number {
  const [r, g, b] = hexToRgb(hex).map((c) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
}

/** Returns true when a color is dark enough that foreground text must be white. */
export function isDarkColor(hex: string): boolean {
  return relativeLuminance(hex) < 0.36;
}

/** Picks pure white for dark/saturated surfaces and crisp obsidian for bright/light surfaces. */
export function contrastForeground(bgHex: string): "#ffffff" | "#111318" {
  return relativeLuminance(bgHex) < 0.45 ? "#ffffff" : "#111318";
}

/** Linearly mixes hex color `a` toward `b` by `weightB` in [0, 1]. */
export function mixHex(a: string, b: string, weightB: number): string {
  const [ar, ag, ab] = hexToRgb(a);
  const [br, bg, bb] = hexToRgb(b);
  const w = Math.max(0, Math.min(1, weightB));
  return rgbToHex(ar + (br - ar) * w, ag + (bg - ag) * w, ab + (bb - ab) * w);
}

/** Every CSS custom property that custom theme overrides may write to `:root`. */
export const CUSTOM_THEME_CSS_VARS = [
  "--background",
  "--app-chrome-background",
  "--sidebar",
  "--card",
  "--popover",
  "--message-surface",
  "--message-foreground",
  "--code-background",
  "--code-background-raised",
  "--inline-code",
  "--foreground",
  "--card-foreground",
  "--popover-foreground",
  "--code-foreground",
  "--sidebar-foreground",
  "--sidebar-muted-foreground",
  "--sidebar-accent",
  "--sidebar-accent-foreground",
  "--sidebar-selected",
  "--sidebar-border",
  "--text-secondary",
  "--muted-foreground",
  "--placeholder",
  "--primary",
  "--primary-hover",
  "--primary-foreground",
  "--secondary",
  "--secondary-foreground",
  "--muted",
  "--accent",
  "--accent-selected",
  "--accent-foreground",
  "--border",
  "--border-line",
  "--border-strong",
  "--input",
  "--ring",
  "--clay",
  "--clay-emphasized",
  "--clay-foreground",
  "--message-action",
  "--message-action-hover",
  "--message-action-foreground",
  "--info",
  "--info-foreground",
  "--info-surface",
  "--terminal-background",
  "--terminal-foreground",
  "--terminal-cursor",
  "--ring-outer",
  "--ring-inner",
] as const;

/**
 * Derives a complete, high-contrast CSS variable override map from optional user-picked
 * background and accent hex colors. Dark/black backgrounds always guarantee pure white `#ffffff`
 * typography; light backgrounds guarantee crisp dark `#111318` typography.
 */
export function buildCustomCssVars(
  custom: CustomThemeColors,
  baseDark: boolean,
): { effectiveDark: boolean; vars: Record<string, string> } {
  const bg = normalizeHex(custom.background);
  const accent = normalizeHex(custom.accent);
  const effectiveDark = bg ? isDarkColor(bg) : baseDark;
  const vars: Record<string, string> = {};

  if (bg) {
    if (effectiveDark) {
      vars["--ring-outer"] = "0px";
      vars["--ring-inner"] = "1px";
      vars["--background"] = bg;
      vars["--app-chrome-background"] = bg;
      vars["--sidebar"] = bg === "#000000" ? "#08090c" : mixHex(bg, "#000000", 0.25);
      vars["--card"] = mixHex(bg, "#ffffff", 0.065);
      vars["--popover"] = mixHex(bg, "#ffffff", 0.095);
      vars["--code-background"] = mixHex(bg, "#ffffff", 0.045);
      vars["--code-background-raised"] = mixHex(bg, "#ffffff", 0.085);
      vars["--inline-code"] = "#ffffff18";

      vars["--foreground"] = "#ffffff";
      vars["--card-foreground"] = "#ffffff";
      vars["--popover-foreground"] = "#ffffff";
      vars["--message-foreground"] = "#ffffff";
      vars["--code-foreground"] = "#ffffff";
      vars["--sidebar-foreground"] = "#ffffff";
      vars["--sidebar-accent-foreground"] = "#ffffff";
      vars["--secondary-foreground"] = "#ffffff";
      vars["--accent-foreground"] = "#ffffff";
      vars["--text-secondary"] = "#d4d8e2";
      vars["--muted-foreground"] = "#9ca3b5";
      vars["--sidebar-muted-foreground"] = "#9ca3b5";
      vars["--placeholder"] = "#7f8699";

      vars["--primary"] = "#ffffff";
      vars["--primary-hover"] = "#e5e8f0";
      vars["--primary-foreground"] = "#111318";
      vars["--secondary"] = mixHex(bg, "#ffffff", 0.09);
      vars["--muted"] = mixHex(bg, "#ffffff", 0.08);
      vars["--accent"] = "#ffffff14";
      vars["--accent-selected"] = "#ffffff22";
      vars["--sidebar-accent"] = "#ffffff12";
      vars["--sidebar-selected"] = "#ffffff1a";
      vars["--border"] = "#ffffff1a";
      vars["--border-line"] = "#ffffff1e";
      vars["--border-strong"] = "#ffffff3a";
      vars["--input"] = "#ffffff28";
      vars["--sidebar-border"] = "#ffffff18";
      vars["--message-surface"] = mixHex(bg, "#ffffff", 0.12);
      vars["--terminal-background"] = bg;
      vars["--terminal-foreground"] = "#ffffff";
    } else {
      vars["--ring-outer"] = "1px";
      vars["--ring-inner"] = "0px";
      vars["--background"] = bg;
      vars["--app-chrome-background"] = bg;
      vars["--sidebar"] = mixHex(bg, "#000000", 0.035);
      vars["--card"] = mixHex(bg, "#ffffff", 0.65);
      vars["--popover"] = "#ffffff";
      vars["--code-background"] = mixHex(bg, "#000000", 0.045);
      vars["--code-background-raised"] = mixHex(bg, "#000000", 0.075);
      vars["--inline-code"] = "#0f172a12";

      vars["--foreground"] = "#111318";
      vars["--card-foreground"] = "#111318";
      vars["--popover-foreground"] = "#111318";
      vars["--message-foreground"] = "#111318";
      vars["--code-foreground"] = "#111318";
      vars["--sidebar-foreground"] = "#111318";
      vars["--sidebar-accent-foreground"] = "#111318";
      vars["--secondary-foreground"] = "#111318";
      vars["--accent-foreground"] = "#111318";
      vars["--text-secondary"] = "#3f4654";
      vars["--muted-foreground"] = "#666e7d";
      vars["--sidebar-muted-foreground"] = "#666e7d";
      vars["--placeholder"] = "#838b9b";

      vars["--primary"] = "#111318";
      vars["--primary-hover"] = "#2c313c";
      vars["--primary-foreground"] = "#ffffff";
      vars["--secondary"] = mixHex(bg, "#000000", 0.055);
      vars["--muted"] = mixHex(bg, "#000000", 0.055);
      vars["--accent"] = "#0f172a0e";
      vars["--accent-selected"] = "#0f172a18";
      vars["--sidebar-accent"] = "#0f172a0d";
      vars["--sidebar-selected"] = "#0f172a14";
      vars["--border"] = "#0f172a16";
      vars["--border-line"] = "#0f172a1a";
      vars["--border-strong"] = "#0f172a34";
      vars["--input"] = "#0f172a24";
      vars["--sidebar-border"] = "#0f172a14";
      vars["--message-surface"] = mixHex(bg, "#000000", 0.065);
      vars["--terminal-background"] = bg;
      vars["--terminal-foreground"] = "#111318";
    }
  }

  if (accent) {
    const accentFg = contrastForeground(accent);
    const accentHover = effectiveDark ? mixHex(accent, "#ffffff", 0.14) : mixHex(accent, "#000000", 0.12);
    const effectiveBg = bg ?? (effectiveDark ? "#141518" : "#ffffff");
    const bubbleBg = mixHex(effectiveBg, accent, effectiveDark ? 0.24 : 0.13);

    vars["--ring"] = accent;
    vars["--clay"] = accent;
    vars["--clay-emphasized"] = accent;
    vars["--clay-foreground"] = effectiveDark ? mixHex(accent, "#ffffff", 0.25) : mixHex(accent, "#000000", 0.16);
    vars["--message-action"] = accent;
    vars["--message-action-hover"] = accentHover;
    vars["--message-action-foreground"] = accentFg;
    vars["--info"] = accent;
    vars["--info-foreground"] = effectiveDark ? mixHex(accent, "#ffffff", 0.28) : mixHex(accent, "#000000", 0.15);
    vars["--info-surface"] = `${accent}26`;
    vars["--accent-selected"] = `${accent}24`;
    vars["--terminal-cursor"] = accent;
    vars["--message-surface"] = bubbleBg;
    vars["--message-foreground"] = contrastForeground(bubbleBg);
  }

  return { effectiveDark, vars };
}

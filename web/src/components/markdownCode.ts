// Pure helpers deciding which terminal actions a Markdown fenced code block
// offers ("insert" vs "run") and normalizing prompt prefixes before sending.

export type TerminalCommandMode = "run" | "insert";

export const SHELL_LANGS = new Set(["sh", "bash", "zsh", "shell", "fish", "powershell", "pwsh", "ps1", "cmd"]);
const CONSOLE_LANGS = new Set(["console", "shell-session"]);

/**
 * Decides whether a fenced code block can be inserted into or run in a terminal.
 * - Shell languages offer both insert and run.
 * - Unlabeled blocks and console/shell-session transcripts offer insert only
 *   (no automatic Enter, so pasting into the prompt is safe).
 * - Other explicitly tagged languages (go, ts, json, ...) offer neither.
 */
export function codeBlockActions(language: string | undefined, text: string): { canInsert: boolean; canRun: boolean } {
  if (text.trim() === "") return { canInsert: false, canRun: false };
  const lang = language?.trim().toLowerCase() ?? "";
  if (lang === "") return { canInsert: true, canRun: false };
  if (SHELL_LANGS.has(lang)) return { canInsert: true, canRun: true };
  if (CONSOLE_LANGS.has(lang)) return { canInsert: true, canRun: false };
  return { canInsert: false, canRun: false };
}

/**
 * Normalizes a code block for insertion or execution in a terminal: trims
 * surrounding whitespace and strips leading `$ ` shell prompts (keeping
 * `$VAR` variable references intact because a trailing space is required).
 */
export function prepareTerminalCommand(text: string): string {
  return text
    .trim()
    .split("\n")
    .map((line) => line.replace(/^\$ /, ""))
    .join("\n");
}

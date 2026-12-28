// LaTeX in markdown beyond what remark-math reads: \(…\) in text, \[…\] and
// $$…$$ as blocks that may start and end on the lines their content is on.
// The tokens are those of micromark-extension-math, so remark-math's
// compilers make the nodes; $…$ stays entirely its own.

import type { Options } from "react-markdown";

type Code = number | null;
type State = (code: Code) => State | undefined;

interface Effects {
  enter(type: string): unknown;
  exit(type: string): unknown;
  consume(code: Code): void;
  attempt(construct: Construct, ok: State, nok: State): State;
}

interface Construct {
  name?: string;
  concrete?: boolean;
  partial?: boolean;
  tokenize(this: Tokenizer, effects: Effects, ok: State, nok: State): State;
}

interface Tokenizer {
  now(): { line: number };
  parser: { lazy: Record<number, boolean> };
}

const BACKSLASH = 92;
const DOLLAR = 36;
const PAREN_OPEN = 40;
const PAREN_CLOSE = 41;
const BRACKET_OPEN = 91;
const BRACKET_CLOSE = 93;

// micromark's codes below -2 are line endings; tabs are -2 and -1.
const isEol = (code: Code): boolean => code !== null && code < -2;
const isSpace = (code: Code): boolean => code === -2 || code === -1 || code === 32;

/**
 * A block of math: $$ or \[, the formula, and $$ or \] with nothing after it
 * on its line. Left as text unless it closes and holds something.
 */
const mathBlock: Construct = {
  name: "texMathFlow",
  concrete: true,
  tokenize(effects, ok, nok) {
    const { parser, now } = this;
    let bracket = false;
    let blank = true;
    // A closer with text after it on its line: this is no block.
    let broken = false;

    const closer: Construct = {
      partial: true,
      tokenize(effects, ok, nok) {
        const first: State = (code) => {
          effects.enter("mathFlowFence");
          effects.enter("mathFlowFenceSequence");
          effects.consume(code);
          return second;
        };
        const second: State = (code) => {
          if (code !== (bracket ? BRACKET_CLOSE : DOLLAR)) return nok(code);
          effects.consume(code);
          return closed;
        };
        const closed: State = (code) => {
          effects.exit("mathFlowFenceSequence");
          if (!isSpace(code)) return end(code);
          effects.enter("whitespace");
          return trailing(code);
        };
        const trailing: State = (code) => {
          if (isSpace(code)) {
            effects.consume(code);
            return trailing;
          }
          effects.exit("whitespace");
          return end(code);
        };
        const end: State = (code) => {
          if (code !== null && !isEol(code)) {
            broken = true;
            return nok(code);
          }
          effects.exit("mathFlowFence");
          return ok(code);
        };
        return first;
      },
    };

    const start: State = (code) => {
      bracket = code === BACKSLASH;
      effects.enter("mathFlow");
      effects.enter("mathFlowFence");
      effects.enter("mathFlowFenceSequence");
      effects.consume(code);
      return openerEnd;
    };
    const openerEnd: State = (code) => {
      if (code !== (bracket ? BRACKET_OPEN : DOLLAR)) return nok(code);
      effects.consume(code);
      return opened;
    };
    const opened: State = (code) => {
      if (!bracket && code === DOLLAR) return nok(code);
      effects.exit("mathFlowFenceSequence");
      effects.exit("mathFlowFence");
      return content(code);
    };
    const content: State = (code) => {
      if (code === null) return nok(code);
      if (isEol(code)) {
        effects.enter("lineEnding");
        effects.consume(code);
        effects.exit("lineEnding");
        return lineStart;
      }
      if (code === (bracket ? BACKSLASH : DOLLAR)) return effects.attempt(closer, done, value)(code);
      return value(code);
    };
    // A line outside the quote or list the block is in does not continue it.
    const lineStart: State = (code) => (parser.lazy[now().line] ? nok(code) : content(code));
    const value: State = (code) => {
      if (broken) return nok(code);
      effects.enter("mathFlowValue");
      return character(code);
    };
    const character: State = (code) => {
      if (!isSpace(code)) blank = false;
      effects.consume(code);
      return code === BACKSLASH ? escaped : rest;
    };
    // What follows a backslash belongs to it: \\] and \$ close nothing.
    const escaped: State = (code) => {
      if (code === null || isEol(code)) return rest(code);
      effects.consume(code);
      return rest;
    };
    const rest: State = (code) => {
      if (code === null || isEol(code) || code === BACKSLASH || code === DOLLAR) {
        effects.exit("mathFlowValue");
        return content(code);
      }
      return character(code);
    };
    const done: State = (code) => {
      if (blank) return nok(code);
      effects.exit("mathFlow");
      return ok(code);
    };
    return start;
  },
};

// Escaped brackets in prose (\[WIP\]) are common; one of these in between makes them a formula.
const MATHY = new Set(Array.from("\\^_=+<>{}|", (c) => c.charCodeAt(0)));

/** \(…\) in text, and \[…\] there when it reads as a formula rather than as escaped brackets. */
const mathInText: Construct = {
  name: "texMathText",
  tokenize(effects, ok, nok) {
    let bracket = false;
    let blank = true;
    let mathy = false;

    const closer: Construct = {
      partial: true,
      tokenize(effects, ok, nok) {
        const second: State = (code) => {
          if (code !== (bracket ? BRACKET_CLOSE : PAREN_CLOSE)) return nok(code);
          effects.consume(code);
          return end;
        };
        const end: State = (code) => {
          effects.exit("mathTextSequence");
          return ok(code);
        };
        return (code) => {
          effects.enter("mathTextSequence");
          effects.consume(code);
          return second;
        };
      },
    };

    const start: State = (code) => {
      effects.enter("mathText");
      effects.enter("mathTextSequence");
      effects.consume(code);
      return openerEnd;
    };
    const openerEnd: State = (code) => {
      if (code !== PAREN_OPEN && code !== BRACKET_OPEN) return nok(code);
      bracket = code === BRACKET_OPEN;
      effects.consume(code);
      return opened;
    };
    const opened: State = (code) => {
      effects.exit("mathTextSequence");
      return content(code);
    };
    const content: State = (code) => {
      if (code === null) return nok(code);
      if (isEol(code)) {
        effects.enter("lineEnding");
        effects.consume(code);
        effects.exit("lineEnding");
        return content;
      }
      if (code === BACKSLASH) return effects.attempt(closer, done, value)(code);
      return value(code);
    };
    const value: State = (code) => {
      effects.enter("mathTextData");
      return character(code);
    };
    const character: State = (code) => {
      if (!isSpace(code)) blank = false;
      if (code !== null && MATHY.has(code)) mathy = true;
      effects.consume(code);
      return code === BACKSLASH ? escaped : rest;
    };
    const escaped: State = (code) => {
      if (code === null || isEol(code)) return rest(code);
      effects.consume(code);
      return rest;
    };
    const rest: State = (code) => {
      if (code === null || isEol(code) || code === BACKSLASH) {
        effects.exit("mathTextData");
        return content(code);
      }
      return character(code);
    };
    const done: State = (code) => {
      // \[text\](url) spells out a link.
      if (blank || (bracket && (!mathy || code === PAREN_OPEN))) return nok(code);
      effects.exit("mathText");
      return ok(code);
    };
    return start;
  },
};

const SYNTAX = {
  flow: { [DOLLAR]: mathBlock, [BACKSLASH]: mathBlock },
  text: { [BACKSLASH]: mathInText },
  // Its $$ block takes the rest of the text for math while nothing closes it.
  disable: { null: ["mathFlow"] },
};

interface MathNode {
  type: string;
  value?: string;
  children?: MathNode[];
  position?: { start: { offset?: number } };
  data?: object;
}

/** Marks a formula for the renderer: its TeX, how it was written, and whether it stands on its own. */
function markMath(node: MathNode, source: string) {
  if (node.type === "math" || node.type === "inlineMath") {
    const at = node.position!.start.offset!;
    const opener = ["$$", "\\[", "\\("].find((o) => source.startsWith(o, at)) ?? "$";
    const closer = opener === "\\[" ? "\\]" : opener === "\\(" ? "\\)" : opener;
    const display = opener === "$$" || opener === "\\[";
    const br = node.type === "math" && node.value!.includes("\n") ? "\n" : "";
    node.data = {
      hName: "code",
      hProperties: {
        className: ["language-math", display ? "math-display" : "math-inline"],
        dataRaw: opener + br + node.value + br + closer,
      },
      hChildren: [{ type: "text", value: node.value }],
    };
    return;
  }
  for (const child of node.children ?? []) markMath(child, source);
}

/** Goes after remark-math. */
function remarkTexMath(this: { data(): unknown }) {
  const data = this.data() as { micromarkExtensions?: unknown[] };
  (data.micromarkExtensions ??= []).push(SYNTAX);
  return (tree: unknown, file: unknown) => markMath(tree as MathNode, String(file));
}

export const texMathPlugin = remarkTexMath as NonNullable<Options["remarkPlugins"]>[number];

const MARKERS_RE = /^\s*(?:(?:>|[-*+]\s|\d{1,9}[.)]\s)\s*)*/;

/** A line that opens a math block it does not close: what closes it, and where the opener is. */
export function mathOpener(line: string): { at: number; opener: "$$" | "\\[" } | undefined {
  const at = MARKERS_RE.exec(line)![0].length;
  const opener = /^(?:\$\$(?!\$)|\\\[)/.exec(line.slice(at))?.[0] as "$$" | "\\[" | undefined;
  return opener && closerEnd(line, opener, at + 2) < 0 ? { at, opener } : undefined;
}

/** Where the first closer in line from from on ends, or -1. */
function closerEnd(line: string, opener: "$$" | "\\[", from: number): number {
  const closer = opener === "$$" ? "$$" : "\\]";
  for (let i = from; i < line.length; i++) {
    if (line.startsWith(closer, i)) return i + 2;
    if (line[i] === "\\") i++;
  }
  return -1;
}

/**
 * The line that closes the math block opened on line at, "never" when none
 * does yet, or "broken" when the first closer has text after it, so that
 * the opener opens nothing.
 */
export function mathCloser(lines: readonly string[], at: number, opener: "$$" | "\\["): number | "never" | "broken" {
  for (let i = at + 1; i < lines.length; i++) {
    const end = closerEnd(lines[i]!, opener, 0);
    if (end >= 0) return lines[i]!.slice(end).trim() === "" ? i : "broken";
  }
  return "never";
}

/** The line with its opener as plain text, showing as it was written. */
export function escapeOpener(line: string, at: number, opener: "$$" | "\\["): string {
  return line.slice(0, at) + (opener === "$$" ? "\\$\\$" : "\\\\[") + line.slice(at + 2);
}

/**
 * Text still streaming, with a \( or \[ that nothing closes yet escaped:
 * markdown would drop its backslash until the rest of the formula came.
 */
export function escapeOpenMath(text: string): string {
  let open = -1;
  let closer = "";
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (c === "`" && open < 0) {
      // Code keeps its backslashes; past an open span nothing is known yet.
      const run = /^`+/.exec(text.slice(i))![0];
      const after = text.slice(i + run.length);
      const end = new RegExp(`(?<!\`)${run}(?!\`)`).exec(after);
      if (!end) return text;
      i += run.length + end.index + run.length - 1;
    } else if (c === "\n" && /^\n[ \t]*\n/.test(text.slice(i, i + 80))) {
      open = -1;
    } else if (c === "\\") {
      const next = text[i + 1];
      if (open >= 0 && next === closer) open = -1;
      else if (open < 0 && (next === "(" || next === "[")) {
        open = i;
        closer = next === "(" ? ")" : "]";
      }
      i++;
    }
  }
  return open < 0 ? text : `${text.slice(0, open)}\\${text.slice(open)}`;
}

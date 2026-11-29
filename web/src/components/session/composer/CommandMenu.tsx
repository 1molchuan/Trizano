// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerCommandMenu.tsx.

import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";

import type { SlashCommand } from "@molchuan/proto/node/v1/agent";
import type { FileMatch } from "@molchuan/proto/node/v1/file";

import { applyCompletion, charPositions, detectTrigger, rankCommands, type Trigger } from "~/lib/composerTriggers";
import { fileIcon } from "~/lib/fileIcon";
import { nodeApi } from "~/rpc/client";
import { attempt } from "~/state/toast";

/** What the composer's / and @ menus draw from: the session's commands and its workspace's files. */
export interface MenuSource {
  nodeId: string;
  workspace: string;
  commands: SlashCommand[];
}

interface Option {
  key: string;
  insert: string;
  row: ReactNode;
}

const SEARCH_DELAY_MS = 80;

/** Files of the workspace matching an @ word, best first; none while the word is not one. A trigger implies a source. */
function useMatches(source: MenuSource | undefined, trigger: Trigger | null): FileMatch[] {
  const [matches, setMatches] = useState<FileMatch[]>([]);
  const query = trigger?.kind === "mention" ? trigger.query : null;
  useEffect(() => {
    // Forgotten between words, so the next @ does not show the last one's files.
    if (query === null) return setMatches([]);
    const { nodeId, workspace } = source!;
    let current = true;
    const timer = setTimeout(async () => {
      const res = await attempt("无法搜索文件", () => nodeApi(nodeId).files.searchFiles({ workspace, query, limit: 20 }));
      if (current && res) setMatches(res.matches);
    }, SEARCH_DELAY_MS);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [source?.nodeId, source?.workspace, query]);
  return matches;
}

function commandOption(c: SlashCommand): Option {
  return {
    key: c.name,
    insert: `/${c.name} `,
    row: (
      <>
        <span className="shrink-0 font-mono">/{c.name}</span>
        {c.argumentHint && <span className="min-w-0 max-w-[40%] truncate text-muted-foreground text-xs">{c.argumentHint}</span>}
        <span className="min-w-0 flex-1 truncate text-end text-muted-foreground text-xs">{c.description}</span>
      </>
    ),
  };
}

function fileOption(m: FileMatch): Option {
  const Icon = fileIcon(m.path);
  const bold = charPositions(m.path, m.positions);
  return {
    key: m.path,
    insert: `@${m.path} `,
    row: (
      <>
        <Icon className="size-4 shrink-0 text-subtle" />
        <span className="min-w-0 truncate">
          {[...m.path].map((ch, i) => (bold.has(i) ? <b key={i} className="font-semibold text-foreground">{ch}</b> : ch))}
        </span>
      </>
    ),
  };
}

/** What a key does in an open menu of count options: the option to make active, pick the active one, close, or nothing. */
export function menuKey(key: string, active: number, count: number): number | "pick" | "close" | null {
  switch (key) {
    case "ArrowDown":
      return (active + 1) % count;
    case "ArrowUp":
      return (active - 1 + count) % count;
    case "Enter":
    case "Tab":
      return "pick";
    case "Escape":
      return "close";
    default:
      return null;
  }
}

/**
 * The / and @ menus over the composer. onKeyDown takes the keys the open
 * menu answers to and says whether it did; complete puts the chosen option
 * into the text.
 */
export function useCommandMenu(
  source: MenuSource | undefined,
  text: string,
  caret: number,
  complete: (next: { text: string; caret: number }) => void,
) {
  const trigger = source ? detectTrigger(text, caret) : null;
  // Esc closes the menu for the word it was on, until the caret leaves that word.
  const [dismissed, setDismissed] = useState<number | null>(null);
  if (dismissed !== null && trigger?.start !== dismissed) setDismissed(null);
  const shown = trigger && trigger.start !== dismissed ? trigger : null;
  const matches = useMatches(source, shown);
  const options =
    shown?.kind === "slash" ? rankCommands(source!.commands, shown.query).map(commandOption) : shown ? matches.map(fileOption) : [];

  // The first option is active for each new query; fewer search results than before keep it in range.
  const [chosen, setActive] = useState(0);
  const at = `${shown?.kind}:${shown?.query}`;
  const [activeAt, setActiveAt] = useState(at);
  if (activeAt !== at) {
    setActiveAt(at);
    setActive(0);
  }
  const active = Math.min(chosen, options.length - 1);
  const open = options.length > 0;
  const pick = (o: Option) => complete(applyCompletion(text, shown!, o.insert));

  const onKeyDown = (e: KeyboardEvent): boolean => {
    const act = open ? menuKey(e.key, active, options.length) : null;
    if (act === null) return false;
    e.preventDefault();
    if (act === "pick") pick(options[active]!);
    else if (act === "close") setDismissed(shown!.start);
    else setActive(act);
    return true;
  };

  return {
    open,
    onKeyDown,
    popup: open && <CommandMenuList label={shown!.kind === "slash" ? "命令" : "文件"} options={options} active={active} onActive={setActive} onPick={pick} />,
  };
}

function CommandMenuList({
  label,
  options,
  active,
  onActive,
  onPick,
}: {
  label: string;
  options: Option[];
  active: number;
  onActive: (i: number) => void;
  onPick: (o: Option) => void;
}) {
  const activeRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    activeRef.current?.scrollIntoView({ block: "nearest" });
  }, [active]);
  return (
    <div
      role="listbox"
      aria-label={label}
      className="pane-scroll absolute inset-x-0 bottom-full z-30 mb-2 max-h-72 overflow-y-auto rounded-menu bg-popover p-1 shadow-panel"
    >
      {options.map((o, i) => (
        <div
          key={o.key}
          ref={i === active ? activeRef : undefined}
          role="option"
          aria-selected={i === active}
          data-active={i === active ? "" : undefined}
          // The textarea keeps focus, so typing goes on after a click.
          onMouseDown={(e) => e.preventDefault()}
          onMouseEnter={() => onActive(i)}
          onClick={() => onPick(o)}
          className="flex cursor-default items-center gap-3 rounded-lg px-2.5 py-1.5 text-sm data-[active]:bg-accent"
        >
          {o.row}
        </div>
      ))}
    </div>
  );
}

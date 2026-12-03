// Work groups after t3code apps/web/src/components/chat/TimelineWorkGroupRows.tsx and
// TimelineWorkEntryRow.tsx (MIT, see web/LICENSE-t3code).

import {
  BotIcon,
  BrainIcon,
  EyeIcon,
  GlobeIcon,
  InfoIcon,
  ListTodoIcon,
  SearchIcon,
  SquarePenIcon,
  TerminalIcon,
  WrenchIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react";
import type { ReactNode } from "react";

import { ToolStatus, type Item } from "@molchuan/proto/node/v1/item";

import { Markdown } from "~/components/Markdown";
import { useSetting } from "~/lib/settings";
import {
  categoryOf,
  changesOf,
  entryLabel,
  primaryCategory,
  sumStats,
  type Category,
  type EntryLabel,
  type WorkRow,
} from "~/lib/workLog";
import { cn } from "~/lib/utils";
import { useIdeMode } from "~/state/panes";
import { timelineKey } from "~/state/store";

import { useTimelineCtx } from "./context";

import { AnsweredRow } from "./AnsweredRow";
import { DiffStat } from "./DiffView";
import { TodosCard } from "./TodosCard";
import { ToolDetail, toolFileOf } from "./ToolDetail";
import { useDisclosureHold } from "./useDisclosureHold";
import { Chevron, LogRow, RowTime, useFold, WorkDetails, WorkLine } from "./WorkLog";

const icons: Record<Category | "reasoning", LucideIcon> = {
  shell: TerminalIcon,
  read: EyeIcon,
  edit: SquarePenIcon,
  search: SearchIcon,
  fetch: GlobeIcon,
  task: BotIcon,
  other: WrenchIcon,
  reasoning: BrainIcon,
};

/** A work group; the entry a search or a link jumps to opens, with the group around it. */
export function WorkGroup({ row, forceOpenItemId }: { row: WorkRow; forceOpenItemId?: string }) {
  if (row.entries.length === 1) {
    const only = row.entries[0]!;
    return <EntryRow item={only} active={row.live} forceOpen={only.id === forceOpenItemId} />;
  }
  return <GroupHeader row={row} forceOpenItemId={forceOpenItemId} />;
}

/** A group's summary, opening to its entries; open from the start when the settings say so. */
function GroupHeader({ row, forceOpenItemId }: { row: WorkRow; forceOpenItemId?: string }) {
  const expand = useSetting("expandWorkGroups");
  const [open, toggle] = useFold(row.entries.some((e) => e.id === forceOpenItemId), expand);
  const hold = useDisclosureHold(toggle);
  const Icon = icons[primaryCategory(row.entries)];
  return (
    <Foldable open={open} onToggle={hold} entries={row.entries} live={row.live} forceOpenItemId={forceOpenItemId}>
      <WorkLine
        icon={<Icon />}
        label={
          <>
            {row.summary}
            {row.failed > 0 && <span className="text-destructive-foreground">（{row.failed} 个失败）</span>}
          </>
        }
        trailing={
          <>
            {row.adds + row.dels > 0 && <DiffStat adds={row.adds} dels={row.dels} />}
            <RowTime time={row.entries[0]!.createTime} />
            <Chevron open={open} />
          </>
        }
      />
    </Foldable>
  );
}

/** A group's lines as one button over its entries. */
function Foldable(props: {
  open: boolean;
  onToggle: (e: { currentTarget: Element }) => void;
  entries: Item[];
  live: boolean;
  forceOpenItemId?: string;
  children: ReactNode;
}) {
  return (
    <div className="group/timeline-row relative w-full min-w-0 rounded-md px-0.5 py-0.5 text-left">
      <button
        type="button"
        aria-expanded={props.open}
        onClick={props.onToggle}
        className="flex w-full cursor-pointer flex-col rounded-md text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70"
      >
        {props.children}
      </button>
      {props.open && <EntryList entries={props.entries} live={props.live} forceOpenItemId={props.forceOpenItemId} />}
    </div>
  );
}

function EntryList({ entries, live, forceOpenItemId }: { entries: Item[]; live: boolean; forceOpenItemId?: string }) {
  return (
    <div className="ms-3 flex flex-col gap-0.5 border-divider border-s py-1 ps-3">
      {entries.map((it) => (
        <div key={it.id} data-item-id={it.id}>
          <EntryRow item={it} active={live} forceOpen={it.id === forceOpenItemId} />
        </div>
      ))}
    </div>
  );
}

/** One work entry: its line, and what it opens to. */
function EntryRow({ item, active = false, forceOpen = false }: { item: Item; active?: boolean; forceOpen?: boolean }) {
  const { nodeId, session, onOpenFile } = useTimelineCtx();
  const ide = useIdeMode(nodeId && session ? timelineKey(nodeId, session.name) : "");
  const b = item.body;
  if (b.case === "prompt") return <AnsweredRow item={item} prompt={b.value} />;
  const failed = b.case === "tool" && b.value.status === ToolStatus.FAILED;
  const stat = b.case === "tool" ? sumStats(changesOf(b.value)) : { adds: 0, dels: 0 };
  const file = ide && onOpenFile && b.case === "tool" ? toolFileOf(b.value) : undefined;
  return (
    <LogRow
      icon={<EntryIcon item={item} />}
      label={<EntryText label={entryLabel(item)} active={active && isActive(item)} failed={failed} />}
      trailing={
        <>
          {stat.adds + stat.dels > 0 && <DiffStat adds={stat.adds} dels={stat.dels} />}
          {failed && <XIcon className="size-3 shrink-0 text-destructive-foreground" />}
        </>
      }
      details={detailsOf(item)}
      forceOpen={forceOpen}
      onClick={file ? () => onOpenFile!(file.path, file.line) : undefined}
    />
  );
}

function detailsOf(item: Item): ReactNode {
  const b = item.body;
  switch (b.case) {
    case "tool":
      return <ToolDetail call={b.value} />;
    case "reasoning":
      return b.value.text ? <ReasoningDetails text={b.value.text} /> : undefined;
    case "todos":
      return (
        <WorkDetails>
          <TodosCard todos={b.value.todos} />
        </WorkDetails>
      );
    default:
      return undefined;
  }
}

function ReasoningDetails({ text }: { text: string }) {
  const { onOpenFile, resolveMediaUrl } = useTimelineCtx();
  return (
    <WorkDetails>
      <Markdown text={text} onOpenFile={onOpenFile} resolveMediaUrl={resolveMediaUrl} className="text-muted-foreground text-sm" />
    </WorkDetails>
  );
}

function EntryIcon({ item }: { item: Item }) {
  const b = item.body;
  const Icon =
    b.case === "tool" ? icons[categoryOf(b.value)] : b.case === "todos" ? ListTodoIcon : b.case === "notice" ? InfoIcon : BrainIcon;
  return <Icon />;
}

/** Verb, then target. A live label shimmers as one run of text, so it carries no colors of its own. */
function EntryText({ label, active = false, failed = false }: { label: EntryLabel; active?: boolean; failed?: boolean }) {
  return (
    <span className={cn(active && "shimmer-text")}>
      <span className={cn(failed && "text-destructive-foreground")}>{label.verb}</span>
      {label.target && (
        <>
          {" "}
          <span className={cn(label.code && "font-mono text-[0.9em]", !active && "text-foreground/80")}>{label.target}</span>
        </>
      )}
    </span>
  );
}

/** A tool still running or a thought still streaming. */
function isActive(it: Item): boolean {
  const b = it.body;
  return (b.case === "tool" && b.value.status === ToolStatus.RUNNING) || (b.case === "reasoning" && b.value.streaming);
}

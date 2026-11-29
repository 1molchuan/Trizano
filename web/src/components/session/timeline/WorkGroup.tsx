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
import { useState, type ReactNode } from "react";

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

import { AnsweredRow } from "./AnsweredRow";
import { DiffStat } from "./DiffView";
import { TodosCard } from "./TodosCard";
import { ToolDetail } from "./ToolDetail";
import { Chevron, LogRow, RowTime, WorkDetails, WorkLine } from "./WorkLog";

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

export function WorkGroup({ row }: { row: WorkRow }) {
  if (row.entries.length === 1) return <EntryRow item={row.entries[0]!} active={row.live} />;
  return row.live ? <LiveGroup row={row} /> : <GroupHeader row={row} />;
}

/** A finished group: its summary, opening to its entries; open from the start when the settings say so. */
function GroupHeader({ row }: { row: WorkRow }) {
  const expand = useSetting("expandWorkGroups");
  const [open, setOpen] = useState(expand);
  const Icon = icons[primaryCategory(row.entries)];
  return (
    <Foldable open={open} onToggle={() => setOpen(!open)} entries={row.entries}>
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

/** A running group shows its latest thought and latest activity; clicking opens all of it. */
function LiveGroup({ row }: { row: WorkRow }) {
  const [open, setOpen] = useState(false);
  const latest = row.entries.findLast(isActive) ?? row.entries.at(-1)!;
  const thought = row.entries.findLast((it) => it.body.case === "reasoning");
  const thoughtText = thought?.body.case === "reasoning" ? thought.body.value.text : "";
  return (
    <Foldable open={open} onToggle={() => setOpen(!open)} entries={row.entries}>
      {thoughtText && (
        <WorkLine
          icon={<BrainIcon />}
          wrap
          label={<span className="line-clamp-3 text-muted-foreground">思考：{thoughtText}</span>}
        />
      )}
      <WorkLine
        icon={<EntryIcon item={latest} />}
        label={<EntryText label={entryLabel(latest)} active={isActive(latest)} />}
        trailing={<Chevron open={open} />}
      />
    </Foldable>
  );
}

/** A group's lines as one button over its entries. */
function Foldable(props: { open: boolean; onToggle: () => void; entries: Item[]; children: ReactNode }) {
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
      {props.open && <EntryList entries={props.entries} />}
    </div>
  );
}

function EntryList({ entries }: { entries: Item[] }) {
  return (
    <div className="ms-7 flex max-h-[min(18rem,50dvh)] flex-col gap-0.5 overflow-y-auto py-1 [mask-image:linear-gradient(to_bottom,transparent,black_0.5rem,black_calc(100%-0.5rem),transparent)]">
      {entries.map((it) => (
        <EntryRow key={it.id} item={it} />
      ))}
    </div>
  );
}

/** One work entry: its line, and what it opens to. */
function EntryRow({ item, active = false }: { item: Item; active?: boolean }) {
  const b = item.body;
  if (b.case === "prompt") return <AnsweredRow item={item} prompt={b.value} />;
  const failed = b.case === "tool" && b.value.status === ToolStatus.FAILED;
  const stat = b.case === "tool" ? sumStats(changesOf(b.value)) : { adds: 0, dels: 0 };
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
    />
  );
}

function detailsOf(item: Item): ReactNode {
  const b = item.body;
  switch (b.case) {
    case "tool":
      return <ToolDetail call={b.value} />;
    case "reasoning":
      return b.value.text ? (
        <WorkDetails>
          <Markdown text={b.value.text} className="text-muted-foreground text-sm" />
        </WorkDetails>
      ) : undefined;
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

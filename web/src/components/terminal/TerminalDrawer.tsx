import { PlusIcon, SquareTerminalIcon, XIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { TerminalState, type Terminal } from "@molchuan/proto/node/v1/terminal";

import { TerminalPane } from "~/components/terminal/TerminalPane";
import { Button } from "~/components/ui/button";
import { readNumber, writeNumber } from "~/lib/storage";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { useNode } from "~/state/store";
import { attempt } from "~/state/toast";

const HEIGHT_KEY = "molchuan:terminal-height";
const MIN_HEIGHT = 120;

/** The terminals of a workspace, in tabs under the conversation. */
export function TerminalDrawer({ nodeId, workspace, onClose }: { nodeId: string; workspace: string; onClose: () => void }) {
  const node = useNode(nodeId)!;
  const terminals = useMemo(
    () =>
      Object.values(node.terminals)
        .filter((t) => t.workspace === workspace && t.agent === "")
        .sort((a, b) => Number((a.createTime?.seconds ?? 0n) - (b.createTime?.seconds ?? 0n))),
    [node.terminals, workspace],
  );
  const [active, setActive] = useState<string>();
  const shown = terminals.find((t) => t.name === active) ?? terminals.at(-1);
  const [height, setHeight] = useState(() => readNumber(HEIGHT_KEY) ?? 280);
  const api = nodeApi(nodeId).terminals;

  const open = async () => {
    const res = await attempt("无法打开终端", () => api.createTerminal({ workspace }));
    if (res) setActive(res.terminal!.name);
  };

  // A drawer opened on a workspace without terminals starts one.
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    if (terminals.length === 0) void open();
  }, []);

  const drag = (e: React.PointerEvent) => {
    const startY = e.clientY;
    const startHeight = height;
    let next = height;
    const move = (ev: PointerEvent) => {
      next = Math.min(Math.max(startHeight + startY - ev.clientY, MIN_HEIGHT), window.innerHeight * 0.8);
      setHeight(next);
    };
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      writeNumber(HEIGHT_KEY, next);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  };

  return (
    <section className="relative flex shrink-0 flex-col border-border border-t bg-card" style={{ height }} aria-label="终端">
      <div
        className="absolute inset-x-0 -top-1 z-10 h-2 cursor-row-resize"
        onPointerDown={drag}
        role="separator"
        aria-orientation="horizontal"
        aria-label="调整终端高度"
      />
      <div className="flex h-9 shrink-0 items-center gap-1 border-border border-b px-2">
        <SquareTerminalIcon className="mx-1 size-3.5 text-muted-foreground" />
        <div className="flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto" role="tablist">
          {terminals.map((t, i) => (
            <TerminalTab
              key={t.name}
              terminal={t}
              label={`${t.title} ${i + 1}`}
              selected={t.name === shown?.name}
              onSelect={() => setActive(t.name)}
              onKill={() => void attempt("无法关闭终端", () => api.killTerminal({ name: t.name }))}
            />
          ))}
          <button
            type="button"
            className="flex size-6 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
            onClick={() => void open()}
            aria-label="新建终端"
            title="新建终端"
          >
            <PlusIcon className="size-3.5" />
          </button>
        </div>
        <Button variant="ghost" size="icon-xs" onClick={onClose} aria-label="收起终端" title="收起终端（Ctrl+`）">
          <XIcon />
        </Button>
      </div>
      <div className="min-h-0 flex-1 px-2 pt-1.5 pb-1">
        {shown ? (
          <TerminalPane key={shown.name} nodeId={nodeId} name={shown.name} />
        ) : (
          <div className="flex h-full items-center justify-center">
            <Button variant="outline" size="sm" onClick={() => void open()}>
              <PlusIcon />
              新建终端
            </Button>
          </div>
        )}
      </div>
    </section>
  );
}

function TerminalTab(props: {
  terminal: Terminal;
  label: string;
  selected: boolean;
  onSelect: () => void;
  onKill: () => void;
}) {
  const exited = props.terminal.state === TerminalState.EXITED;
  return (
    <div
      className={cn(
        "group flex h-6 shrink-0 items-center gap-1 rounded-md pr-1 pl-2 text-xs",
        props.selected ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent/60",
      )}
    >
      <button type="button" role="tab" aria-selected={props.selected} onClick={props.onSelect} className="flex items-center gap-1.5">
        <span className={cn("size-1.5 rounded-full", exited ? "bg-muted-foreground/40" : "bg-success")} />
        {props.label}
      </button>
      <button
        type="button"
        className="flex size-4 items-center justify-center rounded opacity-60 hover:bg-background hover:opacity-100"
        onClick={props.onKill}
        aria-label={`关闭 ${props.label}`}
      >
        <XIcon className="size-3" />
      </button>
    </div>
  );
}

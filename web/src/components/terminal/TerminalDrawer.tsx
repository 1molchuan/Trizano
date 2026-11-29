import { PlusIcon, XIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { TerminalState, type Terminal } from "@molchuan/proto/node/v1/terminal";

import { Hint } from "~/components/ui/hint";
import { TerminalPane } from "~/components/terminal/TerminalPane";
import { Button } from "~/components/ui/button";
import { readNumber, writeNumber } from "~/lib/storage";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { useNode } from "~/state/store";
import { attempt } from "~/state/toast";

const HEIGHT_KEY = "molchuan:terminal-height";
const MIN_HEIGHT = 180;

function clampHeight(px: number): number {
  return Math.min(Math.max(px, MIN_HEIGHT), window.innerHeight * 0.75);
}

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
  const [height, setHeight] = useState(() => clampHeight(readNumber(HEIGHT_KEY) ?? 280));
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
      next = clampHeight(startHeight + startY - ev.clientY);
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
    <section className="relative flex shrink-0 flex-col border-divider border-t bg-background" style={{ height }} aria-label="终端">
      <div
        className="absolute inset-x-0 top-0 z-10 h-1.5 cursor-row-resize"
        onPointerDown={drag}
        role="separator"
        aria-orientation="horizontal"
        aria-label="调整终端高度"
      />
      {/* Floats over the terminal's top right; a phone has no width to spare, so there it takes a row. */}
      <div className="absolute top-2 right-3 z-10 flex items-center gap-0.5 rounded-md border bg-card p-1 shadow-xs max-sm:static max-sm:mt-2 max-sm:me-3 max-sm:self-end">
        {terminals.length > 0 && (
          <div className="flex max-w-80 items-center gap-0.5 overflow-x-auto pe-0.5" role="tablist">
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
          </div>
        )}
        <Hint label="新建终端">
          <Button variant="ghost" size="icon-xs" onClick={() => void open()} aria-label="新建终端">
            <PlusIcon />
          </Button>
        </Hint>
        <Hint label="收起终端 (Ctrl+`)">
          <Button variant="ghost" size="icon-xs" onClick={onClose} aria-label="收起终端">
            <XIcon />
          </Button>
        </Hint>
      </div>
      <div className="min-h-0 flex-1 px-3 pt-2 pb-1">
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
        "group flex h-6 shrink-0 items-center gap-1 rounded-sm pr-1 pl-2 text-xs",
        props.selected ? "bg-accent-selected text-foreground" : "text-muted-foreground hover:bg-accent",
      )}
    >
      <button type="button" role="tab" aria-selected={props.selected} onClick={props.onSelect} className="flex items-center gap-1.5">
        <span className={cn("size-1.5 rounded-full", exited ? "bg-muted-foreground/40" : "bg-success")} />
        {props.label}
      </button>
      <button
        type="button"
        className="flex size-4 items-center justify-center rounded opacity-60 hover:bg-accent hover:opacity-100"
        onClick={props.onKill}
        aria-label={`关闭 ${props.label}`}
      >
        <XIcon className="size-3" />
      </button>
    </div>
  );
}

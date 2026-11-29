import { timestampMs } from "@bufbuild/protobuf/wkt";
import {
  ChevronDownIcon,
  ChevronUpIcon,
  EllipsisIcon,
  EraserIcon,
  PencilIcon,
  PictureInPicture2Icon,
  PlusIcon,
  RotateCcwIcon,
  SearchIcon,
  TypeIcon,
  XIcon,
} from "lucide-react";
import { use, useEffect, useMemo, useRef, useState } from "react";

import { TerminalState, type Terminal } from "@molchuan/proto/node/v1/terminal";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame, PanePlacementContext } from "~/components/panes/PaneFrame";
import { PaneTabs } from "~/components/panes/PaneTabs";
import type { PaneProps } from "~/components/panes/registry";
import { MobileTerminalBar } from "~/components/panes/terminal/MobileTerminalBar";
import { XtermView, type XtermApi } from "~/components/panes/terminal/XtermView";
import { searchDecorations } from "~/components/panes/terminal/xtermTheme";
import { confirm } from "~/components/ui/confirm";
import { Input } from "~/components/ui/input";
import {
  Menu,
  MenuItem,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuSub,
  MenuSubPopup,
  MenuSubTrigger,
  MenuTrigger,
} from "~/components/ui/menu";
import { keysLabel, useCommand } from "~/lib/keybindings";
import { getSetting, setSetting, useSetting } from "~/lib/settings";
import { nodeApi } from "~/rpc/client";
import { panes, usePaneViewOf, usePendingTerminalCommand, useTerminal, wsKey } from "~/state/panes";
import { useAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";

/** The titles the node gives a new shell; anything else is a script's or a person's name for it. */
const SHELLS = new Set(["bash", "zsh", "sh", "fish", "dash", "ksh", "tcsh", "nu", "pwsh"]);
const FONT_SIZES = [12, 13, 14, 16];
const NONE: Record<string, Terminal> = {};

const labelOf = (t: Terminal, i: number) => (t.script || !SHELLS.has(t.title) ? t.title : `终端 ${i + 1}`);
const idOf = (name: string) => name.slice("terminals/".length);

/** Workspaces whose first terminal is being made, so a pane mounted twice makes one. */
const autoCreating = new Set<string>();

/**
 * The workspace's shells, in tabs: Claude Desktop's terminal pane. A pane
 * opened on a workspace without one starts one.
 */
export function TerminalsPane({ scope, nodeId, workspace }: PaneProps) {
  const key = wsKey(nodeId, workspace.name);
  const all = useAppStore((s) => s.nodes[nodeId]?.terminals ?? NONE);
  // A restarted terminal keeps the place of the one it replaced.
  const [placeOf, setPlaceOf] = useState<Record<string, number>>({});
  const terminals = useMemo(() => {
    const place = (t: Terminal) => placeOf[t.name] ?? timestampMs(t.createTime!);
    return Object.values(all)
      .filter((t) => t.workspace === workspace.name && t.agent === "")
      .sort((a, b) => place(a) - place(b));
  }, [all, workspace.name, placeOf]);
  const chosen = useTerminal(key);
  const current = terminals.find((t) => t.name === chosen) ?? terminals.at(-1);
  const [api, setApi] = useState<XtermApi>();
  const [renaming, setRenaming] = useState(false);
  const [finding, setFinding] = useState(false);
  const [starting, setStarting] = useState(false);
  // The shell takes the keyboard when the pane, or a terminal in it, is asked for; not when the pane mounts again.
  const asked = usePaneViewOf(scope).asked === "terminal";
  const [picked, setPicked] = useState(false);
  const fontSize = useSetting("terminalFontSize");
  // A phone has no windows to pop a terminal out to.
  const sheet = use(PanePlacementContext).mode === "sheet";
  const rpc = nodeApi(nodeId).terminals;

  const show = (name: string) => {
    panes.setTerminal(key, name);
    setPicked(true);
  };

  const create = async (from?: Terminal, command?: string) => {
    const res = await attempt("无法新建终端", () =>
      rpc.createTerminal({
        workspace: workspace.name,
        size: api?.size(),
        script: from?.script ?? "",
        command: command ?? "",
      }),
    );
    if (!res) return;
    const made = res.terminal!;
    show(made.name);
    return made;
  };

  // Opening the pane on a workspace without terminals starts one; switching workspaces counts as opening.
  const pendingCmd = usePendingTerminalCommand(key);
  useEffect(() => {
    if (terminals.length > 0 || autoCreating.has(key) || pendingCmd) return;
    autoCreating.add(key);
    setStarting(true);
    void create().finally(() => {
      autoCreating.delete(key);
      setStarting(false);
    });
  }, [key]);

  // Runs a command sent from Markdown code block "在终端运行".
  useEffect(() => {
    if (!pendingCmd) return;
    const cmd = pendingCmd.command;
    if (current && current.state === TerminalState.RUNNING && api) {
      panes.consumeTerminalCommand(key);
      api.send(`${cmd}\r`);
      api.focus();
      return;
    }
    if ((!current || current.state !== TerminalState.RUNNING) && !autoCreating.has(key)) {
      panes.consumeTerminalCommand(key);
      void create(undefined, cmd);
    }
  }, [pendingCmd, current, api, key]);

  useCommand("terminal.new", () => void create());

  const close = async (list: Terminal[]) => {
    if (getSetting("confirmTerminalClose") && list.some((t) => t.state === TerminalState.RUNNING)) {
      const title = list.length > 1 ? `关闭 ${list.length} 个终端？` : `关闭终端「${labelOf(list[0]!, terminals.indexOf(list[0]!))}」？`;
      if (!(await confirm({ title, description: "其中运行的进程会被结束。", action: "关闭", destructive: true }))) return;
    }
    for (const t of list) await attempt("无法关闭终端", () => rpc.killTerminal({ name: t.name }));
  };

  const restart = async (t: Terminal) => {
    if (!(await attempt("无法重启终端", () => rpc.killTerminal({ name: t.name })))) return;
    const made = await create(t);
    if (!made) return;
    setPlaceOf((p) => ({ ...p, [made.name]: p[t.name] ?? timestampMs(t.createTime!) }));
    if (!t.script && !SHELLS.has(t.title)) await attempt("无法重命名终端", () => rpc.updateTerminal({ name: made.name, title: t.title }));
  };

  const rename = async (title: string) => {
    setRenaming(false);
    if (title && title !== current!.title) await attempt("无法重命名终端", () => rpc.updateTerminal({ name: current!.name, title }));
  };

  const openPath = (path: string, line?: number) => {
    if (!path.startsWith("/")) return panes.openFile(scope, key, path.replace(/^\.\//, ""), line);
    if (!path.startsWith(`${workspace.path}/`)) return toast("无法打开文件", `${path} 不在这个工作区里。`, { tone: "error" });
    panes.openFile(scope, key, path.slice(workspace.path.length + 1), line);
  };

  const tabs =
    renaming && current ? (
      <RenameField title={current.title} onDone={(title) => void rename(title)} />
    ) : terminals.length > 1 ? (
      <PaneTabs
        label="终端"
        active={current?.name ?? null}
        tabs={terminals.map((t, i) => ({
          id: t.name,
          label: labelOf(t, i),
          className: t.state === TerminalState.EXITED ? "text-muted-foreground line-through" : undefined,
        }))}
        onSelect={show}
        onClose={(name) => void close([all[name]!])}
      />
    ) : undefined;

  const actions = (
    <>
      <PaneButton icon={PlusIcon} label={`新终端 · ${keysLabel("ctrl+shift+`")}`} onClick={() => void create()} />
      <Menu>
        <MenuTrigger
          aria-label="更多终端操作"
          className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-subtle outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent [&_svg]:size-4"
        >
          <EllipsisIcon />
        </MenuTrigger>
        <MenuPopup align="end" className="w-48">
          <MenuItem disabled={!current} onClick={() => setRenaming(true)}>
            <PencilIcon />
            重命名终端
          </MenuItem>
          <MenuItem disabled={!api} onClick={() => api!.clear()}>
            <EraserIcon />
            清空终端
          </MenuItem>
          <MenuItem disabled={!current} onClick={() => void restart(current!)}>
            <RotateCcwIcon />
            重启终端
          </MenuItem>
          <MenuItem disabled={!api} onClick={() => setFinding(true)}>
            <SearchIcon />
            在终端中查找…
          </MenuItem>
          <MenuSub>
            <MenuSubTrigger>
              <TypeIcon />
              字号
            </MenuSubTrigger>
            <MenuSubPopup>
              <MenuRadioGroup value={fontSize} onValueChange={(size: number) => setSetting("terminalFontSize", size)}>
                {FONT_SIZES.map((size) => (
                  <MenuRadioItem key={size} value={size}>
                    {size}
                  </MenuRadioItem>
                ))}
              </MenuRadioGroup>
            </MenuSubPopup>
          </MenuSub>
          <MenuSeparator />
          <MenuItem
            disabled={terminals.length < 2}
            onClick={() => void close(terminals.filter((t) => t !== current))}
          >
            <XIcon />
            关闭其他终端
          </MenuItem>
        </MenuPopup>
      </Menu>
      {current && !sheet && (
        <PaneButton
          icon={PictureInPicture2Icon}
          label="在新窗口中打开"
          onClick={() => window.open(`/t/${nodeId}/${idOf(current.name)}`, "_blank", "popup,width=960,height=640")}
        />
      )}
    </>
  );

  return (
    <PaneFrame
      scope={scope}
      kind="terminal"
      tabs={tabs}
      actions={actions}
      toolbar={finding && api && <FindBar api={api} onClose={() => setFinding(false)} />}
    >
      {current ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="min-h-0 flex-1">
            <XtermView
              key={current.name}
              nodeId={nodeId}
              name={current.name}
              autoFocus={asked || picked}
              onFocused={() => {
                if (asked) panes.focused(scope);
                setPicked(false);
              }}
              onApi={setApi}
              onOpenPath={openPath}
              onFind={() => setFinding(true)}
            />
          </div>
          <MobileTerminalBar api={api} />
        </div>
      ) : (
        !starting && (
          <PaneEmpty action={{ label: "新建终端", run: () => void create() }}>这个工作区还没有终端。</PaneEmpty>
        )
      )}
    </PaneFrame>
  );
}

/** The current tab, while it is renamed: Enter keeps the name, Esc or leaving drops it. */
function RenameField({ title, onDone }: { title: string; onDone: (title: string) => void }) {
  return (
    <Input
      size="sm"
      autoFocus
      defaultValue={title}
      aria-label="终端名称"
      className="min-w-0 flex-1 text-[15px]"
      onFocus={(e) => e.currentTarget.select()}
      onBlur={() => onDone("")}
      onKeyDown={(e) => {
        if (e.key === "Enter") onDone(e.currentTarget.value.trim());
        // Esc ends the renaming only, not the floating column or a maximized pane too.
        if (e.key === "Escape") {
          e.preventDefault();
          onDone("");
        }
      }}
    />
  );
}

/** Find in the terminal's output, under the pane's header. */
function FindBar({ api, onClose }: { api: XtermApi; onClose: () => void }) {
  const input = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState({ resultIndex: -1, resultCount: 0 });

  useEffect(() => {
    const sub = api.search.onDidChangeResults(setResults);
    input.current!.focus();
    return () => {
      sub.dispose();
      api.search.clearDecorations();
    };
  }, [api]);

  const find = (backwards: boolean) => {
    if (backwards) api.search.findPrevious(query, { decorations: searchDecorations() });
    else api.search.findNext(query, { decorations: searchDecorations() });
  };
  const close = () => {
    onClose();
    api.focus();
  };

  return (
    <div className="flex h-9 shrink-0 items-center gap-1 border-divider border-b px-2">
      <Input
        ref={input}
        size="sm"
        value={query}
        placeholder="在终端中查找"
        aria-label="在终端中查找"
        className="h-7 flex-1"
        onChange={(e) => {
          setQuery(e.target.value);
          if (e.target.value) api.search.findNext(e.target.value, { incremental: true, decorations: searchDecorations() });
          else api.search.clearDecorations();
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") find(e.shiftKey);
          if (e.key === "Escape") {
            e.preventDefault();
            close();
          }
        }}
      />
      {query && (
        <span className="px-1 text-muted-foreground text-xs tabular-nums">
          {results.resultCount === 0 ? "无结果" : results.resultIndex < 0 ? results.resultCount : `${results.resultIndex + 1}/${results.resultCount}`}
        </span>
      )}
      <PaneButton icon={ChevronUpIcon} label="上一个" disabled={!query} onClick={() => find(true)} />
      <PaneButton icon={ChevronDownIcon} label="下一个" disabled={!query} onClick={() => find(false)} />
      <PaneButton icon={XIcon} label="关闭查找" onClick={close} />
    </div>
  );
}

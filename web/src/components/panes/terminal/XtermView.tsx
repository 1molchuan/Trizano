import { FitAddon } from "@xterm/addon-fit";
import { SearchAddon } from "@xterm/addon-search";
import { Unicode11Addon } from "@xterm/addon-unicode11";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { Terminal, type ILink, type ITerminalOptions } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { ClipboardPasteIcon, CopyIcon, EraserIcon, TextSelectIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { create } from "@bufbuild/protobuf";
import { TerminalSizeSchema, type TerminalSize } from "@molchuan/proto/node/v1/terminal";

import { attachTerminal } from "~/components/panes/terminal/socket";
import { xtermTheme } from "~/components/panes/terminal/xtermTheme";
import { ContextMenu, ContextMenuItem, ContextMenuPopup, ContextMenuSeparator, ContextMenuTrigger } from "~/components/ui/context-menu";
import { matches } from "~/lib/keybindings";
import { getSetting, onSettingsChange } from "~/lib/settings";

export interface XtermApi {
  clear(): void;
  focus(): void;
  size(): TerminalSize;
  selectAll(): void;
  selection(): string;
  paste(text: string): void;
  send(data: string): void;
  search: SearchAddon;
}

/**
 * The terminal settings of this device, which change on a live terminal. The
 * font falls back to the code font, read from the settings: the page's
 * --font-mono follows them only after React's next commit.
 */
function settingsOptions(): ITerminalOptions {
  const family = getSetting("terminalFontFamily") || getSetting("codeFontFamily");
  const stack = getComputedStyle(document.documentElement).getPropertyValue("--font-mono-stack");
  return {
    cursorBlink: getSetting("terminalCursorBlink"),
    cursorStyle: getSetting("terminalCursorStyle"),
    fontFamily: family ? `"${family}", ${stack}` : stack,
    fontSize: getSetting("terminalFontSize"),
    scrollback: getSetting("terminalScrollback"),
  };
}

// A path, maybe with :line[:column], not inside a URL: src/app.ts:12, ./a/b, /etc/hosts, main.go:7.
const PATH = /(?<![\w:/.@~-])(?:(?:\.{1,2}\/|\/)?[\w@.-]+(?:\/[\w@.-]+)+|[\w.-]+\.\w+(?=:\d))(?::(\d+))?(?::\d+)?/g;

/** Makes the paths a line of output shows clickable. */
function pathLinks(term: Terminal, open: (path: string, line?: number) => void) {
  return term.registerLinkProvider({
    provideLinks(y, callback) {
      const text = term.buffer.active.getLine(y - 1)!.translateToString(true);
      const links: ILink[] = [...text.matchAll(PATH)].map((m) => ({
        text: m[0],
        range: { start: { x: m.index + 1, y }, end: { x: m.index + m[0].length, y } },
        activate: () => open(m[0].replace(/(?::\d+)+$/, ""), m[1] ? Number(m[1]) : undefined),
      }));
      callback(links);
    },
  });
}

/**
 * One terminal's screen, flat on the page, attached for as long as it is
 * shown: it follows the theme and the terminal settings without reattaching.
 */
export function XtermView(p: {
  nodeId: string;
  name: string;
  /** Takes the keyboard when set, at mount or later, then calls onFocused. */
  autoFocus?: boolean;
  onFocused?: () => void;
  /** The live terminal's api, and undefined once it is gone. */
  onApi?: (api: XtermApi | undefined) => void;
  onOpenPath?: (path: string, line?: number) => void;
  /** Called on mod+f in the terminal, instead of the browser's find. */
  onFind?: () => void;
}) {
  const host = useRef<HTMLDivElement>(null);
  const term = useRef<Terminal>(null);
  const callbacks = useRef(p);
  callbacks.current = p;
  const [selected, setSelected] = useState(false);
  const { nodeId, name, autoFocus } = p;

  useEffect(() => {
    const t = new Terminal({
      allowProposedApi: true,
      cursorInactiveStyle: "outline",
      lineHeight: 1.2,
      drawBoldTextInBrightColors: false,
      macOptionIsMeta: true,
      theme: xtermTheme(),
      ...settingsOptions(),
    });
    const fit = new FitAddon();
    const search = new SearchAddon();
    t.loadAddon(fit);
    t.loadAddon(search);
    t.loadAddon(new WebLinksAddon((_, uri) => window.open(uri, "_blank", "noopener")));
    t.loadAddon(new Unicode11Addon());
    t.unicode.activeVersion = "11";
    t.open(host.current!);
    fit.fit();
    term.current = t;

    const links = p.onOpenPath && pathLinks(t, (path, line) => callbacks.current.onOpenPath!(path, line));
    t.attachCustomKeyEventHandler((e) => {
      if (e.type !== "keydown" || !callbacks.current.onFind || !matches(e, "mod+f")) return true;
      e.preventDefault();
      callbacks.current.onFind();
      return false;
    });

    const size = () => create(TerminalSizeSchema, { cols: t.cols, rows: t.rows });
    const encoder = new TextEncoder();
    const socket = attachTerminal(nodeId, name, {
      size,
      snapshot: (data) => {
        t.reset();
        t.write(data);
      },
      output: (data) => t.write(data),
      exited: (code) => t.write(`\r\n\x1b[2m[进程已退出，退出码 ${code}]\x1b[0m`),
    });
    t.onData((data) => socket.input(encoder.encode(data)));
    t.onBinary((data) => socket.input(Uint8Array.from(data, (c) => c.charCodeAt(0))));
    t.onResize(({ cols, rows }) => socket.resize(create(TerminalSizeSchema, { cols, rows })));

    const resized = new ResizeObserver(() => fit.fit());
    resized.observe(host.current!);
    const themed = new MutationObserver(() => (t.options.theme = xtermTheme()));
    themed.observe(document.documentElement, { attributes: true, attributeFilter: ["class", "data-theme"] });
    const unsubscribe = onSettingsChange(() => {
      t.options = settingsOptions();
      fit.fit();
    });

    callbacks.current.onApi?.({
      clear: () => t.clear(),
      focus: () => t.focus(),
      size,
      selectAll: () => t.selectAll(),
      selection: () => t.getSelection(),
      paste: (text) => t.paste(text),
      send: (data) => socket.input(encoder.encode(data)),
      search,
    });

    return () => {
      callbacks.current.onApi?.(undefined);
      unsubscribe();
      themed.disconnect();
      resized.disconnect();
      links?.dispose();
      socket.close();
      t.dispose();
      term.current = null;
    };
  }, [nodeId, name]);

  useEffect(() => {
    if (!autoFocus) return;
    term.current!.focus();
    callbacks.current.onFocused?.();
  }, [autoFocus, name]);

  const run = (action: (t: Terminal) => void) => () => {
    action(term.current!);
    term.current!.focus();
  };
  const paste = async () => {
    const text = await navigator.clipboard.readText();
    run((t) => t.paste(text))();
  };

  return (
    <ContextMenu onOpenChange={(open) => open && setSelected(term.current!.hasSelection())}>
      <ContextMenuTrigger
        render={<div data-terminal={name} className="h-full w-full bg-(--terminal-background) px-3 pt-3 pb-1" />}
      >
        <div ref={host} className="h-full w-full" />
      </ContextMenuTrigger>
      <ContextMenuPopup className="w-40">
        <ContextMenuItem disabled={!selected} onClick={run((t) => void navigator.clipboard.writeText(t.getSelection()))}>
          <CopyIcon />
          复制
        </ContextMenuItem>
        <ContextMenuItem onClick={() => void paste()}>
          <ClipboardPasteIcon />
          粘贴
        </ContextMenuItem>
        <ContextMenuItem onClick={run((t) => t.selectAll())}>
          <TextSelectIcon />
          全选
        </ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem onClick={run((t) => t.clear())}>
          <EraserIcon />
          清空
        </ContextMenuItem>
      </ContextMenuPopup>
    </ContextMenu>
  );
}

import { FitAddon } from "@xterm/addon-fit";
import { SearchAddon } from "@xterm/addon-search";
import { Unicode11Addon } from "@xterm/addon-unicode11";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { WebglAddon } from "@xterm/addon-webgl";
import { Terminal, type ITerminalOptions } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { ClipboardPasteIcon, CopyIcon, EraserIcon, TextSelectIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { create } from "@bufbuild/protobuf";
import { TerminalSizeSchema, type TerminalSize } from "@trizano/proto/node/v1/terminal";

import { copyText } from "~/components/panes/terminal/copyText";
import { planTerminalInsert } from "~/components/panes/terminal/insert";
import { terminalKeyAction } from "~/components/panes/terminal/keyHandler";
import { pathLinks, type Cell } from "~/components/panes/terminal/pathLinks";
import { isTerminalResponse } from "~/components/panes/terminal/replayFilter";
import { attachTerminal, type TerminalSocket, type TerminalStatus } from "~/components/panes/terminal/socket";
import { TerminalNotice } from "~/components/panes/terminal/TerminalNotice";
import { WHEEL_END, WheelLines } from "~/components/panes/terminal/tmuxWheel";
import { logOpen, logStep } from "~/components/panes/terminal/timing";
import { xtermTheme } from "~/components/panes/terminal/xtermTheme";
import { ContextMenu, ContextMenuItem, ContextMenuPopup, ContextMenuSeparator, ContextMenuTrigger } from "~/components/ui/context-menu";
import { desktopOpenExternal, isDesktop } from "~/lib/desktop";
import { isMac } from "~/lib/platform";
import { getSetting, onSettingsChange } from "~/lib/settings";
import { attempt } from "~/state/toast";

export type TerminalInsertResult = { ok: true } | { ok: false; reason: string };

export interface XtermApi {
  clear(): void;
  focus(): void;
  size(): TerminalSize;
  selectAll(): void;
  selection(): string;
  paste(text: string): void;
  /** Safely inserts text without executing it, checking bracketed paste mode. */
  insert(text: string): TerminalInsertResult;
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
    // A list of fonts ("Fira Code, monospace") goes as it is; one name is quoted, for the spaces in it.
    fontFamily: family ? `${/[,"']/.test(family) ? family : `"${family}"`}, ${stack}` : stack,
    fontSize: getSetting("terminalFontSize"),
    scrollback: getSetting("terminalScrollback"),
  };
}

/** How long opening waits for the web fonts; one that comes later is measured then. */
const FONTS_MS = 500;

/** Loads the terminal's web fonts (matching @font-face in index.css) before xterm measures cell widths. */
function loadTerminalFonts(fontSize: number, fontFamily: string): Promise<unknown> {
  const specs = [
    `${fontSize}px ${fontFamily}`,
    `${fontSize}px "Maple Mono"`,
    `700 ${fontSize}px "Maple Mono"`,
    `${fontSize}px "Symbols Nerd Font Mono"`,
  ];
  return Promise.all([...specs.map((spec) => document.fonts.load(spec).catch(() => {})), document.fonts.ready]);
}

/**
 * How often at most a resize goes to the node while the pane is dragged: the
 * node handles input and resizes in turn, and a tmux resize takes over 100 ms,
 * so one per frame would hold typing up for seconds.
 */
const RESIZE_MS = 150;

/**
 * How long to wait after the terminal's first output for the shell to enable
 * bracketed paste mode (DECSET 2004) before falling back to plain-mode insert.
 */
const INSERT_GRACE_MS = 1200;

/** Makes the paths a line of output shows clickable, over the cells they take: a CJK character takes two. */
function pathLinkProvider(term: Terminal, open: (path: string, line?: number) => void) {
  return term.registerLinkProvider({
    provideLinks(y, callback) {
      const buffer = term.buffer.active;
      const line = buffer.getLine(y - 1)!;
      const cell = buffer.getNullCell();
      const cells: Cell[] = [];
      for (let x = 0; x < line.length; x++) {
        line.getCell(x, cell);
        cells.push({ chars: cell.getChars(), width: cell.getWidth() });
      }
      callback(
        pathLinks(cells).map((link) => ({
          text: link.text,
          range: { start: { x: link.start, y }, end: { x: link.end, y } },
          activate: () => open(link.path, link.line),
        })),
      );
    },
  });
}

/** A URL in the output opens in the browser; the desktop app's window has none of its own to open it in. */
function openUrl(uri: string) {
  if (isDesktop()) void attempt("无法打开链接", () => desktopOpenExternal(uri));
  else window.open(uri, "_blank", "noopener");
}

/**
 * Keeps a selection in place while the program in the terminal has the mouse.
 * xterm drops the selection with every mouse event it reports, so one forced
 * with Option or Shift would be gone at the next move of the pointer, or at the
 * right click that is to copy it. A plain click still reaches the program and
 * clears it. On a Mac, Ctrl+click is a right click that xterm takes for a left one.
 */
function keepSelection(t: Terminal, host: HTMLElement): () => void {
  const onMove = (e: MouseEvent) => {
    if (e.buttons === 0 && t.modes.mouseTrackingMode !== "none" && t.hasSelection()) e.stopPropagation();
  };
  const onDown = (e: MouseEvent) => {
    if ((e.button === 2 || (isMac && e.button === 0 && e.ctrlKey)) && t.hasSelection()) {
      e.preventDefault();
      e.stopPropagation();
    }
  };
  host.addEventListener("mousemove", onMove, { capture: true });
  host.addEventListener("mousedown", onDown, { capture: true });
  return () => {
    host.removeEventListener("mousemove", onMove, { capture: true });
    host.removeEventListener("mousedown", onDown, { capture: true });
  };
}

/** A touch screen types through MobileTerminalBar: focusing xterm's hidden textarea would raise a keyboard without IME. */
const touch = () => matchMedia("(pointer: coarse)").matches;

/**
 * One terminal's screen, flat on the page, attached for as long as it is
 * shown: it follows the theme and the terminal settings without reattaching.
 */
export function XtermView(p: {
  nodeId: string;
  name: string;
  /** The node's tmux has its history and takes the wheel's own keys. */
  wheelKeys: boolean;
  /** Takes the keyboard when set, at mount or later, then calls onFocused. */
  autoFocus?: boolean;
  onFocused?: () => void;
  /** The live terminal's api, and undefined once it is gone. */
  onApi?: (api: XtermApi | undefined) => void;
  onOpenPath?: (path: string, line?: number) => void;
  /** Called on TERMINAL_FIND_KEYS in the terminal (⌘F on a Mac, Ctrl+Shift+F elsewhere), instead of the browser's find. */
  onFind?: () => void;
  /** When opening it began, by performance.now(), if that was before the view mounted. */
  openedAt?: number;
  /** Fired once the terminal is attached and has finished rendering its first non-empty snapshot or prompt output. */
  onReady?: () => void;
}) {
  const host = useRef<HTMLDivElement>(null);
  const term = useRef<Terminal>(null);
  const callbacks = useRef(p);
  callbacks.current = p;
  // The selection the context menu opened on, which output or a reconnect may clear before 复制 is picked.
  const [selected, setSelected] = useState("");
  const socketRef = useRef<TerminalSocket>(null);
  const [status, setStatus] = useState<TerminalStatus>({ kind: "connecting" });
  const { nodeId, name, autoFocus } = p;

  useEffect(() => {
    const mounted = performance.now();
    logOpen(name);
    setStatus({ kind: "connecting" });
    const initial = settingsOptions();
    const t = new Terminal({
      allowProposedApi: true,
      cursorInactiveStyle: "outline",
      lineHeight: 1.0,
      drawBoldTextInBrightColors: false,
      macOptionIsMeta: true,
      // Option+drag selects while a program has the mouse, as Shift+drag does elsewhere.
      macOptionClickForcesSelection: true,
      theme: xtermTheme(),
      ...initial,
    });
    const fit = new FitAddon();
    const search = new SearchAddon();
    t.loadAddon(fit);
    t.loadAddon(search);
    t.loadAddon(new WebLinksAddon((_, uri) => openUrl(uri)));
    t.loadAddon(new Unicode11Addon());
    t.unicode.activeVersion = "11";
    term.current = t;

    const element = host.current!;
    const releaseSelection = keepSelection(t, element);

    // Fitted only while shown: a hidden pane measures 0×0, which fits to 2×1 and would squash the shell's lines.
    let disposed = false;
    let opened = false;
    let shown!: () => void;
    const sized = new Promise<void>((resolve) => (shown = resolve));
    let frame = 0;
    const resized = new ResizeObserver(([entry]) => {
      const { width, height } = entry!.contentRect;
      if (width === 0 || height === 0) return;
      shown();
      if (!opened) return;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => fit.fit());
    });
    resized.observe(host.current!);

    // Forces xterm's CharSizeService to re-measure and redraw when a font face finishes loading late.
    const remeasure = () => {
      if (disposed || !opened) return;
      const family = t.options.fontFamily;
      t.options.fontFamily = family === "monospace" ? "ui-monospace" : "monospace";
      t.options.fontFamily = family;
      t.clearTextureAtlas();
      if (host.current!.clientWidth > 0 && host.current!.clientHeight > 0) fit.fit();
    };
    // Not on the set's loadingdone event: Safari never fires it, and elsewhere it waits for every font of the page.
    for (const face of document.fonts) {
      if (face.status === "loaded") continue;
      const family = face.family.replace(/["']/g, "");
      face.loaded.then(
        () => t.options.fontFamily!.includes(family) && remeasure(),
        () => {}, // the fallback font stays
      );
    }

    // Open and attach once sized and measured in the web font: the start tells the node how big to make the pty.
    // Fonts still on their way on a slow network are measured by remeasure, each once it is in.
    const fonts = loadTerminalFonts(initial.fontSize!, initial.fontFamily!).then(() => logStep(name, "fonts loaded", mounted));
    const fontsWait = new Promise<void>((resolve) => setTimeout(resolve, FONTS_MS));
    const ready = Promise.all([sized, Promise.race([fonts, fontsWait])]).then(() => {
      if (disposed) return;
      logStep(name, "sized, fonts loaded or given up on", mounted);
      t.open(host.current!);
      opened = true;
      const webgl = new WebglAddon();
      webgl.onContextLoss(() => webgl.dispose());
      t.loadAddon(webgl);
      fit.fit();
      if (callbacks.current.autoFocus && !touch()) t.focus();
    });

    const links = p.onOpenPath && pathLinkProvider(t, (path, line) => callbacks.current.onOpenPath!(path, line));
    t.attachCustomKeyEventHandler((e) => {
      const action = terminalKeyAction(e, {
        hasSelection: t.hasSelection(),
        canFind: !!callbacks.current.onFind,
      });
      switch (action) {
        case "xterm":
          return true;
        case "find":
          e.preventDefault();
          callbacks.current.onFind!();
          return false;
        case "browser-paste":
          return false;
        case "copy":
        case "copy-clear":
          e.preventDefault();
          void attempt("无法复制", async () => {
            await copyText(t.getSelection(), t.textarea!);
            // Only once copied: a refused copy can be tried again.
            if (action === "copy-clear") t.clearSelection();
          });
          return false;
        case "consume":
          e.preventDefault();
          return false;
      }
    });

    const size = () => create(TerminalSizeSchema, { cols: t.cols, rows: t.rows });
    const encoder = new TextEncoder();
    // Counts in-flight snapshot writes so replayed DA/DSR/OSC queries do not send stale answers back to the PTY.
    let replayPending = 0;
    // Wait until snapshot replay finishes and either bracketed paste mode turns on
    // or a short grace period elapses after first output (for shells without DECSET 2004).
    let insertReady = false;
    let graceTimer: ReturnType<typeof setTimeout> | undefined;
    const notifyInsertReady = () => {
      if (insertReady) return;
      insertReady = true;
      clearTimeout(graceTimer);
      graceTimer = undefined;
      callbacks.current.onReady?.();
    };
    const checkInsertReady = () => {
      if (insertReady || replayPending > 0) return;
      if (t.modes.bracketedPasteMode) {
        notifyInsertReady();
        return;
      }
      graceTimer ??= setTimeout(notifyInsertReady, INSERT_GRACE_MS);
    };
    let drawn = false;
    const logFirstDraw = () => {
      if (drawn) return;
      drawn = true;
      const sub = t.onRender(() => {
        sub.dispose();
        logStep(name, "first screen drawn", mounted);
      });
    };
    // Whether tmux may be showing its history, where typed keys would be its own.
    let mayBeScrolled = true;
    const socket = attachTerminal(
      nodeId,
      name,
      {
        size,
        snapshot: (data) => {
          t.reset();
          // tmux stays where it was scrolled to while nobody is attached.
          mayBeScrolled = true;
          logFirstDraw();
          if (data.length === 0) return;
          replayPending++;
          t.write(data, () => {
            replayPending = Math.max(0, replayPending - 1);
            checkInsertReady();
          });
        },
        output: (data) => {
          if (!insertReady && data.length > 0) t.write(data, checkInsertReady);
          else t.write(data);
        },
        exited: (code) => t.write(`\r\n\x1b[2m[进程已退出，退出码 ${code}]\x1b[0m`),
        status: setStatus,
      },
      ready,
    );
    socketRef.current = socket;
    // A program that has the mouse gets the wheel from xterm; without tmux, xterm scrolls its own history.
    const tmuxTakesWheel = () =>
      callbacks.current.wheelKeys && t.buffer.active.type === "alternate" && t.modes.mouseTrackingMode === "none";
    const wheel = new WheelLines();
    let wheelFrame = 0;
    const sendWheel = () => {
      cancelAnimationFrame(wheelFrame);
      wheelFrame = 0;
      const keys = wheel.take(t.rows);
      if (keys === "" || !socket.attached()) return;
      // The text under the highlight is about to move.
      t.clearSelection();
      mayBeScrolled = true;
      socket.input(encoder.encode(keys));
    };
    // Typing returns to the prompt first, as it does in a terminal that scrolls by itself.
    const type = (data: string) => {
      if (wheelFrame !== 0) sendWheel();
      const end = mayBeScrolled && callbacks.current.wheelKeys;
      mayBeScrolled = false;
      socket.input(encoder.encode(end ? WHEEL_END + data : data));
    };
    t.attachCustomWheelEventHandler((e) => {
      const mouse = t.modes.mouseTrackingMode !== "none";
      // Input waits for a reconnect, but scrolling is for the screen of now: replayed later it would jump about.
      if ((mouse || t.buffer.active.type === "alternate") && !socket.attached()) {
        e.preventDefault();
        return false;
      }
      // Sideways or with Shift there is nothing to scroll.
      if (!tmuxTakesWheel() || e.deltaY === 0 || e.shiftKey) return true;
      e.preventDefault();
      wheel.add(e, t.element!.clientHeight / t.rows, t.rows);
      wheelFrame ||= requestAnimationFrame(sendWheel);
      return false;
    });
    // Ctrl+wheel, a pinch on a trackpad too, is the browser's zoom unless a program has the mouse:
    // xterm would scroll with it and keep it from the browser.
    const zoom = (e: WheelEvent) => {
      if (e.ctrlKey && t.modes.mouseTrackingMode === "none") e.stopPropagation();
    };
    element.addEventListener("wheel", zoom, { capture: true, passive: true });
    t.onData((data) => {
      if (isTerminalResponse(data)) {
        if (replayPending === 0) socket.input(encoder.encode(data));
        return;
      }
      type(data);
    });
    t.onBinary((data) => {
      if (replayPending > 0) return;
      socket.input(Uint8Array.from(data, (c) => c.charCodeAt(0)));
    });
    // The screen follows the pane at once; the node hears the size it settled on at most every RESIZE_MS.
    let resizing: ReturnType<typeof setTimeout> | undefined;
    t.onResize(() => {
      resizing ??= setTimeout(() => {
        resizing = undefined;
        socket.resize(size());
      }, RESIZE_MS);
    });

    const themed = new MutationObserver(() => (t.options.theme = xtermTheme()));
    themed.observe(document.documentElement, { attributes: true, attributeFilter: ["class", "data-theme"] });
    const unsubscribe = onSettingsChange(() => {
      const next = settingsOptions();
      t.options = next;
      if (opened && host.current!.clientWidth > 0 && host.current!.clientHeight > 0) {
        void loadTerminalFonts(next.fontSize!, next.fontFamily!).then(remeasure);
      }
    });

    callbacks.current.onApi?.({
      clear: () => t.clear(),
      focus: () => {
        if (!touch()) t.focus();
      },
      size,
      selectAll: () => t.selectAll(),
      selection: () => t.getSelection(),
      paste: (text) => t.paste(text),
      insert: (text) => {
        const plan = planTerminalInsert(text, t.modes.bracketedPasteMode);
        if (plan.kind === "refuse") return { ok: false, reason: plan.reason };
        if (plan.kind === "paste") t.paste(plan.text);
        else type(plan.text);
        return { ok: true };
      },
      send: type,
      search,
    });

    return () => {
      disposed = true;
      callbacks.current.onApi?.(undefined);
      clearTimeout(graceTimer);
      clearTimeout(resizing);
      cancelAnimationFrame(frame);
      cancelAnimationFrame(wheelFrame);
      element.removeEventListener("wheel", zoom, { capture: true });
      unsubscribe();
      themed.disconnect();
      resized.disconnect();
      releaseSelection();
      links?.dispose();
      socket.close();
      t.dispose();
      term.current = null;
    };
  }, [nodeId, name]);

  useEffect(() => {
    if (!autoFocus) return;
    if (!touch()) term.current!.focus();
    callbacks.current.onFocused?.();
  }, [autoFocus, name]);

  const run = (action: (t: Terminal) => void) => () => {
    action(term.current!);
    term.current!.focus();
  };
  // The clipboard may be refused: a denied permission, or a WebView without it.
  const copy = () => {
    void attempt("无法复制", () => copyText(selected, term.current!.textarea!));
    term.current!.focus();
  };
  const paste = async () => {
    const text = await attempt("无法读取剪贴板", () => navigator.clipboard.readText());
    if (text !== undefined) run((t) => t.paste(text))();
  };

  const retry = () => {
    socketRef.current!.retry();
    if (!touch()) term.current!.focus();
  };

  return (
    <div className="relative h-full w-full">
      <TerminalNotice status={status} since={p.openedAt} onRetry={retry} />
      <ContextMenu onOpenChange={(open) => {
          if (open) setSelected(term.current!.getSelection());
          // xterm put the selection in its textarea for the browser's own menu; left there, it could be copied later.
          else term.current!.textarea!.value = "";
        }}>
        <ContextMenuTrigger
          render={<div data-terminal={name} className="h-full w-full overflow-hidden bg-(--terminal-background) px-3 pt-3 pb-1" />}
        >
          <div ref={host} className="h-full w-full overflow-hidden" />
        </ContextMenuTrigger>
        <ContextMenuPopup className="w-40">
          <ContextMenuItem disabled={!selected} onClick={copy}>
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
    </div>
  );
}

import { FitAddon } from "@xterm/addon-fit";
import { Terminal as XTerm, type ITheme } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { useEffect, useRef } from "react";

import { create } from "@bufbuild/protobuf";
import { TerminalSizeSchema } from "@molchuan/proto/node/v1/terminal";

import { attachTerminal } from "~/lib/terminalSocket";

const light: ITheme = {
  foreground: "#1f2328",
  cursor: "#1f2328",
  selectionBackground: "#0969da33",
  black: "#24292f",
  red: "#cf222e",
  green: "#116329",
  yellow: "#4d2d00",
  blue: "#0969da",
  magenta: "#8250df",
  cyan: "#1b7c83",
  white: "#6e7781",
  brightBlack: "#57606a",
  brightRed: "#a40e26",
  brightGreen: "#1a7f37",
  brightYellow: "#633c01",
  brightBlue: "#218bff",
  brightMagenta: "#a475f9",
  brightCyan: "#3192aa",
  brightWhite: "#8c959f",
};

const dark: ITheme = {
  foreground: "#e6edf3",
  cursor: "#e6edf3",
  selectionBackground: "#388bfd40",
  black: "#484f58",
  red: "#ff7b72",
  green: "#3fb950",
  yellow: "#d29922",
  blue: "#58a6ff",
  magenta: "#bc8cff",
  cyan: "#39c5cf",
  white: "#b1bac4",
  brightBlack: "#6e7681",
  brightRed: "#ffa198",
  brightGreen: "#56d364",
  brightYellow: "#e3b341",
  brightBlue: "#79c0ff",
  brightMagenta: "#d2a8ff",
  brightCyan: "#56d4dd",
  brightWhite: "#ffffff",
};

/** The palette of the app's theme, on the background the terminal sits on. */
function themeOf(el: HTMLElement): ITheme {
  const palette = document.documentElement.classList.contains("dark") ? dark : light;
  return { ...palette, background: rgbOf(getComputedStyle(el).backgroundColor) };
}

/** Converts any CSS color, like the theme's oklch ones, to the rgb xterm reads. */
function rgbOf(color: string): string {
  const ctx = document.createElement("canvas").getContext("2d")!;
  ctx.fillStyle = color;
  ctx.fillRect(0, 0, 1, 1);
  const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data;
  return `rgb(${r}, ${g}, ${b})`;
}

/** One terminal's screen, attached for as long as it is shown. */
export function TerminalPane({ nodeId, name }: { nodeId: string; name: string }) {
  const host = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = host.current!;
    const term = new XTerm({
      cursorBlink: true,
      fontFamily: getComputedStyle(document.documentElement).getPropertyValue("--font-mono") || "ui-monospace, monospace",
      fontSize: 12.5,
      scrollback: 5_000,
      theme: themeOf(el),
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(el);
    fit.fit();

    const encoder = new TextEncoder();
    const socket = attachTerminal(nodeId, name, {
      size: () => create(TerminalSizeSchema, { cols: term.cols, rows: term.rows }),
      snapshot: (data) => {
        term.reset();
        term.write(data);
      },
      output: (data) => term.write(data),
      exited: (code) => term.write(`\r\n\x1b[2m[进程已退出，退出码 ${code}]\x1b[0m\r\n`),
    });
    term.onData((data) => socket.input(encoder.encode(data)));
    term.onBinary((data) => socket.input(Uint8Array.from(data, (c) => c.charCodeAt(0))));
    term.onResize(({ cols, rows }) => socket.resize(create(TerminalSizeSchema, { cols, rows })));

    const resized = new ResizeObserver(() => fit.fit());
    resized.observe(el);
    const themed = new MutationObserver(() => (term.options.theme = themeOf(el)));
    themed.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    term.focus();

    return () => {
      themed.disconnect();
      resized.disconnect();
      socket.close();
      term.dispose();
    };
  }, [nodeId, name]);

  return <div ref={host} className="h-full min-h-0 w-full bg-background" data-terminal={name} />;
}

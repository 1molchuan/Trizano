// Links that open a node's folders and files in an editor on the device the
// browser runs on, over ssh when the node is another machine. The URL forms
// follow t3code (MIT License, see web/LICENSE-t3code):
// packages/contracts/src/editor.ts (buildRemoteOpenUrl) and
// apps/web/src/remoteOpen.ts; the editor marks are from its
// apps/web/src/components/Icons.tsx.

import { WavesIcon } from "lucide-react";
import type { ComponentType } from "react";

import type { Node } from "@molchuan/proto/hub/v1/node";

import { useMediaQuery } from "~/hooks/useMediaQuery";
import { desktopOpenExternal, isDesktop } from "~/lib/desktop";
import { getSetting, type EditorId } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { nodeIdOf } from "~/state/store";

type Icon = ComponentType<{ className?: string }>;

// VS Code's mark, in one color.
const VSCODE_PATH =
  "M70.912 99.317a6.223 6.223 0 0 0 4.96-.19l20.589-9.907A6.25 6.25 0 0 0 100 83.587V16.413a6.25 6.25 0 0 0-3.54-5.632L75.874.874a6.226 6.226 0 0 0-7.104 1.21L29.355 38.04 12.187 25.01a4.162 4.162 0 0 0-5.318.236l-5.506 5.009a4.168 4.168 0 0 0-.004 6.162L16.247 50 1.36 63.583a4.168 4.168 0 0 0 .004 6.162l5.506 5.01a4.162 4.162 0 0 0 5.318.236l17.168-13.032L68.77 97.917a6.217 6.217 0 0 0 2.143 1.4ZM75.015 27.3 45.11 50l29.906 22.701V27.3Z";

const VSCodeIcon: Icon = ({ className }) => (
  <svg viewBox="0 0 100 100" className={className} aria-hidden>
    <path fill="#007ACC" fillRule="evenodd" clipRule="evenodd" d={VSCODE_PATH} />
  </svg>
);

const VSCodeInsidersIcon: Icon = ({ className }) => (
  <svg viewBox="0 0 100 100" className={className} aria-hidden>
    <path fill="#24BFA5" fillRule="evenodd" clipRule="evenodd" d={VSCODE_PATH} />
  </svg>
);

const CursorIcon: Icon = ({ className }) => (
  <svg viewBox="0 0 466.73 532.09" className={cn("fill-foreground", className)} aria-hidden>
    <path d="M457.43,125.94L244.42,2.96c-6.84-3.95-15.28-3.95-22.12,0L9.3,125.94c-5.75,3.32-9.3,9.46-9.3,16.11v247.99c0,6.65,3.55,12.79,9.3,16.11l213.01,122.98c6.84,3.95,15.28,3.95,22.12,0l213.01-122.98c5.75-3.32,9.3-9.46,9.3-16.11v-247.99c0-6.65-3.55-12.79-9.3-16.11h-.01ZM444.05,151.99l-205.63,356.16c-1.39,2.4-5.06,1.42-5.06-1.36v-233.21c0-4.66-2.49-8.97-6.53-11.31L24.87,145.67c-2.4-1.39-1.42-5.06,1.36-5.06h411.26c5.84,0,9.49,6.33,6.57,11.39h-.01Z" />
  </svg>
);

const ZedIcon: Icon = ({ className }) => (
  <svg viewBox="0 0 96 96" className={className} aria-hidden>
    <path
      fill="currentColor"
      fillRule="evenodd"
      clipRule="evenodd"
      d="M9 6a3 3 0 0 0-3 3v66H0V9a9 9 0 0 1 9-9h80.379c4.009 0 6.016 4.847 3.182 7.682L43.055 57.187H57V51h6v7.688a4.5 4.5 0 0 1-4.5 4.5H37.055L26.743 73.5H73.5V36h6v37.5a6 6 0 0 1-6 6H20.743L10.243 90H87a3 3 0 0 0 3-3V21h6v66a9 9 0 0 1-9 9H6.621c-4.009 0-6.016-4.847-3.182-7.682L52.757 39H39v6h-6v-7.5a4.5 4.5 0 0 1 4.5-4.5h21.257l10.5-10.5H22.5V60h-6V22.5a6 6 0 0 1 6-6h52.757L85.757 6H9Z"
    />
  </svg>
);

export const EDITORS: { id: EditorId; title: string; scheme: string; icon: Icon }[] = [
  { id: "vscode", title: "VS Code", scheme: "vscode", icon: VSCodeIcon },
  { id: "cursor", title: "Cursor", scheme: "cursor", icon: CursorIcon },
  { id: "windsurf", title: "Windsurf", scheme: "windsurf", icon: WavesIcon },
  { id: "vscode-insiders", title: "VS Code Insiders", scheme: "vscode-insiders", icon: VSCodeInsidersIcon },
  { id: "zed", title: "Zed", scheme: "zed", icon: ZedIcon },
];

export function editorOf(id: EditorId) {
  return EDITORS.find((e) => e.id === id)!;
}

/** host null: the browser runs on the machine itself. */
export interface OpenTarget {
  host: string | null;
  path: string;
  line?: number;
  directory: boolean;
}

function encodedPath(path: string): string {
  return path.split("/").map(encodeURIComponent).join("/");
}

/** "user@host" or "host" as Remote-SSH's authority; it splits on "+", so a destination holding one goes as hex JSON. */
function remoteSshDestination(host: string): string {
  if (!host.includes("+")) return host;
  const at = host.lastIndexOf("@");
  const target = at === -1 ? { hostName: host } : { hostName: host.slice(at + 1), user: host.slice(0, at) };
  return Array.from(new TextEncoder().encode(JSON.stringify(target)), (b) => b.toString(16).padStart(2, "0")).join("");
}

export function openInUrl(editor: EditorId, t: OpenTarget): string {
  const path = encodedPath(t.path);
  if (editor === "zed") {
    if (t.host === null) return `zed://file${path}`;
    const at = t.host.lastIndexOf("@");
    // Zed reads the destination as ssh userinfo, so the "@" stays literal.
    const dest =
      at === -1 ? encodeURIComponent(t.host) : `${encodeURIComponent(t.host.slice(0, at))}@${encodeURIComponent(t.host.slice(at + 1))}`;
    return `zed://ssh/${dest}${path}`;
  }
  const { scheme } = editorOf(editor);
  if (t.host === null) return `${scheme}://file${path}${t.line ? `:${t.line}:1` : ""}`;
  // A bare remote path opens as a folder, a position makes it a file; without
  // windowId=_blank a folder replaces the last active window.
  const position = t.directory ? "?windowId=_blank" : `:${t.line ?? 1}:1`;
  return `${scheme}://vscode-remote/ssh-remote+${encodeURIComponent(remoteSshDestination(t.host))}${path}${position}`;
}

const LOOPBACK = new Set(["localhost", "127.0.0.1"]);

/** Where this device reaches the node over ssh: its setting, else `defaultEditorHost`. */
export function editorHost(node: Node): string | null {
  return getSetting("editorHosts")[nodeIdOf(node.name)] || defaultEditorHost(node);
}

/** The hub's ssh destination, or the page's host for the hub's own machine; null when that is this device. */
export function defaultEditorHost(node: Node): string | null {
  if (node.sshHost) return node.sshHost;
  return LOOPBACK.has(location.hostname) ? null : `${node.info!.user}@${location.hostname}`;
}

export function openIn(editor: EditorId, node: Node, absPath: string, opts: { line?: number; directory?: boolean } = {}) {
  const url = openInUrl(editor, { host: editorHost(node), path: absPath, line: opts.line, directory: opts.directory ?? false });
  if (isDesktop()) {
    void desktopOpenExternal(url);
    return;
  }
  const a = document.createElement("a");
  a.href = url;
  a.click();
}

/** Phones have no editor to take the links, so they get no such entries. */
export function useCanOpenIn(): boolean {
  return !useMediaQuery({ max: "md", pointer: "coarse" });
}

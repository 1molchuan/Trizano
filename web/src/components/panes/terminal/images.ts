import type { ClipboardEvent } from "react";

import { isImageMime, transferFiles, uploadAttachment } from "~/lib/uploads";

export function pasteTerminalImages(e: ClipboardEvent, upload: (files: File[]) => void) {
  const images = transferFiles(e.clipboardData).filter((file) => isImageMime(file.type));
  if (!images.length) return;
  // Capture before xterm pastes the clipboard's alternate text representation.
  e.preventDefault();
  e.stopPropagation();
  upload(images);
}

/** The context menu has no native paste event. Prefer the image over alternate text. */
export async function readTerminalClipboard(): Promise<File[] | string> {
  if (!navigator.clipboard.read) return navigator.clipboard.readText();
  const items = await navigator.clipboard.read();
  const files: File[] = [];
  for (const item of items) {
    const type = item.types.find(isImageMime);
    if (type) files.push(new File([await item.getType(type)], "", { type }));
  }
  if (files.length) return files;
  const text = items.find((item) => item.types.includes("text/plain"));
  return text ? (await text.getType("text/plain")).text() : "";
}

/** Keep simple paths bare for native TUIs that recognize pasted image paths. */
export function terminalPath(path: string): string {
  if (/[\x00-\x1f\x7f-\x9f]/.test(path)) throw new Error("图片路径含有终端控制字符");
  if (/^[\w./:@+-]+$/.test(path)) return path;
  if (/^(?:[a-z]:[\\/]|\\\\)/i.test(path)) {
    if (/["$%`!]/.test(path)) throw new Error("图片路径含有 Windows 终端特殊字符");
    return `"${path}"`;
  }
  return `'${path.replaceAll("'", "'\\''")}'`;
}

export async function uploadTerminalImage(nodeId: string, file: File): Promise<string> {
  const { path } = await uploadAttachment(nodeId, file, { includePath: true });
  if (!path) throw new Error("节点未返回图片路径，请更新节点程序");
  return terminalPath(path);
}

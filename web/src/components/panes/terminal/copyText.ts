/**
 * Puts text on the system clipboard, and rejects when the browser refuses.
 * Over plain HTTP there is no navigator.clipboard, so the browser's copy
 * command runs instead, on the terminal's own textarea: focusing another one
 * would report a lost focus to the program in the terminal.
 */
export async function copyText(text: string, textarea: HTMLTextAreaElement): Promise<void> {
  // Typed as always there, but missing outside a secure context.
  if (navigator.clipboard as Clipboard | undefined) return navigator.clipboard.writeText(text);

  // Ahead of xterm's own copy handler, which would copy the selection of now, not the text asked for.
  const fill = (e: ClipboardEvent) => {
    e.clipboardData!.setData("text/plain", text);
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  // Safari runs the command only with something selected.
  textarea.value = text;
  textarea.focus({ preventScroll: true });
  textarea.select();
  document.addEventListener("copy", fill, { capture: true });
  let copied = false;
  try {
    copied = document.execCommand("copy");
  } finally {
    document.removeEventListener("copy", fill, { capture: true });
    textarea.value = "";
  }
  if (!copied) throw new Error("浏览器拒绝写入剪贴板，可改用 HTTPS 访问后重试");
}

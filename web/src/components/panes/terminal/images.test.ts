import type { ClipboardEvent } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { pasteTerminalImages, terminalPath, uploadTerminalImage } from "./images";

afterEach(() => vi.unstubAllGlobals());

describe("terminal images", () => {
  it("inserts a path on the selected node, without a newline or shell expansion", async () => {
    const fetch = vi.fn(async () => Response.json({ path: "/tmp/a b/'file$.png" }));
    vi.stubGlobal("fetch", fetch);
    const image = new File(["image"], "test.png", { type: "image/png" });
    expect(await uploadTerminalImage("remote", image)).toBe("'/tmp/a b/'\\''file$.png'");
    expect(fetch).toHaveBeenCalledWith("/nodes/remote/attachments?name=test.png&includePath=1", expect.objectContaining({ body: image }));
    expect(terminalPath("/tmp/shot.png")).toBe("/tmp/shot.png");
    expect(terminalPath("C:\\My Files\\shot.png")).toBe('"C:\\My Files\\shot.png"');
    expect(() => terminalPath("/tmp/shot\r.png")).toThrow();
    expect(() => terminalPath("/tmp/shot\x1b[201~.png")).toThrow();
    vi.stubGlobal("fetch", async () => Response.json({ id: "old" }));
    await expect(uploadTerminalImage("remote", image)).rejects.toThrow("节点未返回图片路径");
  });

  it("only takes over the paste event for images", () => {
    const files: File[] = [];
    const e = { clipboardData: { files }, preventDefault: vi.fn(), stopPropagation: vi.fn() } as unknown as ClipboardEvent;
    const upload = vi.fn();
    pasteTerminalImages(e, upload);
    expect(e.preventDefault).not.toHaveBeenCalled();
    files.push(new File(["image"], "shot.png", { type: "image/png" }));
    pasteTerminalImages(e, upload);
    expect(e.preventDefault).toHaveBeenCalledOnce();
    expect(e.stopPropagation).toHaveBeenCalledOnce();
    expect(upload).toHaveBeenCalledExactlyOnceWith(files);
  });
});

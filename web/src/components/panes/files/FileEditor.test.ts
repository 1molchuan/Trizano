import { describe, expect, it, vi } from "vitest";

vi.mock("~/rpc/client", () => ({}));

import { isFileEditMode, panes } from "~/state/panes";

import { shouldEditFile } from "./FileEditor";

describe("shouldEditFile", () => {
  const base = {
    path: "src/app.ts",
    mobile: false,
    previewFirst: true,
    editing: false,
    reviewing: false,
    dirty: false,
  };

  it("opens workspace files in preview by default in the session files pane", () => {
    expect(shouldEditFile(base)).toBe(false);
  });

  it("opens in the editor once the user enters edit mode", () => {
    expect(shouldEditFile({ ...base, editing: true })).toBe(true);
  });

  it("opens directly in the editor when reviewing or dirty", () => {
    expect(shouldEditFile({ ...base, reviewing: true })).toBe(true);
    expect(shouldEditFile({ ...base, dirty: true })).toBe(true);
  });

  it("stays in preview on mobile or for external paths", () => {
    expect(shouldEditFile({ ...base, mobile: true, editing: true, reviewing: true, dirty: true })).toBe(false);
    expect(shouldEditFile({ ...base, path: "/etc/hosts", editing: true, reviewing: true, dirty: true })).toBe(false);
    expect(shouldEditFile({ ...base, path: "~/plan.md", editing: true, reviewing: true, dirty: true })).toBe(false);
  });

  it("returns to preview when a tab is closed and opened again", () => {
    const key = "n1/workspaces/w1";
    const path = "src/reopen.ts";
    panes.showFile(key, path);
    panes.setFileEditMode(key, path, true);
    expect(shouldEditFile({ ...base, path, editing: isFileEditMode(key, path) })).toBe(true);

    panes.closeFile(key, path);
    panes.showFile(key, path);
    expect(shouldEditFile({ ...base, path, editing: isFileEditMode(key, path) })).toBe(false);
  });
});

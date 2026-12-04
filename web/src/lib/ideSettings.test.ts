import { beforeEach, describe, expect, it, vi } from "vitest";

import { DEFAULT_SETTINGS, type DeviceSettings } from "./settings";

let held: Map<string, string>;

beforeEach(() => {
  held = new Map();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (k: string) => held.get(k) ?? null,
      setItem: (k: string, v: string) => void held.set(k, v),
      removeItem: (k: string) => void held.delete(k),
    },
    addEventListener: () => {},
    removeEventListener: () => {},
  });
  vi.resetModules();
});

describe("ideSettings", () => {
  it("round-trips known VS Code keys and DeviceSettings values", async () => {
    const mod = await import("./ideSettings");
    const custom: DeviceSettings = {
      ...DEFAULT_SETTINGS,
      ideActivityBarLocation: "default",
      ideSideBarLocation: "right",
      ideStatusBarVisible: false,
      ideMenuBarVisibility: "compact",
      ideAuxDefaultVisible: false,
      idePanelDefaultVisible: true,
      editorTabSize: 4,
      editorInsertSpaces: false,
      editorMinimap: true,
      editorStickyScroll: false,
      codeFontSize: 15,
      codeFontFamily: "JetBrains Mono",
      codeWrap: true,
    };

    const json = mod.serializeIdeSettings(custom, {});
    const obj = JSON.parse(json) as Record<string, unknown>;
    expect(obj).toEqual({
      "workbench.activityBar.location": "default",
      "workbench.sideBar.location": "right",
      "workbench.statusBar.visible": false,
      "window.menuBarVisibility": "compact",
      "ide.auxDefaultVisible": false,
      "ide.panelDefaultVisible": true,
      "editor.tabSize": 4,
      "editor.insertSpaces": false,
      "editor.minimap.enabled": true,
      "editor.stickyScroll.enabled": false,
      "editor.fontSize": 15,
      "editor.fontFamily": "JetBrains Mono",
      "editor.wordWrap": "on",
    });

    const parsed = mod.parseIdeSettingsJson(json);
    expect(parsed.ok).toBe(true);
    if (!parsed.ok) return;
    expect(parsed.extra).toEqual({});
    expect({ ...DEFAULT_SETTINGS, ...parsed.settings }).toEqual(custom);
  });

  it("preserves unknown keys verbatim across save and reload", async () => {
    const mod = await import("./ideSettings");
    const settingsMod = await import("./settings");

    const input = JSON.stringify({
      "workbench.activityBar.location": "hidden",
      "editor.wordWrap": "on",
      "files.autoSave": "afterDelay",
      "custom.nested": { enabled: true, list: [1, 2] },
    });
    mod.saveIdeSettingsJson(input);

    expect(settingsMod.getSetting("ideActivityBarLocation")).toBe("hidden");
    expect(settingsMod.getSetting("codeWrap")).toBe(true);
    expect(settingsMod.getSetting("editorTabSize")).toBe(DEFAULT_SETTINGS.editorTabSize);

    const out = JSON.parse(mod.serializeIdeSettings()) as Record<string, unknown>;
    expect(out["workbench.activityBar.location"]).toBe("hidden");
    expect(out["editor.wordWrap"]).toBe("on");
    expect(out["files.autoSave"]).toBe("afterDelay");
    expect(out["custom.nested"]).toEqual({ enabled: true, list: [1, 2] });
  });

  it("rejects invalid JSON and schema violations without modifying stored settings", async () => {
    const mod = await import("./ideSettings");
    const settingsMod = await import("./settings");

    expect(mod.parseIdeSettingsJson("{bad").ok).toBe(false);
    expect(mod.parseIdeSettingsJson("[]").ok).toBe(false);
    expect(mod.parseIdeSettingsJson('{"workbench.activityBar.location": "bottom"}').ok).toBe(false);
    expect(mod.parseIdeSettingsJson('{"editor.tabSize": 3}').ok).toBe(false);
    expect(mod.parseIdeSettingsJson('{"editor.fontSize": 24}').ok).toBe(false);
    expect(mod.parseIdeSettingsJson('{"editor.wordWrap": true}').ok).toBe(false);

    expect(() => mod.saveIdeSettingsJson('{"workbench.statusBar.visible": "yes"}')).toThrow();
    expect(settingsMod.getSetting("ideStatusBarVisible")).toBe(DEFAULT_SETTINGS.ideStatusBarVisible);
  });
});

import { describe, expect, it, vi } from "vitest";

import { DEFAULT_SETTINGS } from "~/lib/settings";

import { SECTIONS, SETTINGS_INDEX, searchSettings, sectionOf } from "./settingsIndex";

vi.mock("~/rpc/client", () => ({ hub: {}, nodeApi: () => ({}) }));

const kebab = (key: string) => key.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`);

describe("SETTINGS_INDEX", () => {
  it("lists every device setting under its row id", () => {
    const ids = new Set(SETTINGS_INDEX.map((e) => e.id));
    for (const key of Object.keys(DEFAULT_SETTINGS)) expect(ids).toContain(kebab(key));
  });

  it("has unique ids on known pages, and every page has an entry", () => {
    expect(new Set(SETTINGS_INDEX.map((e) => e.id)).size).toBe(SETTINGS_INDEX.length);
    for (const e of SETTINGS_INDEX) expect(sectionOf(e.section)).toBeDefined();
    for (const s of SECTIONS) expect(SETTINGS_INDEX.some((e) => e.section === s.id)).toBe(true);
  });
});

describe("searchSettings", () => {
  it("matches titles, page names and keywords, ignoring case", () => {
    expect(searchSettings("字号").map((e) => e.id)).toEqual(["ui-font-size", "code-font-size", "terminal-font-size"]);
    expect(searchSettings("终端").map((e) => e.section)).toContain("terminal");
    expect(searchSettings("VS CODE").map((e) => e.id)).toEqual(["editor"]);
    expect(searchSettings("没有这一项")).toEqual([]);
  });
});

describe("anchors", () => {
  it("lands on an element of its page for every entry of the pages listing no fixed rows", async () => {
    const { renderToStaticMarkup } = await import("react-dom/server");
    const { createElement } = await import("react");
    const { KeybindingSettings } = await import("./KeybindingSettings");
    const { AgentSettingsPage } = await import("./AgentSettings");
    const { WorkspaceSettings } = await import("./WorkspaceSettings");
    const pages = { keybindings: KeybindingSettings, agents: AgentSettingsPage, workspaces: WorkspaceSettings };
    for (const [section, Page] of Object.entries(pages)) {
      const html = renderToStaticMarkup(createElement(Page));
      for (const e of SETTINGS_INDEX.filter((e) => e.section === section)) expect(html).toContain(`id="${e.id}"`);
    }
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";

let held: Map<string, string>;
let listeners: Map<string, () => void>;

beforeEach(() => {
  held = new Map();
  listeners = new Map();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (k: string) => held.get(k) ?? null,
      setItem: (k: string, v: string) => void held.set(k, v),
      removeItem: (k: string) => void held.delete(k),
    },
    addEventListener: (type: string, f: () => void) => void listeners.set(type, f),
  });
  vi.useFakeTimers();
  vi.resetModules();
});

// Each test loads the module afresh, as a page load would.
const load = () => import("./panes");

describe("panes", () => {
  it("stacks under the last used column, three to a column, at most two columns", async () => {
    const { panes, usePanes, layoutOf } = await load();
    const layout = () => layoutOf(usePanes.getState(), "a");
    panes.open("a", "tasks");
    panes.open("a", "files");
    expect(layout().columns).toEqual([{ id: 0, panes: ["tasks", "files"], heights: [0.5, 0.5], width: 0 }]);
    panes.open("a", "terminal");
    expect(layout().columns[0]!.panes).toEqual(["tasks", "files", "terminal"]);
    expect(layout().columns[0]!.heights.map((h) => h.toFixed(3))).toEqual(["0.333", "0.333", "0.333"]);
    panes.open("a", "diff");
    expect(layout().columns.map((c) => c.panes)).toEqual([["tasks", "files", "terminal"], ["diff"]]);
    expect(layout().lastColumn).toBe(1);
  });

  it("goes to the other column when the last one is full, and replaces its bottom pane when both are", async () => {
    const { placed, EMPTY_LAYOUT } = await load();
    const full = { id: 0, panes: ["tasks", "files", "terminal"] as const, heights: [1 / 3, 1 / 3, 1 / 3], width: 0 };
    const twoColumns = {
      ...EMPTY_LAYOUT,
      columns: [
        { ...full, panes: [...full.panes] },
        { id: 1, panes: [], heights: [], width: 300 },
      ],
      lastColumn: 0,
    };
    expect(placed(twoColumns, "diff").columns[1]!.panes).toEqual(["diff"]);
    expect(placed(twoColumns, "diff").lastColumn).toBe(1);

    const bothFull = {
      columns: [
        { ...full, panes: [...full.panes] },
        { ...full, id: 1, panes: [...full.panes] },
      ],
      maximized: "terminal" as const,
      lastColumn: 0,
    };
    const next = placed(bothFull, "diff");
    expect(next.columns[0]!.panes).toEqual(["tasks", "files", "diff"]);
    expect(next.maximized).toBeNull();
  });

  it("keeps one pane of a kind and remembers its column as the last used", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.open("a", "terminal");
    panes.moveToOtherColumn("a", "terminal");
    expect(layoutOf(usePanes.getState(), "a").columns.map((c) => c.panes)).toEqual([["terminal"]]);
    panes.open("a", "files");
    panes.moveToOtherColumn("a", "files");
    expect(layoutOf(usePanes.getState(), "a").columns.map((c) => c.panes)).toEqual([["terminal"], ["files"]]);
    panes.open("a", "terminal");
    expect(layoutOf(usePanes.getState(), "a").lastColumn).toBe(0);
    panes.open("a", "diff");
    expect(layoutOf(usePanes.getState(), "a").columns.map((c) => c.panes)).toEqual([["terminal", "diff"], ["files"]]);
  });

  it("removes a column left empty and keeps the last used one pointing at the same column", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.open("a", "tasks");
    panes.open("a", "files");
    panes.moveToOtherColumn("a", "files");
    panes.toggle("a", "tasks");
    const layout = layoutOf(usePanes.getState(), "a");
    expect(layout.columns.map((c) => c.panes)).toEqual([["files"]]);
    expect(layout.lastColumn).toBe(0);
    panes.close("a", "files");
    expect(layoutOf(usePanes.getState(), "a")).toEqual({ columns: [], maximized: null, lastColumn: 0, touched: expect.any(Number) });
  });

  it("keeps a column's id when the column before it goes, so its panes stay mounted", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.open("a", "files");
    panes.open("a", "terminal");
    panes.moveToOtherColumn("a", "terminal");
    expect(layoutOf(usePanes.getState(), "a").columns.map((c) => c.id)).toEqual([0, 1]);
    panes.close("a", "files");
    expect(layoutOf(usePanes.getState(), "a").columns.map((c) => c.id)).toEqual([1]);
    panes.open("a", "diff");
    panes.moveToOtherColumn("a", "diff");
    expect(layoutOf(usePanes.getState(), "a").columns.map((c) => c.id)).toEqual([1, 0]);
  });

  it("restores a maximized pane when another opens, which would be hidden under it", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.open("a", "terminal");
    panes.maximize("a", "terminal");
    panes.open("a", "terminal");
    expect(layoutOf(usePanes.getState(), "a").maximized).toBe("terminal");
    panes.openFile("a", "local/w", "README.md");
    expect(layoutOf(usePanes.getState(), "a").maximized).toBeNull();
  });

  it("toggles a pane that is open but off screen into view instead of closing it", async () => {
    const { panes, usePanes, layoutOf, setView } = await load();
    const layout = () => layoutOf(usePanes.getState(), "a");
    panes.open("a", "files");
    panes.open("a", "terminal");
    panes.moveToOtherColumn("a", "terminal");
    setView("a", { mode: "overlay" });
    panes.toggle("a", "files");
    expect(layout().columns.map((c) => c.panes)).toEqual([["files"], ["terminal"]]);
    expect(layout().lastColumn).toBe(0);
    panes.maximize("a", "files");
    panes.toggle("a", "terminal");
    expect(layout()).toMatchObject({ maximized: null, lastColumn: 1 });
    panes.toggle("a", "terminal");
    expect(layout().columns.map((c) => c.panes)).toEqual([["files"]]);
  });

  it("puts the panes away as they are from the work rail and brings them back, the files pane when none is open", async () => {
    const { panes, usePanes, usePaneView, layoutOf, isShown } = await load();
    const layout = () => layoutOf(usePanes.getState(), "a");
    panes.toggleArea("a");
    expect(layout().columns.map((c) => c.panes)).toEqual([["files"]]);
    panes.open("a", "terminal");
    panes.maximize("a", "terminal");
    panes.toggleArea("a");
    expect(usePaneView.getState().a!.away).toBe(true);
    expect(layout()).toMatchObject({ columns: [{ panes: ["files", "terminal"] }], maximized: null });
    expect(isShown("a", "terminal")).toBe(false);
    // A pane's own toggle brings them back too, rather than closing it.
    panes.toggle("a", "files");
    expect(usePaneView.getState().a!.away).toBe(false);
    expect(isShown("a", "files")).toBe(true);
    panes.toggleArea("a");
    panes.toggleArea("a");
    expect(usePaneView.getState().a).toMatchObject({ away: false, latest: "files" });
    expect(layout().columns.map((c) => c.panes)).toEqual([["files", "terminal"]]);
  });

  it("maximizes the pane opened last, bringing the panes back, and restores it", async () => {
    const { panes, usePanes, usePaneView, layoutOf } = await load();
    panes.toggleMaximized("a");
    expect(layoutOf(usePanes.getState(), "a").maximized).toBeNull();
    panes.open("a", "diff");
    panes.open("a", "tasks");
    panes.setAway("a", true);
    panes.toggleMaximized("a");
    expect(layoutOf(usePanes.getState(), "a").maximized).toBe("tasks");
    expect(usePaneView.getState().a!.away).toBe(false);
    panes.toggleMaximized("a");
    expect(layoutOf(usePanes.getState(), "a").maximized).toBeNull();
  });

  it("maximizes and forgets it when the pane closes", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.open("a", "terminal");
    panes.maximize("a", "terminal");
    expect(layoutOf(usePanes.getState(), "a").maximized).toBe("terminal");
    panes.close("a", "terminal");
    expect(layoutOf(usePanes.getState(), "a").maximized).toBeNull();
  });

  it("resizes columns and rows", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.open("a", "tasks");
    panes.open("a", "files");
    panes.resizeColumn("a", 0, 420);
    panes.resizeRow("a", 0, 1, 0.2);
    const column = layoutOf(usePanes.getState(), "a").columns[0]!;
    expect(column.width).toBe(420);
    expect(column.heights.map((h) => h.toFixed(1))).toEqual(["0.7", "0.3"]);
  });

  it("opens a file once and switches to it; closing picks a neighbor", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.openFile("a", "local/w", "README.md");
    panes.openFile("a", "local/w", "src/main.go", 3);
    panes.openFile("a", "local/w", "README.md");
    const files = () => usePanes.getState().files["local/w"]!;
    expect(files().tabs).toEqual(["README.md", "src/main.go"]);
    expect(files().active).toBe("README.md");
    expect(files().line).toBeUndefined();
    expect(layoutOf(usePanes.getState(), "a").columns[0]!.panes).toEqual(["files"]);
    panes.openFile("a", "local/w", "src/main.go", 3);
    expect(files().line).toBe(3);
    panes.closeFile("local/w", "src/main.go");
    expect(files()).toMatchObject({ tabs: ["README.md"], active: "README.md" });
    panes.closeFile("local/w", "README.md");
    expect(files()).toMatchObject({ tabs: [], active: null });
  });

  it("opens a new conversation with the last layout", async () => {
    const { panes, usePanes, layoutOf } = await load();
    panes.open("a", "terminal");
    panes.open("a", "diff");
    expect(layoutOf(usePanes.getState(), "b").columns[0]!.panes).toEqual(["terminal", "diff"]);
    panes.close("b", "diff");
    expect(layoutOf(usePanes.getState(), "a").columns[0]!.panes).toEqual(["terminal", "diff"]);
    expect(usePanes.getState().lastLayout.columns[0]!.panes).toEqual(["terminal"]);
    panes.maximize("b", "terminal");
    expect(layoutOf(usePanes.getState(), "c")).toMatchObject({ columns: [{ panes: ["terminal"] }], maximized: null });
  });

  it("keeps the 200 conversations touched last", async () => {
    const { panes, usePanes } = await load();
    for (let i = 0; i < 205; i++) {
      vi.setSystemTime(1_000 + i);
      panes.open(`s${i}`, "tasks");
    }
    const scopes = Object.keys(usePanes.getState().layouts);
    expect(scopes).toHaveLength(200);
    expect(scopes).not.toContain("s4");
    expect(scopes).toContain("s5");
  });

  it("saves once, 300ms after the changes, and loads it back", async () => {
    const { panes } = await load();
    panes.open("a", "terminal");
    panes.setDiffScope("local/w", "staged");
    expect(held.size).toBe(0);
    vi.advanceTimersByTime(300);
    const { usePanes, layoutOf } = await (vi.resetModules(), load());
    expect(layoutOf(usePanes.getState(), "a").columns[0]!.panes).toEqual(["terminal"]);
    expect(usePanes.getState().diffScope["local/w"]).toBe("staged");
  });

  it("saves at once when the page goes away within the 300ms", async () => {
    const { panes } = await load();
    panes.open("a", "files");
    listeners.get("pagehide")!();
    const { usePanes, layoutOf } = await (vi.resetModules(), load());
    expect(layoutOf(usePanes.getState(), "a").columns[0]!.panes).toEqual(["files"]);
  });
});

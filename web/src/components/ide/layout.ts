// Transient IDE window state (docs/ide.md §16.2): which view the primary
// sidebar shows, whether sidebars/panel are currently open, and their live
// sizes. Persistent layout preferences live in DeviceSettings (lib/settings.ts).

import { create } from "zustand";

import { isRecord, readJSON, writeJSON } from "~/lib/safeStorage";
import { getSetting } from "~/lib/settings";

export type IdeView = "files" | "search" | "review" | "git" | "extensions";
const VIEWS: readonly IdeView[] = ["files", "search", "review", "git", "extensions"];

export interface IdeLayout {
  view: IdeView;
  /** The primary sidebar, with the view. */
  sidebar: boolean;
  sidebarWidth: number;
  /** The secondary sidebar, with the agent's chat. */
  aux: boolean;
  auxWidth: number;
  /** The bottom panel, with the terminals. */
  panel: boolean;
  panelHeight: number;
  /** The share of the editor's width its source takes beside a Markdown preview. */
  previewRatio: number;
}

interface StoredGeometry {
  view: IdeView;
  sidebar: boolean;
  sidebarWidth: number;
  auxWidth: number;
  panelHeight: number;
  previewRatio: number;
}

const KEY = "trizano:ide-layout:v1";
const DEFAULT_GEOMETRY: StoredGeometry = { view: "files", sidebar: true, sidebarWidth: 260, auxWidth: 420, panelHeight: 260, previewRatio: 0.5 };

/** Stored transient geometry, when it has this version's shape. */
function geometryOf(stored: unknown): StoredGeometry | undefined {
  // Geometry stored before the preview split lacks its ratio.
  const raw = isRecord(stored) ? { previewRatio: DEFAULT_GEOMETRY.previewRatio, ...stored } : stored;
  if (!isRecord(raw) || !VIEWS.includes(raw.view as IdeView)) return undefined;
  const fits = (Object.keys(DEFAULT_GEOMETRY) as (keyof StoredGeometry)[]).every(
    (k) => typeof raw[k] === typeof DEFAULT_GEOMETRY[k],
  );
  if (!fits) return undefined;
  return {
    view: raw.view as IdeView,
    sidebar: raw.sidebar as boolean,
    sidebarWidth: raw.sidebarWidth as number,
    auxWidth: raw.auxWidth as number,
    panelHeight: raw.panelHeight as number,
    previewRatio: raw.previewRatio as number,
  };
}

function initialLayout(): IdeLayout {
  const geom = readJSON(KEY, geometryOf) ?? DEFAULT_GEOMETRY;
  return {
    ...geom,
    aux: getSetting("ideAuxDefaultVisible"),
    panel: getSetting("idePanelDefaultVisible"),
  };
}

export const useIdeLayout = create<IdeLayout>(initialLayout);
useIdeLayout.subscribe((s) =>
  writeJSON(KEY, {
    view: s.view,
    sidebar: s.sidebar,
    sidebarWidth: s.sidebarWidth,
    auxWidth: s.auxWidth,
    panelHeight: s.panelHeight,
    previewRatio: s.previewRatio,
  } satisfies StoredGeometry),
);

export const ideLayout = {
  set(patch: Partial<IdeLayout>) {
    useIdeLayout.setState(patch);
  },
  /** Shows view in the primary sidebar; the view shown already folds the sidebar away. */
  showView(view: IdeView) {
    const { view: shown, sidebar } = useIdeLayout.getState();
    useIdeLayout.setState(sidebar && shown === view ? { sidebar: false } : { view, sidebar: true });
  },
  toggle(part: "sidebar" | "aux" | "panel") {
    useIdeLayout.setState((s) => ({ [part]: !s[part] }));
  },
};

// How the IDE window is laid out (docs/ide.md §16.2): which view the primary
// sidebar shows, what is shown and how big, and which side each sidebar is
// on. Kept in localStorage, one layout for every project.

import { create } from "zustand";

import { isRecord, readJSON, writeJSON } from "~/lib/safeStorage";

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
  /** The primary sidebar on the right and the chat on the left; Cursor has it the other way round. */
  swapped: boolean;
}

const KEY = "molchuan:ide-layout:v1";
const DEFAULT: IdeLayout = { view: "files", sidebar: true, sidebarWidth: 260, aux: true, auxWidth: 420, panel: false, panelHeight: 260, swapped: false };

/** A stored layout, when it has this version's shape. */
function layoutOf(raw: unknown): IdeLayout | undefined {
  if (!isRecord(raw) || !VIEWS.includes(raw.view as IdeView)) return undefined;
  const fits = (Object.keys(DEFAULT) as (keyof IdeLayout)[]).every((k) => typeof raw[k] === typeof DEFAULT[k]);
  return fits ? (raw as unknown as IdeLayout) : undefined;
}

export const useIdeLayout = create<IdeLayout>(() => readJSON(KEY, layoutOf) ?? DEFAULT);
useIdeLayout.subscribe((s) => writeJSON(KEY, s));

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

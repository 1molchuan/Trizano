import { create } from "zustand";

export interface SplitTarget {
  nodeId: string;
  sessionName: string;
}

/** The two sides of a split: the routed session and the one opened beside it. */
export type SplitSide = "primary" | "secondary";

interface SplitState {
  secondary: SplitTarget | null;
  ratio: number;
  /** The side the person last clicked or focused into; shortcuts and Escape act on it alone. */
  focused: SplitSide;
}

const initial: SplitState = { secondary: null, ratio: 0.5, focused: "primary" };

export const useSplitSession = create<SplitState>(() => initial);

/** The share of the primary side, kept between 30% and 70% so neither side gets too narrow. */
export function clampRatio(ratio: number): number {
  return Math.min(0.7, Math.max(0.3, ratio));
}

export const splitSession = {
  open(nodeId: string, sessionName: string) {
    useSplitSession.setState({ secondary: { nodeId, sessionName } });
  },
  close() {
    useSplitSession.setState({ secondary: null, focused: "primary" });
  },
  focus(side: SplitSide) {
    if (useSplitSession.getState().focused !== side) useSplitSession.setState({ focused: side });
  },
  setRatio(ratio: number) {
    useSplitSession.setState({ ratio: clampRatio(ratio) });
  },
  /** Closes the second side when it shows a session that went: the node's, or only sessionName of it. */
  forget(nodeId: string, sessionName?: string) {
    const { secondary } = useSplitSession.getState();
    if (secondary?.nodeId === nodeId && (sessionName === undefined || secondary.sessionName === sessionName)) splitSession.close();
  },
  reset() {
    useSplitSession.setState(initial);
  },
};

/** Whether a split side is the one shortcuts act on; a view outside any split always is. */
export function useSideFocused(side: SplitSide | undefined): boolean {
  return useSplitSession((s) => side === undefined || s.secondary === null || s.focused === side);
}

export function sideFocused(side: SplitSide | undefined): boolean {
  const s = useSplitSession.getState();
  return side === undefined || s.secondary === null || s.focused === side;
}

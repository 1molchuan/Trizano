import { create } from "zustand";

export interface SplitTarget {
  nodeId: string;
  sessionName: string;
}

interface SplitState {
  secondary: SplitTarget | null;
  ratio: number;
}

export const useSplitSession = create<SplitState>(() => ({
  secondary: null,
  ratio: 0.5,
}));

export const splitSession = {
  open(nodeId: string, sessionName: string) {
    useSplitSession.setState({ secondary: { nodeId, sessionName } });
  },
  close() {
    useSplitSession.setState({ secondary: null });
  },
  setRatio(ratio: number) {
    useSplitSession.setState({ ratio: Math.min(0.7, Math.max(0.3, ratio)) });
  },
};

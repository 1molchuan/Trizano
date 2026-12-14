import { createContext, useContext } from "react";

import { usePaneFocused } from "~/state/split";

/** The main and side composers share a split leaf, but only one owns its chat shortcuts. */
export const ChatKeys = createContext(true);

export function useChatFocused(paneId?: string) {
  const inChat = useContext(ChatKeys);
  const inPane = usePaneFocused(paneId);
  return inChat && inPane;
}

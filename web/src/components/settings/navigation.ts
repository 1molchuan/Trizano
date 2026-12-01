import { useNavigate, useRouter } from "@tanstack/react-router";

import type { SettingsSectionId } from "./settingsIndex";

// Settings take one history entry: opening them pushes it, moving between
// sections replaces it, and closing goes back over it, so Back from any section
// closes them and closing leaves no second copy of the page under them. Settings
// opened straight from a URL have no page of ours to go back to, so closing them
// replaces the entry instead.

declare module "@tanstack/react-router" {
  interface HistoryState {
    /** The entry was pushed over the page under settings, which Back returns to. */
    settingsOver?: boolean;
  }
}

/** Opens settings over the current page, at a section and optionally at one of its rows. */
export function useOpenSettings(): (section: SettingsSectionId, row?: string) => void {
  const navigate = useNavigate();
  const router = useRouter();
  return (section, row) => {
    const shown = "settings" in router.state.location.search;
    void navigate({
      to: ".",
      search: (s) => ({ ...s, settings: section }),
      hash: row,
      replace: shown,
      state: (s) => ({ ...s, settingsOver: shown ? s.settingsOver : true }),
    });
  };
}

/** Closes settings, back to the page under them. */
export function useCloseSettings(): () => void {
  const navigate = useNavigate();
  const router = useRouter();
  return () => {
    if (router.state.location.state.settingsOver) router.history.back();
    else void navigate({ to: ".", search: ({ settings: _, ...s }) => s, replace: true });
  };
}

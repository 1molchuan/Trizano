import { useNavigate, useRouter } from "@tanstack/react-router";

import type { SettingsSectionId } from "./settingsIndex";

// Settings take one history entry: opening them pushes it, moving between
// sections and closing replace it, so Back from any section closes them and
// Back after closing does not bring them back.

/** Opens settings over the current page, at a section and optionally at one of its rows. */
export function useOpenSettings(): (section: SettingsSectionId, row?: string) => void {
  const navigate = useNavigate();
  const router = useRouter();
  return (section, row) =>
    void navigate({
      to: ".",
      search: (s) => ({ ...s, settings: section }),
      hash: row,
      replace: "settings" in router.state.location.search,
    });
}

/** Closes settings, back to the page under them. */
export function useCloseSettings(): () => void {
  const navigate = useNavigate();
  return () => void navigate({ to: ".", search: ({ settings: _, ...s }) => s, replace: true });
}

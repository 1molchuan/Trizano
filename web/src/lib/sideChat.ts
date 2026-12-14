import type { Session } from "@trizano/proto/node/v1/session";

import { readJSON, readText, writeJSON } from "./safeStorage";

export const sideKey = (scope: string) => `trizano:sidechat:${scope}`;

export function legacySideChats(scope: string): string[] {
  const key = sideKey(scope);
  const names = (v: unknown) => Array.isArray(v) ? v.filter((name): name is string => typeof name === "string") : [];
  return [
    readText(key, "session") ?? "",
    ...(readJSON(key + ":recent", names, "session") ?? []),
    ...(readJSON(key + ":saved", names) ?? []),
  ].filter((name) => name.startsWith("sessions/"));
}

/** Only explicit local links can identify old side conversations. Never infer ownership from a title. */
export function restoreSideChats(nodeId: string, list: Session[]): Record<string, Session> {
  const sessions = Object.fromEntries(list.map((s) => [s.name, s]));
  for (const host of list) {
    if (sessions[host.name]!.sideSessionOf) continue;
    const scope = `${nodeId}/${host.name}`;
    const legacy = legacySideChats(scope);
    for (const name of legacy) {
      const s = sessions[name];
      if (!s || s === host || s.sideSessionOf || s.parent || s.archiveTime || s.workspace !== host.workspace) continue;
      sessions[name] = { ...s, sideSessionOf: host.name };
      if (readText(sideKey(scope), "session") === name) {
        writeJSON(sideKey(scope) + ":recent", [...new Set(legacy)], "session");
      }
    }
  }
  return sessions;
}

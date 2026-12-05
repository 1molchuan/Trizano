import type { HubUpdate } from "@trizano/proto/hub/v1/hub";

import type { DesktopMode } from "~/lib/desktop";
import type { StreamState } from "~/state/store";

export const MANUAL_UPGRADE_COMMAND =
  "curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh | sh";

/** Matches the reason reported by hub when running inside the desktop app. */
export const EMBEDDED_HUB_REASON = "Hub 运行在桌面端里，随桌面端一起更新";

const RELEASE_RE = /^(\d+)\.(\d+)\.(\d+)$/;

/** Whether v is MAJOR.MINOR.PATCH; anything else is a development build. */
export function isReleaseVersion(v: string): boolean {
  return RELEASE_RE.test(v);
}

/** Orders two release versions as -1, 0, or 1. Both must satisfy isReleaseVersion. */
export function compareRelease(a: string, b: string): number {
  const pa = RELEASE_RE.exec(a)!;
  const pb = RELEASE_RE.exec(b)!;
  for (let i = 1; i <= 3; i++) {
    const diff = Number(pa[i]) - Number(pb[i]);
    if (diff !== 0) return diff < 0 ? -1 : 1;
  }
  return 0;
}

/** Whether the hub runs embedded inside desktop standalone mode and updates with the app. */
export function isEmbeddedHub(hubUpdate: HubUpdate | null, desktopMode?: DesktopMode): boolean {
  return desktopMode === "standalone" || hubUpdate?.unsupportedReason === EMBEDDED_HUB_REASON;
}

/** Whether a desktop client runs a newer release than the connected hub. */
export function isHubOlderThanDesktop(hubUpdate: HubUpdate | null, desktopVer: string | null): boolean {
  if (!desktopVer || !hubUpdate) return false;
  if (!isReleaseVersion(desktopVer) || !isReleaseVersion(hubUpdate.currentVersion)) return false;
  return compareRelease(desktopVer, hubUpdate.currentVersion) > 0;
}

export interface HubUpdateSnapshot {
  hubUpdate: HubUpdate | null;
  hubTooOld: boolean;
  stream: StreamState;
  upgradingTo: string | null;
  desktopVersion: string | null;
  desktopMode?: DesktopMode;
}

export type HubSectionState =
  | "hidden"
  | "loading"
  | "restarting"
  | "upgrading"
  | "old"
  | "failed"
  | "unsupported"
  | "available"
  | "skew"
  | "latest";

export interface HubSidebarNotice {
  tone: "info" | "warning";
  label: string;
}

export interface HubUpdateDerived {
  state: HubSectionState;
  needsUpgrade: boolean;
  olderThanDesktop: boolean;
  /** Download progress percentage (0..100) while upgrading and total_bytes > 0. */
  percent: number | null;
  /** Target version being upgraded to or restarted into. */
  targetVersion: string;
  showAboutDot: boolean;
  sidebarNotice: HubSidebarNotice | null;
}

/** Computes the UI state, upgrade requirement, sidebar pill and settings dot from hub update state. */
export function deriveHubUpdate(s: HubUpdateSnapshot): HubUpdateDerived {
  if (isEmbeddedHub(s.hubUpdate, s.desktopMode)) {
    return {
      state: "hidden",
      needsUpgrade: false,
      olderThanDesktop: false,
      percent: null,
      targetVersion: "",
      showAboutDot: false,
      sidebarNotice: null,
    };
  }

  const u = s.hubUpdate;
  const olderThanDesktop = isHubOlderThanDesktop(u, s.desktopVersion);
  const hasAvailable = Boolean(u?.availableVersion);
  const needsUpgrade = hasAvailable || s.hubTooOld || olderThanDesktop;
  const targetVersion = s.upgradingTo || u?.availableVersion || "";

  let percent: number | null = null;
  if (u?.upgrading && u.totalBytes > 0n) {
    percent = Math.min(100, Math.round((Number(u.downloadedBytes) / Number(u.totalBytes)) * 100));
  }

  let state: HubSectionState;
  if (s.stream !== "live" && (Boolean(u?.upgrading) || s.upgradingTo !== null)) {
    state = "restarting";
  } else if (u?.upgrading) {
    state = "upgrading";
  } else if (s.hubTooOld) {
    state = "old";
  } else if (!u) {
    state = "loading";
  } else if (u.upgradeError) {
    state = "failed";
  } else if (u.unsupportedReason) {
    state = "unsupported";
  } else if (hasAvailable) {
    state = "available";
  } else if (olderThanDesktop) {
    state = "skew";
  } else {
    state = "latest";
  }

  let sidebarNotice: HubSidebarNotice | null = null;
  if (state === "restarting") {
    sidebarNotice = { tone: "info", label: "Hub 正在重启…" };
  } else if (state === "upgrading") {
    sidebarNotice = { tone: "info", label: percent !== null ? `Hub 升级中 ${percent}%` : "Hub 升级中…" };
  } else if (s.hubTooOld || olderThanDesktop) {
    sidebarNotice = { tone: "warning", label: "Hub 版本过旧，需要升级" };
  } else if (hasAvailable) {
    sidebarNotice = { tone: "info", label: `Hub 可升级到 ${u!.availableVersion}` };
  }

  const showAboutDot = state === "upgrading" || (state !== "restarting" && needsUpgrade);

  return { state, needsUpgrade, olderThanDesktop, percent, targetVersion, showAboutDot, sidebarNotice };
}

import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { HubUpdateSchema } from "@trizano/proto/hub/v1/hub";

import { EMBEDDED_HUB_REASON, deriveHubUpdate, type HubUpdateSnapshot } from "./hubUpdate";

const snap = (patch: Partial<HubUpdateSnapshot> = {}): HubUpdateSnapshot => ({
  hubUpdate: create(HubUpdateSchema, { currentVersion: "0.12.0" }),
  hubTooOld: false,
  stream: "live",
  upgradingTo: null,
  desktopVersion: null,
  ...patch,
});

describe("deriveHubUpdate", () => {
  it("flags upgrade needed when hub reports a newer release", () => {
    const res = deriveHubUpdate(
      snap({ hubUpdate: create(HubUpdateSchema, { currentVersion: "0.12.0", availableVersion: "0.12.1" }) }),
    );
    expect(res.needsUpgrade).toBe(true);
    expect(res.state).toBe("available");
    expect(res.sidebarNotice).toEqual({ tone: "info", label: "Hub 可升级到 0.12.1" });
    expect(res.showAboutDot).toBe(true);
  });

  it("flags upgrade needed when desktop version is newer than hub", () => {
    const res = deriveHubUpdate(
      snap({
        hubUpdate: create(HubUpdateSchema, { currentVersion: "0.12.0" }),
        desktopVersion: "0.12.1",
        desktopMode: "remote",
      }),
    );
    expect(res.needsUpgrade).toBe(true);
    expect(res.olderThanDesktop).toBe(true);
    expect(res.state).toBe("skew");
    expect(res.sidebarNotice).toEqual({ tone: "warning", label: "Hub 版本过旧，需要升级" });
  });

  it("flags upgrade needed when hub lacks HubService (hubTooOld)", () => {
    const res = deriveHubUpdate(snap({ hubUpdate: null, hubTooOld: true }));
    expect(res.needsUpgrade).toBe(true);
    expect(res.state).toBe("old");
    expect(res.sidebarNotice).toEqual({ tone: "warning", label: "Hub 版本过旧，需要升级" });
  });

  it("does not compare versions in browser or on dev builds, and hides embedded standalone hubs", () => {
    const browser = deriveHubUpdate(snap({ hubUpdate: create(HubUpdateSchema, { currentVersion: "0.12.0" }) }));
    expect(browser.needsUpgrade).toBe(false);
    expect(browser.state).toBe("latest");
    expect(browser.sidebarNotice).toBeNull();
    expect(browser.showAboutDot).toBe(false);

    const dev = deriveHubUpdate(
      snap({
        hubUpdate: create(HubUpdateSchema, { currentVersion: "0.0.0-dev", unsupportedReason: "开发构建不自动升级" }),
        desktopVersion: "0.12.1",
        desktopMode: "remote",
      }),
    );
    expect(dev.needsUpgrade).toBe(false);
    expect(dev.state).toBe("unsupported");

    const standalone = deriveHubUpdate(
      snap({
        hubUpdate: create(HubUpdateSchema, { currentVersion: "0.12.0", unsupportedReason: EMBEDDED_HUB_REASON }),
        desktopVersion: "0.12.1",
        desktopMode: "standalone",
      }),
    );
    expect(standalone.state).toBe("hidden");
    expect(standalone.needsUpgrade).toBe(false);
    expect(standalone.sidebarNotice).toBeNull();
  });
});

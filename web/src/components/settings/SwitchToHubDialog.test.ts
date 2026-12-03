import { describe, expect, it } from "vitest";

import type { DesktopHub } from "~/lib/desktop";

import { NEW_HUB, hubChoice } from "./SwitchToHubDialog";

const hub = (id: string): DesktopHub => ({
  id,
  title: id,
  url: `https://${id}.example.com`,
  currentOrigin: `https://${id}.example.com`,
  currentTitle: id,
  hasToken: false,
});

describe("hubChoice", () => {
  it("defaults to the first saved hub, following the hubs as they change", () => {
    expect(hubChoice(null, [])).toBe(NEW_HUB);
    expect(hubChoice(null, [hub("a"), hub("b")])).toBe("a");
    expect(hubChoice(null, [hub("b")])).toBe("b");
  });

  it("keeps what the person picked while it exists", () => {
    expect(hubChoice("b", [hub("a"), hub("b")])).toBe("b");
    expect(hubChoice(NEW_HUB, [hub("a")])).toBe(NEW_HUB);
  });

  it("falls back to the first hub once the picked one is removed", () => {
    expect(hubChoice("gone", [hub("a")])).toBe("a");
    expect(hubChoice("gone", [])).toBe(NEW_HUB);
  });
});

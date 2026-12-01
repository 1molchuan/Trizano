import { beforeEach, describe, expect, it } from "vitest";

import { sideFocused, splitSession, useSplitSession } from "./split";
import { resetAppStore } from "./store";

beforeEach(() => splitSession.reset());

describe("split", () => {
  it("lets only the focused side take shortcuts while both show", () => {
    expect(sideFocused("primary")).toBe(true);
    expect(sideFocused("secondary")).toBe(true);
    splitSession.open("n1", "sessions/b");
    expect(sideFocused("primary")).toBe(true);
    expect(sideFocused("secondary")).toBe(false);
    splitSession.focus("secondary");
    expect(sideFocused("primary")).toBe(false);
    expect(sideFocused(undefined)).toBe(true);
    splitSession.close();
    expect(useSplitSession.getState()).toMatchObject({ secondary: null, focused: "primary" });
  });

  it("closes the second side when its session or node goes, or the device signs out", () => {
    splitSession.open("n1", "sessions/b");
    splitSession.forget("n1", "sessions/other");
    splitSession.forget("n2");
    expect(useSplitSession.getState().secondary).not.toBeNull();
    splitSession.forget("n1", "sessions/b");
    expect(useSplitSession.getState().secondary).toBeNull();

    splitSession.open("n1", "sessions/b");
    splitSession.forget("n1");
    expect(useSplitSession.getState().secondary).toBeNull();

    splitSession.open("n1", "sessions/b");
    splitSession.focus("secondary");
    resetAppStore();
    expect(useSplitSession.getState()).toMatchObject({ secondary: null, focused: "primary" });
  });
});

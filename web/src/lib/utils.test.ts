import { describe, expect, it } from "vitest";

import { isComposing } from "./utils";

const key = (init: Partial<KeyboardEvent>) => ({ isComposing: false, keyCode: 13, ...init }) as KeyboardEvent;

describe("isComposing", () => {
  it("tells IME keys from typed ones", () => {
    expect(isComposing(key({ isComposing: true }))).toBe(true);
    expect(isComposing(key({ keyCode: 229 }))).toBe(true); // Safari's composition-ending Enter
    expect(isComposing(key({}))).toBe(false);
  });
});

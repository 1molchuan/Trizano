import { describe, expect, it } from "vitest";

import { WheelLines } from "./tmuxWheel";

const UP = "\x1b[1;9001~";
const DOWN = "\x1b[1;9002~";

describe("WheelLines", () => {
  it("sends one key per line, for pixels, lines and pages", () => {
    const wheel = new WheelLines();
    wheel.add({ deltaY: -60, deltaMode: 0 }, 20, 24);
    expect(wheel.take(24)).toBe(UP.repeat(3));
    wheel.add({ deltaY: 2, deltaMode: 1 }, 20, 24);
    expect(wheel.take(24)).toBe(DOWN.repeat(2));
    wheel.add({ deltaY: 1, deltaMode: 2 }, 20, 24);
    expect(wheel.take(24)).toBe(DOWN.repeat(24));
  });

  it("merges a trackpad's small steps and keeps the part of a line left", () => {
    const wheel = new WheelLines();
    for (let i = 0; i < 5; i++) wheel.add({ deltaY: 10, deltaMode: 0 }, 20, 24);
    expect(wheel.take(24)).toBe(DOWN.repeat(2));
    wheel.add({ deltaY: 10, deltaMode: 0 }, 20, 24);
    expect(wheel.take(24)).toBe(DOWN);
    expect(wheel.take(24)).toBe("");
  });

  it("cancels out opposite steps and scrolls a screen at most", () => {
    const wheel = new WheelLines();
    wheel.add({ deltaY: 60, deltaMode: 0 }, 20, 24);
    wheel.add({ deltaY: -80, deltaMode: 0 }, 20, 24);
    expect(wheel.take(24)).toBe(UP);
    wheel.add({ deltaY: 9000, deltaMode: 0 }, 20, 24);
    expect(wheel.take(24)).toBe(DOWN.repeat(24));
    expect(wheel.take(24)).toBe("");
  });
});

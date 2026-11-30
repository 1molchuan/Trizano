import { describe, expect, it } from "vitest";

import { agents, claude, copilot } from "./__fixtures__/agents";
import { resolvePrefs } from "./prefs";

describe("resolvePrefs", () => {
  it("starts with the first usable agent's defaults", () => {
    expect(resolvePrefs(undefined, [copilot, claude])).toEqual({
      agent: "claude",
      model: "default",
      mode: "default",
      plan: false,
      options: {},
    });
    expect(resolvePrefs(undefined, [copilot])).toBeUndefined();
  });

  it("keeps remembered choices the agent still offers", () => {
    const prefs = { agent: "codex", model: "gpt-5.5", mode: "auto", plan: true, options: { reasoningEffort: "ultra", serviceTier: "priority" } };
    expect(resolvePrefs(prefs, agents)).toEqual({ ...prefs, options: { serviceTier: "priority" } });
  });

  it("falls back where the catalog changed", () => {
    const prefs = { agent: "opencode", model: "gone/model", mode: "gone", plan: true, options: { effort: "max" } };
    expect(resolvePrefs(prefs, agents)).toEqual({
      agent: "opencode",
      model: "anthropic/claude-opus-5-5",
      mode: "build",
      plan: false,
      options: { effort: "max" },
    });
    expect(resolvePrefs({ ...prefs, agent: "claude", model: "my-custom" }, agents)?.model).toBe("my-custom");
  });
});

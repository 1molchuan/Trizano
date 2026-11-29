import { describe, expect, it } from "vitest";

import { claude, codex, opencode } from "./__fixtures__/agents";
import {
  layoutOf,
  modelOf,
  optionChanges,
  optionsOf,
  pruneOptions,
  reasoningOf,
  shortModelTitle,
  speedOf,
  valueOf,
} from "./agentOptions";

describe("agentOptions", () => {
  it("reads a value or falls back to the option's default", () => {
    const effort = reasoningOf(claude, "claude-opus-5-5[1m]")!;
    expect(valueOf(effort, {})).toBe("xhigh");
    expect(valueOf(effort, { effort: "low" })).toBe("low");
  });

  it("keeps values the new model still accepts and drops the rest", () => {
    const values = { effort: "high", fast: "true", ultracode: "true" };
    expect(pruneOptions(claude, "claude-sonnet-5-5[1m]", values)).toEqual({ effort: "high", ultracode: "true" });
    expect(pruneOptions(claude, "claude-haiku-4-5-20251001", values)).toEqual({});
  });

  it("drops values that are not one of the option's choices", () => {
    expect(pruneOptions(codex, "gpt-5.5", { reasoningEffort: "ultra", serviceTier: "priority" })).toEqual({
      serviceTier: "priority",
    });
    expect(pruneOptions(claude, "claude-opus-5[1m]", { thinking: "maybe", fast: "false" })).toEqual({ fast: "false" });
  });

  it("sends changed keys and clears dropped ones", () => {
    expect(optionChanges({ effort: "high", fast: "true" }, { effort: "max" })).toEqual({ effort: "max", fast: "" });
    expect(optionChanges({ effort: "high" }, { effort: "high" })).toEqual({});
  });

  it("shortens model titles", () => {
    expect(shortModelTitle(modelOf(claude, "default")!)).toBe("Default · Opus 5.5");
    expect(shortModelTitle({ ...modelOf(claude, "claude-opus-5-5[1m]")!, title: "Claude Opus 5.5" })).toBe("Opus 5.5");
    expect(shortModelTitle({ ...modelOf(codex, "gpt-5.5")!, title: "" })).toBe("gpt-5.5");
  });

  it("finds reasoning and speed by role", () => {
    expect(reasoningOf(codex, "gpt-6-sol")?.id).toBe("reasoningEffort");
    expect(speedOf(codex, "gpt-6-sol")?.defaultValue).toBe("priority");
    expect(speedOf(claude, "claude-sonnet-5-5[1m]")).toBeUndefined();
    expect(optionsOf(opencode, "unknown")).toEqual([]);
  });

  it("lays options out by role and kind", () => {
    const layout = layoutOf(optionsOf(claude, "claude-opus-5[1m]"));
    expect(layout.reasoning?.id).toBe("effort");
    expect(layout.speed?.id).toBe("fast");
    expect(layout.toggles.map((o) => o.id)).toEqual(["ultracode"]);
    expect(layout.switches.map((o) => o.id)).toEqual(["thinking"]);
    expect(layout.menus).toEqual([]);
  });
});

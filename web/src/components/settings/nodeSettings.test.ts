import { create } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";

import { AgentPoolScope, AgentSettingsSchema, NodeSettingsSchema } from "@trizano/proto/node/v1/system";

vi.mock("~/rpc/client", () => ({ hub: {}, nodeApi: () => ({}) }));

import { buildAgentSettings } from "./AgentSettings";
import { buildTitleSettings } from "./ChatSettings";

describe("node settings updates", () => {
  it("preserves agentPoolScope when toggling an agent in AgentSettings", () => {
    const current = create(NodeSettingsSchema, {
      agents: { codex: create(AgentSettingsSchema, { command: "/usr/local/bin/codex" }) },
      disableAutoTitle: false,
      titleInstructions: "keep short",
      agentPoolScope: AgentPoolScope.ALL,
    });

    const next = buildAgentSettings(current, "codex", { disabled: true });
    expect(next.agents.codex?.disabled).toBe(true);
    expect(next.agents.codex?.command).toBe("/usr/local/bin/codex");
    expect(next.agentPoolScope).toBe(AgentPoolScope.ALL);
  });

  it("preserves agentPoolScope when saving title settings in ChatSettings", () => {
    const current = create(NodeSettingsSchema, {
      disableAutoTitle: false,
      titleInstructions: "",
      agentPoolScope: AgentPoolScope.NONE,
    });

    const toggled = buildTitleSettings(current, { disableAutoTitle: true });
    expect(toggled.disableAutoTitle).toBe(true);
    expect(toggled.agentPoolScope).toBe(AgentPoolScope.NONE);

    const instructed = buildTitleSettings(current, { titleInstructions: "中文标题" });
    expect(instructed.titleInstructions).toBe("中文标题");
    expect(instructed.agentPoolScope).toBe(AgentPoolScope.NONE);
  });
});

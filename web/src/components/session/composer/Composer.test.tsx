import { create } from "@bufbuild/protobuf";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { ItemSchema, PromptKind, PromptOptionKind, PromptState } from "@molchuan/proto/node/v1/item";
import { SessionSchema, SessionState } from "@molchuan/proto/node/v1/session";

import { claude, codex } from "~/lib/__fixtures__/agents";

import { SessionComposer } from "./Composer";
import { ModelPicker } from "./ModelPicker";

vi.mock("~/components/AgentIcon", () => ({ AgentIcon: (p: { agent: string }) => <i data-agent={p.agent} /> }));
vi.mock("~/rpc/client", () => ({ hub: {}, nodeApi: () => ({ sessions: {} }) }));
// Server rendering reads a zustand store's initial state, so the node's agents come from here.
vi.mock("~/state/store", async (actual) => ({ ...(await actual()), useNode: () => ({ agents: [claude, codex] }) }));

const session = create(SessionSchema, {
  name: "sessions/s1",
  agent: "claude",
  model: "claude-opus-5-5[1m]",
  mode: "default",
  state: SessionState.RUNNING,
  options: { effort: "high", fast: "true" },
  context: { usedTokens: 13_600n, windowTokens: 800_000n, costUsd: 0.42 },
});

function prompt(kind: PromptKind, extra: object) {
  return create(ItemSchema, {
    id: "p1",
    body: {
      case: "prompt",
      value: {
        kind,
        state: PromptState.PENDING,
        title: "问题",
        options: [
          { id: "allow", label: "执行", kind: PromptOptionKind.ALLOW_ONCE },
          { id: "allow-always", label: "执行并自动接受编辑", kind: PromptOptionKind.ALLOW_ALWAYS },
          { id: "deny", label: "继续规划", kind: PromptOptionKind.DENY },
        ],
        ...extra,
      },
    },
  });
}

function renderComposer(items: ReturnType<typeof prompt>[]) {
  return renderToStaticMarkup(
    <SessionComposer nodeId="n1" session={session} agent={claude} items={items} onAnswer={async () => true} />,
  );
}

describe("ModelPicker", () => {
  it("names model, effort and fast on the trigger", () => {
    const html = renderToStaticMarkup(
      <ModelPicker nodeId="n1" agents={[claude, codex]} value={{ agent: "codex", model: "gpt-6-sol", options: {} }} onChange={() => undefined} />,
    );
    expect(html).toContain("GPT-6-Sol");
    expect(html).toContain("Medium");
    expect(html).toContain('aria-label="Fast"');
  });

  it("says when no model is chosen", () => {
    const html = renderToStaticMarkup(
      <ModelPicker nodeId="n1" agents={[]} value={{ agent: "x", model: "", options: {} }} onChange={() => undefined} />,
    );
    expect(html).toContain("默认模型");
  });
});

describe("SessionComposer", () => {
  it("shows the session's model, mode, plan toggle and context ring", () => {
    const html = renderComposer([]);
    expect(html).toContain("Opus 5.5");
    expect(html).toContain("High");
    expect(html).toContain("逐项询问");
    expect(html).toContain("执行");
    expect(html).toContain('aria-label="停止"');
  });

  it("turns a pending question into a panel and a next button", () => {
    const html = renderComposer([
      prompt(PromptKind.QUESTION, {
        questions: [
          { header: "认证", question: "用哪种认证？", choices: [{ label: "OAuth" }, { label: "Token", description: "简单" }] },
          { question: "要测试吗？", multiSelect: true, choices: [{ label: "单测" }] },
        ],
      }),
    ]);
    expect(html).toContain("认证");
    expect(html).toContain("1/2");
    expect(html).toContain("OAuth");
    expect(html).toContain("下一题");
    expect(html).toContain("选一个，或者直接写你的回答");
    expect(html).not.toContain('aria-label="停止"');
  });

  it("turns a pending plan into a panel with execute and keep planning", () => {
    const html = renderComposer([prompt(PromptKind.PLAN, { body: "1. 改代码" })]);
    expect(html).toContain("Claude Code 提出了计划");
    expect(html).toContain("继续规划");
    expect(html).toContain('aria-label="更多执行方式"');
  });
});

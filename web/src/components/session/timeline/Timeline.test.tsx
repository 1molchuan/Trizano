import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { durationFromMs, timestampFromMs } from "@bufbuild/protobuf/wkt";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import {
  ItemSchema,
  PromptKind,
  PromptOptionKind,
  PromptState,
  ToolKind,
  ToolStatus,
  TurnOutcome,
  WatchOutcome,
} from "@molchuan/proto/node/v1/item";
import { SessionSchema, SessionState } from "@molchuan/proto/node/v1/session";

import { resetSettings, setSetting } from "~/lib/settings";

import { Timeline } from "./Timeline";
import { WorkingRow } from "./WorkingRow";

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children, to, params, className }: { children: React.ReactNode; to: string; params?: Record<string, string>; className?: string }) => (
    <a href={params ? `${to}:${params.node}/${params.session}` : to} className={className}>
      {children}
    </a>
  ),
}));
vi.mock("~/rpc/client", () => ({ nodeApi: () => ({ sessions: {} }) }));

type Body = MessageInitShape<typeof ItemSchema>["body"];
let seq = 0;
const item = (turn: string, body: Body) =>
  create(ItemSchema, { id: `i${++seq}`, turn, createTime: timestampFromMs(Date.UTC(2026, 10, 29, 8, 0, seq)), body });

const render = (state: SessionState, items: ReturnType<typeof item>[], plan = false) =>
  renderToStaticMarkup(
    <Timeline
      nodeId="n1"
      session={create(SessionSchema, { name: "sessions/s1", state, plan })}
      agent={undefined}
      items={items}
      onAnswer={async () => true}
      earlier={0}
      onLoadEarlier={() => undefined}
      bottomInset={120}
    />,
  );

describe("Timeline", () => {
  it("folds a finished turn behind its duration and keeps the answer", () => {
    const html = render(SessionState.IDLE, [
      item("t1", { case: "user", value: { text: "列出文件" } }),
      item("t1", { case: "tool", value: { name: "Bash", kind: ToolKind.SHELL, title: "ls", status: ToolStatus.COMPLETED } }),
      item("t1", { case: "text", value: { text: "有三个文件" } }),
      item("t1", { case: "turnEnd", value: { outcome: TurnOutcome.COMPLETED, duration: durationFromMs(83_000) } }),
    ]);
    expect(html).toContain("列出文件");
    expect(html).toContain("已工作 1 分 23 秒");
    expect(html).toContain("有三个文件");
    expect(html).not.toContain("运行了");
  });

  it("asks for approval inline and shows the working row", () => {
    const html = render(SessionState.RUNNING, [
      item("t1", { case: "user", value: { text: "装依赖" } }),
      item("t1", {
        case: "tool",
        value: { name: "Bash", kind: ToolKind.SHELL, title: "pnpm i", status: ToolStatus.RUNNING, detail: { case: "shell", value: { command: "pnpm i" } } },
      }),
      item("t1", {
        case: "prompt",
        value: {
          kind: PromptKind.TOOL_APPROVAL,
          state: PromptState.PENDING,
          title: "允许使用 Bash？",
          body: "```sh\npnpm i\n```",
          options: [
            { id: "allow", label: "仅允许本次", kind: PromptOptionKind.ALLOW_ONCE },
            { id: "always", label: "本会话内总是允许", kind: PromptOptionKind.ALLOW_ALWAYS },
            { id: "exec", label: "总是允许同类命令（pnpm …）", kind: PromptOptionKind.ALLOW_ALWAYS },
            { id: "deny", label: "拒绝", kind: PromptOptionKind.DENY },
          ],
        },
      }),
    ]);
    expect(html).toContain("运行了 1 条命令");
    expect(html).toContain("需要批准：");
    expect(html).toContain("等待你的决定");
    expect(html).toContain("仅允许本次");
    expect(html).toContain("本会话内总是允许");
    expect(html).toContain("更多");
    expect(html).toMatch(/正在工作 \d+ /);
    expect(html).not.toContain("working-mark");
  });

  it("shows the working row in plain text, or what it waits on", () => {
    vi.useFakeTimers({ now: Date.UTC(2026, 10, 29, 8, 0, 12) });
    const since = timestampFromMs(Date.UTC(2026, 10, 29, 8, 0, 0));
    expect(renderToStaticMarkup(<WorkingRow since={since} waiting={false} />)).toContain("正在工作 12 秒");
    expect(renderToStaticMarkup(<WorkingRow since={since} waiting />)).toContain("等待你的确认");
    vi.useRealTimers();
  });

  it("leaves thoughts out when the settings say so", () => {
    const held = new Map<string, string>();
    vi.stubGlobal("window", {
      localStorage: { getItem: (k: string) => held.get(k) ?? null, setItem: (k: string, v: string) => void held.set(k, v), removeItem: () => {} },
    });
    const items = [
      item("t1", { case: "user", value: { text: "想一想" } }),
      item("t1", { case: "reasoning", value: { text: "先看目录结构" } }),
    ];
    expect(render(SessionState.IDLE, items)).toContain("先看目录结构");
    setSetting("showReasoning", false);
    expect(render(SessionState.IDLE, items)).not.toContain("先看目录结构");
    resetSettings();
    vi.unstubAllGlobals();
  });

  it("folds a running turn behind the sum of its steps", () => {
    const html = render(SessionState.RUNNING, [
      item("t1", { case: "user", value: { text: "检查代码" } }),
      item("t1", { case: "reasoning", value: { text: "**先看前端组件**\n检查 Composer 和 FilesPane" } }),
      item("t1", { case: "tool", value: { name: "Read", kind: ToolKind.READ, title: "Composer.tsx", status: ToolStatus.COMPLETED } }),
      item("t1", { case: "tool", value: { name: "Read", kind: ToolKind.READ, title: "FilesPane.tsx", status: ToolStatus.COMPLETED } }),
      item("t1", { case: "tool", value: { name: "Read", kind: ToolKind.READ, title: "raw.go", status: ToolStatus.RUNNING } }),
    ]);
    expect(html).toContain("读取了 3 个文件");
    expect(html).toContain('aria-expanded="false"');
    expect(html).not.toContain("先看前端组件");
    expect(html).not.toContain("Composer.tsx");
    expect(html).toMatch(/正在工作 \d+ /);
  });

  it("offers to carry out the latest plan once a plan-mode turn rests", () => {
    const items = [
      item("t1", { case: "user", value: { text: "先规划" } }),
      item("t1", { case: "text", value: { text: "1. 改 a.ts", plan: true } }),
      item("t1", { case: "turnEnd", value: { outcome: TurnOutcome.COMPLETED } }),
    ];
    expect(render(SessionState.IDLE, items, true)).toContain("按计划执行");
    expect(render(SessionState.IDLE, items, false)).not.toContain("按计划执行");
  });

  it("renders watch callback pill cards, handoff banner, and turn handoff action", () => {
    const html = renderToStaticMarkup(
      <Timeline
        nodeId="n1"
        session={create(SessionSchema, {
          name: "sessions/s2",
          state: SessionState.IDLE,
          handoff: {
            sourceNodeId: "mac",
            sourceSession: "sessions/s1",
            sourceAgent: "claude",
            targetAgent: "codex",
            cutoffTurn: 3,
            sourceTotalTurns: 5,
            includedTurns: 3,
            omittedTurns: 0,
            preview: "handoff preview",
          },
        })}
        agent={undefined}
        items={[
          item("t1", {
            case: "user",
            value: {
              text: "[molchuan watch] child done",
              watchCallbacks: [
                {
                  nodeId: "vps-89",
                  session: "sessions/c1",
                  title: "修复后端接口",
                  agent: "codex",
                  outcome: WatchOutcome.COMPLETED,
                  note: "tests passed",
                },
              ],
            },
          }),
          item("t1", { case: "text", value: { text: "已收到回调" } }),
          item("t1", { case: "turnEnd", value: { outcome: TurnOutcome.COMPLETED, duration: durationFromMs(5_000) } }),
        ]}
        onAnswer={async () => true}
        onHandoff={() => undefined}
        earlier={0}
        onLoadEarlier={() => undefined}
        bottomInset={120}
      />,
    );
    expect(html).toContain("已交接第 3/5 轮上下文");
    expect(html).toContain("源会话");
    expect(html).toContain("修复后端接口");
    expect(html).toContain("已完成");
    expect(html).toContain("tests passed");
    expect(html).toContain("打开会话");
    expect(html).toContain("从第 1 轮交接上下文");
  });

  it("numbers turns on from the earlier turns it lacks, past notices outside turns", () => {
    const html = renderToStaticMarkup(
      <Timeline
        nodeId="n1"
        session={create(SessionSchema, { name: "sessions/s3", state: SessionState.IDLE })}
        agent={undefined}
        items={[
          create(ItemSchema, { id: "restart", createTime: timestampFromMs(Date.UTC(2026, 10, 29, 8, 0, 0)), body: { case: "notice", value: { text: "节点重启，上一轮对话已中断" } } }),
          item("t4", { case: "user", value: { text: "继续" } }),
          item("t4", { case: "turnEnd", value: { outcome: TurnOutcome.COMPLETED, duration: durationFromMs(1_000) } }),
        ]}
        earlier={3}
        onLoadEarlier={() => undefined}
        onAnswer={async () => true}
        onHandoff={() => undefined}
        bottomInset={120}
      />,
    );
    expect(html).toContain("显示更早的 3 轮对话");
    expect(html).toContain("从第 4 轮交接上下文");
  });

  it("renders native subagent card with live thinking preview and expandable trace without leaking children to top level", () => {
    const subParent = create(ItemSchema, {
      id: "sub-card-1",
      turn: "t1",
      createTime: timestampFromMs(Date.UTC(2026, 10, 29, 8, 0, 1)),
      body: {
        case: "tool",
        value: {
          name: "Agent",
          kind: ToolKind.TASK,
          title: "排查权限审批流",
          status: ToolStatus.RUNNING,
          detail: {
            case: "subagent",
            value: {
              subagentType: "Explore",
              model: "claude-haiku-4-5",
              prompt: "检查 acp/permissions.go 与 PendingPromptPanel.tsx",
              tokens: 3400n,
              toolUses: 2,
              background: true,
            },
          },
        },
      },
    });
    const childThink = create(ItemSchema, {
      id: "sub-child-think",
      turn: "t1",
      parentToolId: "sub-card-1",
      createTime: timestampFromMs(Date.UTC(2026, 10, 29, 8, 0, 2)),
      body: { case: "reasoning", value: { text: "正在对比 ACP 和 Claude 的权限规则", streaming: true } },
    });
    const childTool = create(ItemSchema, {
      id: "sub-child-tool",
      turn: "t1",
      parentToolId: "sub-card-1",
      createTime: timestampFromMs(Date.UTC(2026, 10, 29, 8, 0, 3)),
      body: { case: "tool", value: { name: "Read", kind: ToolKind.READ, title: "permissions.go", status: ToolStatus.COMPLETED } },
    });

    const items = [item("t1", { case: "user", value: { text: "并行分析权限系统" } }), subParent, childThink, childTool];

    // Collapsed by default: shows role badge, title, tool count, tokens, and shimmering live activity preview.
    const collapsed = render(SessionState.RUNNING, items);
    expect(collapsed).toContain("Explore");
    expect(collapsed).toContain("排查权限审批流");
    expect(collapsed).toContain("2 次工具");
    expect(collapsed).toContain("3,400");
    expect(collapsed).toContain("正在对比 ACP 和 Claude 的权限规则");
    expect(collapsed).not.toContain("permissions.go");

    // Expanded (via expandWorkGroups): shows model badge, background badge, prompt button, and child trace steps.
    const held = new Map<string, string>();
    vi.stubGlobal("window", {
      localStorage: { getItem: (k: string) => held.get(k) ?? null, setItem: (k: string, v: string) => void held.set(k, v), removeItem: () => {} },
    });
    setSetting("expandWorkGroups", true);
    const expanded = render(SessionState.RUNNING, items);
    expect(expanded).toContain("claude-haiku-4-5");
    expect(expanded).toContain("后台运行");
    expect(expanded).toContain("查看任务指令");
    expect(expanded).toContain("permissions.go");
    expect(expanded).toContain("思考中…");
    resetSettings();
    vi.unstubAllGlobals();
  });
});

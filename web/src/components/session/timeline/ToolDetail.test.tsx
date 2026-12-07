import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ItemsChangedSchema } from "@trizano/proto/node/v1/event";
import { FileChangeKind, ItemSchema, ToolKind, ToolStatus, type Item } from "@trizano/proto/node/v1/item";
import { SessionSchema, SessionState } from "@trizano/proto/node/v1/session";

import {
  fetchItemDetail,
  preserveExpandedToolOutput,
  resetItemDetails,
  trackExpandedTool,
} from "~/state/itemDetails";
import { resetAppStore, timelineKey } from "~/state/store";
import { applyItems } from "~/state/timeline";

import { TimelineContext, type TimelineCtx } from "./context";
import { ToolDetail } from "./ToolDetail";
import { Timeline } from "./Timeline";

const rpc = vi.hoisted(() => ({
  getItemDetails: vi.fn(),
}));

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
}));
vi.mock("~/rpc/client", () => ({
  nodeApi: () => ({ sessions: { getItemDetails: rpc.getItemDetails } }),
}));

const session = create(SessionSchema, { name: "sessions/s1", state: SessionState.IDLE });
const sessionKey = timelineKey("n1", session.name);

const ctx: TimelineCtx = {
  nodeId: "n1",
  session,
  detailSessionName: session.name,
  byId: new Map(),
  childrenByParent: new Map(),
  tasksByToolItem: new Map(),
  onAnswer: async () => true,
  runnablePlan: undefined,
  latestNeedsInputByChild: new Map(),
};

const renderToolDetail = (item: Item) =>
  renderToStaticMarkup(
    <TimelineContext value={ctx}>
      <ToolDetail itemId={item.id} call={(item.body as Extract<Item["body"], { case: "tool" }>).value} />
    </TimelineContext>,
  );

beforeEach(() => {
  rpc.getItemDetails.mockReset();
  resetItemDetails();
  resetAppStore();
});

afterEach(() => {
  resetItemDetails();
  resetAppStore();
});

describe("ToolDetail brief form", () => {
  it("renders head, omission row, and tail first, then full output; shows error and retry on failure and succeeds on retry", async () => {
    const brief = create(ItemSchema, {
      id: "t1",
      turn: "turn-1",
      body: {
        case: "tool",
        value: {
          name: "Bash",
          kind: ToolKind.SHELL,
          title: "run",
          status: ToolStatus.COMPLETED,
          output: "HEAD_LINE\n",
          outputTail: "\nTAIL_LINE",
          outputTotalBytes: 10_240n,
          detail: { case: "shell", value: { command: "cat log.txt" } },
        },
      },
    });
    const full = create(ItemSchema, {
      id: "t1",
      turn: "turn-1",
      body: {
        case: "tool",
        value: {
          name: "Bash",
          kind: ToolKind.SHELL,
          title: "run",
          status: ToolStatus.COMPLETED,
          output: "HEAD_LINE\nFULL_MIDDLE_BODY\nTAIL_LINE",
          detail: { case: "shell", value: { command: "cat log.txt" } },
        },
      },
    });

    // Initial render while brief: shows head, omission + loading row, and tail.
    const initialHtml = renderToolDetail(brief);
    expect(initialHtml).toContain("HEAD_LINE");
    expect(initialHtml).toContain("… 省略");
    expect(initialHtml).toContain("正在加载 …");
    expect(initialHtml).toContain("TAIL_LINE");

    // Fetch fails: shows Connect error message and retry button alongside head/tail.
    rpc.getItemDetails.mockRejectedValueOnce(new ConnectError("节点暂时离线", Code.Unavailable));
    await expect(fetchItemDetail("n1", session.name, "t1")).rejects.toThrow();
    const errorHtml = renderToolDetail(brief);
    expect(errorHtml).toContain("HEAD_LINE");
    expect(errorHtml).toContain("节点暂时离线");
    expect(errorHtml).toContain("重试");
    expect(errorHtml).toContain("TAIL_LINE");

    // Retry succeeds: replaces brief view with full output.
    rpc.getItemDetails.mockResolvedValueOnce({ items: [full] });
    await fetchItemDetail("n1", session.name, "t1");
    const fullHtml = renderToolDetail(brief);
    expect(fullHtml).toContain("HEAD_LINE\nFULL_MIDDLE_BODY\nTAIL_LINE");
    expect(fullHtml).not.toContain("正在加载");
    expect(fullHtml).not.toContain("节点暂时离线");
    expect(fullHtml).not.toContain("重试");
  });

  it("keeps full streamed output when an expanded running tool finishes in brief form without fetching details", async () => {
    const streamed = `HEAD_${"x".repeat(3_000)}_TAIL`;
    const head = streamed.slice(0, 1024);
    const tail = streamed.slice(-1024);
    const runningItem = create(ItemSchema, {
      id: "t-live",
      turn: "turn-1",
      body: {
        case: "tool",
        value: {
          name: "Bash",
          kind: ToolKind.SHELL,
          title: "stream",
          status: ToolStatus.RUNNING,
          output: streamed,
          detail: { case: "shell", value: { command: "stream-cmd" } },
        },
      },
    });
    const briefTerminal = create(ItemSchema, {
      id: "t-live",
      turn: "turn-1",
      body: {
        case: "tool",
        value: {
          name: "Bash",
          kind: ToolKind.SHELL,
          title: "stream",
          status: ToolStatus.COMPLETED,
          output: head,
          outputTail: tail,
          outputTotalBytes: BigInt(streamed.length),
          detail: { case: "shell", value: { command: "stream-cmd" } },
        },
      },
    });

    const untrack = trackExpandedTool(sessionKey, "t-live");
    try {
      const step = applyItems(
        { rev: 1n, items: [runningItem], earlier: 0 },
        create(ItemsChangedSchema, { session: session.name, rev: 2n, upsert: [briefTerminal] }),
        (prev, next) => preserveExpandedToolOutput(sessionKey, prev, next),
      );
      expect(step).not.toBe("stale");
      expect(step).not.toBe("gap");

      // Even when the mounted effect invokes fetchItemDetail, it hits the preserved cache and makes no RPC.
      await fetchItemDetail("n1", session.name, "t-live");
      expect(rpc.getItemDetails).not.toHaveBeenCalled();

      const html = renderToolDetail(briefTerminal);
      expect(html).toContain(streamed);
      expect(html).not.toContain("省略");
    } finally {
      untrack();
    }
  });

  it("shows additions and deletions from FileChange fields when unifiedDiff is empty and diffBytes > 0", () => {
    const editItem = create(ItemSchema, {
      id: "e1",
      turn: "turn-1",
      body: {
        case: "tool",
        value: {
          name: "Edit",
          kind: ToolKind.EDIT,
          title: "src/big.ts",
          status: ToolStatus.COMPLETED,
          detail: {
            case: "fileChanges",
            value: {
              changes: [
                {
                  path: "src/big.ts",
                  kind: FileChangeKind.ADD,
                  unifiedDiff: "",
                  additions: 42,
                  deletions: 7,
                  diffBytes: 24_576n,
                },
              ],
            },
          },
        },
      },
    });

    const rowHtml = renderToStaticMarkup(
      <Timeline
        nodeId="n1"
        session={create(SessionSchema, { name: "sessions/s1", state: SessionState.RUNNING })}
        agent={undefined}
        items={[editItem]}
        earlier={0}
        onLoadEarlier={async () => undefined}
        onAnswer={async () => true}
        bottomInset={120}
      />,
    );
    expect(rowHtml).toContain("+42");
    expect(rowHtml).toContain("−7");

    const expandedHtml = renderToolDetail(editItem);
    expect(expandedHtml).toContain("+42");
    expect(expandedHtml).toContain("−7");
    expect(expandedHtml).toContain("正在加载（共 24 KB）…");
  });
});

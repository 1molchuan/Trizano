import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { AttachmentSchema, FileChangeKind, UserMessageSchema } from "@trizano/proto/node/v1/item";
import { ReviewFileSchema } from "@trizano/proto/node/v1/review";
import {
  CheckpointAvailability,
  ConversationTruncation,
  EditMessageResponseSchema,
  InterruptResponseSchema,
  PreviewEditResponseSchema,
  SessionSchema,
  SessionState,
} from "@trizano/proto/node/v1/session";

import { draftOf, enterEditDraft, updateDraft } from "~/state/drafts";

import { editConfirmSpec, interruptWithWithdraw, submitEditMessage } from "./EditConfirmDialog";

const previewEdit = vi.fn();
const editMessage = vi.fn();
const interrupt = vi.fn();

vi.mock("~/rpc/client", () => ({
  nodeApi: () => ({
    sessions: {
      previewEdit: (...args: unknown[]) => previewEdit(...args),
      editMessage: (...args: unknown[]) => editMessage(...args),
      interrupt: (...args: unknown[]) => interrupt(...args),
    },
  }),
}));

vi.mock("~/state/sync", () => ({ putSession: vi.fn() }));
vi.mock("~/lib/notifications", () => ({ markInterrupted: vi.fn() }));

const stored = new Map<string, string>();
vi.stubGlobal("sessionStorage", {
  getItem: (k: string) => stored.get(k) ?? null,
  setItem: (k: string, v: string) => stored.set(k, v),
  removeItem: (k: string) => stored.delete(k),
});

function preview(init: MessageInitShape<typeof PreviewEditResponseSchema> = {}) {
  return create(PreviewEditResponseSchema, {
    droppedTurns: 1,
    queuedMessages: 0,
    running: false,
    truncation: ConversationTruncation.NATIVE,
    filesAvailability: CheckpointAvailability.AVAILABLE,
    files: [],
    ...init,
  });
}

beforeEach(() => {
  stored.clear();
  previewEdit.mockReset();
  editMessage.mockReset();
  interrupt.mockReset();
  updateDraft("n1/sessions/s1", () => ({ text: "", attachments: [] }));
});

describe("editConfirmSpec (§1.4)", () => {
  it("skips confirmation for a plain single-turn edit with native/reset truncation and no file or queue impact", () => {
    expect(editConfirmSpec(preview({ truncation: ConversationTruncation.NATIVE }), { withdraw: false, turnIndex: 2, agentTitle: "Claude Code" })).toBeUndefined();
    expect(editConfirmSpec(preview({ truncation: ConversationTruncation.RESET }), { withdraw: false, turnIndex: 1, agentTitle: "OpenCode" })).toBeUndefined();
  });

  it("always lightly confirms pure withdrawal", () => {
    const spec = editConfirmSpec(preview(), { withdraw: true, turnIndex: 1, agentTitle: "Claude Code" });
    expect(spec).toEqual({
      title: "撤回这条消息？",
      notices: [],
      files: [],
      canRestoreFiles: false,
      confirmLabel: "撤回",
      destructive: true,
    });
  });

  it("lists changed files with restore choices when checkpoints are available", () => {
    const files = [
      create(ReviewFileSchema, { path: "src/a.ts", kind: FileChangeKind.UPDATE, added: 5, removed: 2 }),
      create(ReviewFileSchema, { path: "img.png", kind: FileChangeKind.ADD, binary: true }),
    ];
    const spec = editConfirmSpec(preview({ files }), { withdraw: false, turnIndex: 2, agentTitle: "Claude Code" });
    expect(spec).toMatchObject({
      canRestoreFiles: true,
      files,
    });
  });

  it("covers multi-turn drop, running turn, queued messages, ACP rebuild, and unavailable checkpoints", () => {
    const multi = editConfirmSpec(
      preview({ droppedTurns: 3, running: true, queuedMessages: 2, truncation: ConversationTruncation.REBUILD }),
      { withdraw: false, turnIndex: 3, agentTitle: "OpenCode" },
    );
    expect(multi?.notices).toEqual([
      "将清掉之后的 2 轮对话",
      "会先停止当前这一轮",
      "排队中的 2 条消息也会清掉",
      "OpenCode 不支持原生截断，会开新会话并用前 2 轮记录重建上下文",
    ]);
    expect(multi?.confirmLabel).toBe("确定");

    const tooLarge = editConfirmSpec(
      preview({ filesAvailability: CheckpointAvailability.TOO_LARGE, filesUnavailableReason: "目录过大" }),
      { withdraw: false, turnIndex: 1, agentTitle: "Claude Code" },
    );
    expect(tooLarge?.notices).toEqual(["无法回退文件：目录过大"]);
    expect(tooLarge?.confirmLabel).toBe("仅截断对话");
    expect(tooLarge?.canRestoreFiles).toBe(false);

    const unavailable = editConfirmSpec(
      preview({ filesAvailability: CheckpointAvailability.UNAVAILABLE, filesUnavailableReason: "旧轮次无快照" }),
      { withdraw: true, turnIndex: 2, agentTitle: "Claude Code" },
    );
    expect(unavailable?.title).toBe("撤回这条消息？");
    expect(unavailable?.notices).toEqual(["无法回退文件：旧轮次无快照"]);
    expect(unavailable?.confirmLabel).toBe("仅截断对话");
  });
});

describe("submitEditMessage", () => {
  const scope = "n1/sessions/s1";

  it("stays in edit mode on confirmation cancel or RPC failure, and restores the saved draft on success", async () => {
    updateDraft(scope, (d) => ({ ...d, text: "原草稿" }));
    enterEditDraft(scope, "u1", 1, create(UserMessageSchema, { text: "旧内容" }));
    updateDraft(scope, (d) => ({ ...d, text: "" }));

    // Pure withdraw asks for light confirmation; cancelling keeps edit mode intact.
    previewEdit.mockResolvedValueOnce(preview());
    const confirmCancel = vi.fn(async () => "cancel" as const);
    const cancelled = await submitEditMessage({
      nodeId: "n1",
      sessionName: "sessions/s1",
      scope,
      edit: draftOf(scope).edit!,
      text: "",
      attachments: [],
      agentTitle: "Claude Code",
      confirm: confirmCancel,
    });
    expect(cancelled).toBe(false);
    expect(confirmCancel).toHaveBeenCalledOnce();
    expect(editMessage).not.toHaveBeenCalled();
    expect(draftOf(scope).edit?.item).toBe("u1");

    // Edit failure keeps edit mode and edited text intact.
    updateDraft(scope, (d) => ({ ...d, text: "改过的话" }));
    previewEdit.mockResolvedValueOnce(preview());
    editMessage.mockRejectedValueOnce(new Error("boom"));
    const failed = await submitEditMessage({
      nodeId: "n1",
      sessionName: "sessions/s1",
      scope,
      edit: draftOf(scope).edit!,
      text: "改过的话",
      attachments: [],
      agentTitle: "Claude Code",
      confirm: vi.fn(async () => "keep-files" as const),
    });
    expect(failed).toBe(false);
    expect(draftOf(scope).edit?.item).toBe("u1");
    expect(draftOf(scope).text).toBe("改过的话");

    // Success exits edit mode and restores the saved draft.
    previewEdit.mockResolvedValueOnce(preview());
    editMessage.mockResolvedValueOnce(
      create(EditMessageResponseSchema, {
        session: create(SessionSchema, { name: "sessions/s1", state: SessionState.RUNNING }),
        droppedTurns: 1,
        turnSeq: 2n,
      }),
    );
    const ok = await submitEditMessage({
      nodeId: "n1",
      sessionName: "sessions/s1",
      scope,
      edit: draftOf(scope).edit!,
      text: "改过的话",
      attachments: [],
      agentTitle: "Claude Code",
      confirm: vi.fn(async () => "keep-files" as const),
    });
    expect(ok).toBe(true);
    expect(editMessage).toHaveBeenLastCalledWith({
      session: "sessions/s1",
      item: "u1",
      text: "改过的话",
      attachments: [],
      restoreFiles: false,
    });
    expect(draftOf(scope)).toEqual({ text: "原草稿", attachments: [] });
  });
});

describe("interruptWithWithdraw (§1.6)", () => {
  it("sends withdrawIfOnlyThinking=true and prepends withdrawn text and attachments ahead of existing input", async () => {
    const scope = "n1/sessions/s1";
    updateDraft(scope, (d) => ({
      ...d,
      text: "刚打的新草稿",
      attachments: [
        {
          key: "k-cur",
          name: "cur.png",
          mimeType: "image/png",
          size: 20,
          uploaded: { id: "att-cur", name: "cur.png", mimeType: "image/png", size: 20 },
        },
      ],
    }));
    interrupt.mockResolvedValueOnce(
      create(InterruptResponseSchema, {
        withdrawnMessage: create(UserMessageSchema, {
          text: "只思考时撤回的提问",
          attachments: [create(AttachmentSchema, { id: "att-old", name: "old.txt", mimeType: "text/plain", size: 12n })],
        }),
      }),
    );

    const withdrew = await interruptWithWithdraw("n1", "sessions/s1", scope);
    expect(withdrew).toBe(true);
    expect(interrupt).toHaveBeenCalledWith({ session: "sessions/s1", withdrawIfOnlyThinking: true });
    const draft = draftOf(scope);
    expect(draft.edit).toBeUndefined();
    expect(draft.text).toBe("只思考时撤回的提问\n刚打的新草稿");
    expect(draft.attachments.map((a) => a.uploaded?.id)).toEqual(["att-old", "att-cur"]);
  });
});

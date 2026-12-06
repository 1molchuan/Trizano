import { useRef } from "react";

import {
  CheckpointAvailability,
  ConversationTruncation,
  type PreviewEditResponse,
} from "@trizano/proto/node/v1/session";
import type { ReviewFile } from "@trizano/proto/node/v1/review";

import { DiffStat } from "~/components/session/timeline/DiffView";
import {
  AlertDialog,
  AlertDialogClose,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogPopup,
  AlertDialogTitle,
} from "~/components/ui/alert-dialog";
import { Button } from "~/components/ui/button";
import { markInterrupted } from "~/lib/notifications";
import type { UploadedAttachment } from "~/lib/uploads";
import { nodeApi } from "~/rpc/client";
import { exitEditDraft, prependWithdrawnDraft, type EditDraft } from "~/state/drafts";
import { timelineKey } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

export type EditConfirmChoice = "cancel" | "keep-files" | "restore-files";

export interface EditConfirmSpec {
  title: string;
  notices: string[];
  files: ReviewFile[];
  /** True when the user may choose between restoring and keeping changed files. */
  canRestoreFiles: boolean;
  confirmLabel: string;
  destructive: boolean;
}

/**
 * Decides whether editing or withdrawing a message needs confirmation and what
 * the dialog must show; returns undefined when the edit can run straight away.
 */
export function editConfirmSpec(
  preview: PreviewEditResponse,
  { withdraw, turnIndex, agentTitle }: { withdraw: boolean; turnIndex: number; agentTitle: string },
): EditConfirmSpec | undefined {
  const canRestoreFiles = preview.filesAvailability === CheckpointAvailability.AVAILABLE && preview.files.length > 0;
  const filesUnavailable =
    preview.filesAvailability === CheckpointAvailability.TOO_LARGE ||
    preview.filesAvailability === CheckpointAvailability.UNAVAILABLE;
  const rebuild = preview.truncation === ConversationTruncation.REBUILD;
  const notices: string[] = [];
  if (preview.droppedTurns > 1) notices.push(`将清掉之后的 ${preview.droppedTurns - 1} 轮对话`);
  if (preview.running) notices.push("会先停止当前这一轮");
  if (preview.queuedMessages > 0) notices.push(`排队中的 ${preview.queuedMessages} 条消息也会清掉`);
  if (rebuild) notices.push(`${agentTitle} 不支持原生截断，会开新会话并用前 ${turnIndex - 1} 轮记录重建上下文`);
  if (filesUnavailable) notices.push(`无法回退文件：${preview.filesUnavailableReason}`);
  if (!withdraw && !canRestoreFiles && notices.length === 0) return undefined;
  return {
    title: withdraw ? "撤回这条消息？" : canRestoreFiles ? "重发并回退文件？" : "确认重新发送？",
    notices,
    files: canRestoreFiles ? preview.files : [],
    canRestoreFiles,
    confirmLabel: filesUnavailable ? "仅截断对话" : withdraw ? "撤回" : "确定",
    destructive: withdraw,
  };
}

/** Previews, confirms when needed, and submits an edit or withdrawal; keeps edit mode on cancel or failure. */
export async function submitEditMessage({
  nodeId,
  sessionName,
  scope,
  edit,
  text,
  attachments,
  agentTitle,
  confirm,
}: {
  nodeId: string;
  sessionName: string;
  scope: string;
  edit: EditDraft;
  text: string;
  attachments: UploadedAttachment[];
  agentTitle: string;
  confirm: (spec: EditConfirmSpec) => Promise<EditConfirmChoice>;
}): Promise<boolean> {
  const api = nodeApi(nodeId).sessions;
  const preview = await attempt("无法预览编辑影响", () => api.previewEdit({ session: sessionName, item: edit.item }));
  if (!preview) return false;
  const withdraw = text === "" && attachments.length === 0;
  const spec = editConfirmSpec(preview, { withdraw, turnIndex: edit.turnIndex, agentTitle });
  let restoreFiles = false;
  if (spec) {
    const choice = await confirm(spec);
    if (choice === "cancel") return false;
    restoreFiles = choice === "restore-files";
  }
  const res = await attempt(withdraw ? "撤回失败" : "重新发送失败", () =>
    api.editMessage({
      session: sessionName,
      item: edit.item,
      text,
      attachments: attachments.map((a) => a.id),
      restoreFiles,
    }),
  );
  if (!res) return false;
  if (res.session) putSession(nodeId, res.session);
  exitEditDraft(scope);
  const detail = restoreFiles
    ? "已回退相关文件改动"
    : res.droppedTurns > 1
      ? withdraw
        ? `已移除 ${res.droppedTurns} 轮对话`
        : `已移除后续 ${res.droppedTurns - 1} 轮对话`
      : undefined;
  toast(withdraw ? "已撤回消息" : "已重新发送", detail, { tone: "success", duration: 2500 });
  return true;
}

/** Interrupts a running turn and puts the user's message back into draftScope when the node withdrew it. */
export async function interruptWithWithdraw(
  nodeId: string,
  sessionName: string,
  draftScope: string,
  errorTitle = "无法中断",
): Promise<boolean> {
  markInterrupted(timelineKey(nodeId, sessionName));
  const res = await attempt(errorTitle, () =>
    nodeApi(nodeId).sessions.interrupt({ session: sessionName, withdrawIfOnlyThinking: true }),
  );
  if (!res?.withdrawnMessage) return false;
  prependWithdrawnDraft(draftScope, res.withdrawnMessage);
  return true;
}

export function EditConfirmDialog({
  spec,
  onChoose,
}: {
  spec: EditConfirmSpec | undefined;
  onChoose: (choice: EditConfirmChoice) => void;
}) {
  // Enter takes the primary choice, as in Cursor: restoring files when offered.
  const primary = useRef<HTMLButtonElement>(null);
  return (
    <AlertDialog open={spec !== undefined} onOpenChange={(open) => !open && onChoose("cancel")}>
      {spec && (
        <AlertDialogPopup initialFocus={primary}>
          <AlertDialogHeader>
            <AlertDialogTitle>{spec.title}</AlertDialogTitle>
            {spec.notices.length > 0 && (
              <AlertDialogDescription className="space-y-1">
                {spec.notices.map((line) => (
                  <span key={line} className="block">
                    {line}
                  </span>
                ))}
              </AlertDialogDescription>
            )}
            {spec.files.length > 0 && (
              <div className="mt-2 max-h-56 overflow-y-auto rounded-lg border border-border bg-muted/35 text-left">
                <ul className="divide-y divide-divider/60">
                  {spec.files.map((f) => (
                    <li key={f.path} className="flex items-center justify-between gap-2 px-3 py-1.5 text-xs">
                      <span className="min-w-0 truncate font-mono text-foreground" title={f.path}>
                        {f.path}
                      </span>
                      {f.binary ? (
                        <span className="shrink-0 text-muted-foreground">二进制</span>
                      ) : (
                        <DiffStat adds={f.added} dels={f.removed} />
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogClose render={<Button variant="ghost" />}>取消</AlertDialogClose>
            {spec.canRestoreFiles ? (
              <>
                <Button variant="outline" onClick={() => onChoose("keep-files")}>
                  不回退文件
                </Button>
                <Button ref={primary} variant="default" onClick={() => onChoose("restore-files")}>
                  回退文件
                </Button>
              </>
            ) : (
              <Button ref={primary} variant={spec.destructive ? "destructive" : "default"} onClick={() => onChoose("keep-files")}>
                {spec.confirmLabel}
              </Button>
            )}
          </AlertDialogFooter>
        </AlertDialogPopup>
      )}
    </AlertDialog>
  );
}

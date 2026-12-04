// Confirmation dialog for removing a linked git worktree: archives any bound
// unarchived sessions first, then calls RemoveWorktree and refreshes the list.

import { useEffect, useState } from "react";

import type { Worktree } from "@molchuan/proto/node/v1/git";
import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { StatusDot, useSessionStatus } from "~/components/SessionBits";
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
import { Checkbox } from "~/components/ui/checkbox";
import { Spinner } from "~/components/ui/spinner";
import { removeWorktree } from "~/lib/git";
import { nodeApi } from "~/rpc/client";
import { panes } from "~/state/panes";
import { putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

export function RemoveWorktreeDialog({
  scope,
  nodeId,
  workspaceName,
  currentSession,
  viewedWorktree,
  worktree,
  sessions,
  onClose,
}: {
  scope: string;
  nodeId: string;
  workspaceName: string;
  currentSession: Session;
  viewedWorktree: string;
  worktree: Worktree | null;
  sessions: Session[];
  onClose: () => void;
}) {
  const [force, setForce] = useState(false);
  const [deleteBranch, setDeleteBranch] = useState(false);
  const [removing, setRemoving] = useState(false);

  useEffect(() => {
    setForce(false);
    setDeleteBranch(false);
  }, [worktree?.path]);

  const hasRunning = sessions.some((s) => s.state === SessionState.RUNNING);

  const handleConfirm = async () => {
    if (!worktree) return;
    setRemoving(true);
    try {
      for (const s of sessions) {
        const res = await attempt(`无法归档会话「${s.title}」`, () =>
          nodeApi(nodeId).sessions.updateSession({ name: s.name, archived: true }),
        );
        if (!res) return;
        putSession(nodeId, res.session!);
      }
      const ok = await removeWorktree(nodeId, workspaceName, worktree.path, {
        force,
        deleteBranch: worktree.branch ? deleteBranch : false,
      });
      if (!ok) return;
      if (viewedWorktree === worktree.path) {
        panes.showGit(scope, "worktrees", currentSession.worktreePath === worktree.path ? "" : currentSession.worktreePath);
      }
      toast("已移除 Worktree", worktree.branch || worktree.path, { tone: "success", duration: 2500 });
      onClose();
    } finally {
      setRemoving(false);
    }
  };

  return (
    <AlertDialog open={worktree !== null} onOpenChange={(open) => !open && !removing && onClose()}>
      {worktree && (
        <AlertDialogPopup>
          <AlertDialogHeader>
            <AlertDialogTitle>移除 Worktree？</AlertDialogTitle>
            <AlertDialogDescription>
              {worktree.prunable ? "目录已缺失，移除将清理该 Worktree 的 Git 记录。" : "将从磁盘移除该 Worktree 目录。"}
            </AlertDialogDescription>
          </AlertDialogHeader>

          <div className="flex flex-col gap-3 px-6 pb-5 text-sm">
            <div className="flex flex-col gap-1 rounded-xl border border-border bg-muted/40 px-3 py-2.5 text-xs">
              <div className="flex items-baseline gap-2">
                <span className="shrink-0 text-muted-foreground">分支</span>
                <span className="min-w-0 truncate font-medium text-foreground">
                  {worktree.branch || (worktree.head ? `分离于 ${worktree.head.slice(0, 7)}` : "无分支")}
                </span>
              </div>
              <div className="flex items-baseline gap-2">
                <span className="shrink-0 text-muted-foreground">路径</span>
                <span className="min-w-0 break-all font-mono text-[11px] text-foreground/85">{worktree.path}</span>
              </div>
            </div>

            {sessions.length > 0 && (
              <div className="flex flex-col gap-1.5 rounded-xl border border-border bg-muted/30 px-3 py-2.5 text-xs">
                <span className="font-medium text-foreground">移除前将同时归档以下 {sessions.length} 个会话：</span>
                <ul className="pane-scroll flex max-h-32 flex-col gap-1 overflow-y-auto">
                  {sessions.map((s) => (
                    <DialogSessionItem key={s.name} nodeId={nodeId} session={s} />
                  ))}
                </ul>
                {hasRunning && <p className="text-destructive-foreground">存在运行中的会话，请先停止后再移除。</p>}
              </div>
            )}

            <div className="flex flex-col gap-2">
              <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-border bg-muted/40 px-3 py-2.5 text-xs transition-colors hover:bg-muted/65">
                <Checkbox checked={force} onCheckedChange={setForce} disabled={removing} className="mt-0.5" />
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span className="font-medium text-foreground">强制删除未提交的改动</span>
                  <span className="text-muted-foreground">
                    {worktree.changedFiles > 0
                      ? `当前有 ${worktree.changedFiles} 个未提交文件，勾选后将丢弃并删除目录`
                      : "即使存在未提交改动也强制移除（git worktree remove --force）"}
                  </span>
                </span>
              </label>

              <label
                className={
                  worktree.branch
                    ? "flex cursor-pointer items-start gap-2.5 rounded-xl border border-border bg-muted/40 px-3 py-2.5 text-xs transition-colors hover:bg-muted/65"
                    : "flex cursor-not-allowed items-start gap-2.5 rounded-xl border border-border bg-muted/20 px-3 py-2.5 text-xs opacity-60"
                }
              >
                <Checkbox
                  checked={deleteBranch}
                  onCheckedChange={setDeleteBranch}
                  disabled={removing || !worktree.branch}
                  className="mt-0.5"
                />
                <span className="flex min-w-0 flex-col gap-0.5">
                  <span className="font-medium text-foreground">同时删除本地分支</span>
                  <span className="text-muted-foreground">
                    {worktree.branch
                      ? `仅安全删除已合并的分支「${worktree.branch}」（git branch -d）`
                      : "当前处于分离 HEAD 状态，无可删除的本地分支"}
                  </span>
                </span>
              </label>
            </div>
          </div>

          <AlertDialogFooter>
            <AlertDialogClose render={<Button variant="ghost" disabled={removing} />}>取消</AlertDialogClose>
            <Button variant="destructive" disabled={removing || hasRunning} onClick={() => void handleConfirm()}>
              {removing && <Spinner className="size-3.5" />}
              {removing ? "正在移除…" : "移除"}
            </Button>
          </AlertDialogFooter>
        </AlertDialogPopup>
      )}
    </AlertDialog>
  );
}

function DialogSessionItem({ nodeId, session }: { nodeId: string; session: Session }) {
  const status = useSessionStatus(nodeId, session);
  return (
    <li className="flex items-center gap-1.5 text-foreground/90">
      <AgentIcon agent={session.agent} className="size-3.5 shrink-0" />
      <span className="min-w-0 flex-1 truncate">{session.title || "未命名会话"}</span>
      {status && <StatusDot status={status} />}
    </li>
  );
}

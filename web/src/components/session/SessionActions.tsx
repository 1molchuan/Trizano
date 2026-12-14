// The one list of what can be done to a session: the title menu, the
// sidebar row's context menu and the command palette all show it. The list
// follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/threadActionMenu.logic.ts.

import { ConnectError } from "@connectrpc/connect";
import { useLocation, useNavigate } from "@tanstack/react-router";
import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  ArrowRightLeftIcon,
  CodeXmlIcon,
  Columns2Icon,
  CopyIcon,
  FolderIcon,
  PencilIcon,
  PinIcon,
  PinOffIcon,
  SparklesIcon,
  SquareTerminalIcon,
  Trash2Icon,
  type LucideIcon,
} from "lucide-react";
import { Fragment } from "react";

import type { Session } from "@trizano/proto/node/v1/session";

import { keyOf, planArchive, type ArchivePlan } from "~/components/sidebar/archive";
import type { Placed } from "~/components/sidebar/model";
import { archiveUndo, UNDO_MS, useArchiveUndo } from "~/components/sidebar/archiveUndo";
import { confirm, confirmWithOption } from "~/components/ui/confirm";
import { MenuItem, MenuSeparator } from "~/components/ui/menu";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { isDiscussionSession } from "~/lib/discussion";
import { getSetting, useSetting } from "~/lib/settings";
import { nodeApi } from "~/rpc/client";
import { MAX_PANES, countLeaves, findSessionLeaf, splitSession, useSplitSession } from "~/state/split";
import { sessionIdOf, useAppStore, useNode } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

export interface SessionAction {
  id: string;
  label: string;
  icon: LucideIcon;
  destructive?: boolean;
  disabled?: boolean;
  run(): void;
}

async function update(nodeId: string, title: string, req: { name: string; title?: string; pinned?: boolean; archived?: boolean }) {
  const res = await attempt(title, () => nodeApi(nodeId).sessions.updateSession(req));
  if (res) putSession(nodeId, res.session!);
  return res !== undefined;
}

export function renameSession(nodeId: string, session: Session, title: string) {
  if (!title || title === session.title) return;
  void update(nodeId, "无法重命名", { name: session.name, title });
}

export async function regenerateSessionTitle(nodeId: string, session: Session) {
  const res = await attempt("无法自动生成标题", () =>
    nodeApi(nodeId).sessions.regenerateSessionTitle({ name: session.name }),
  );
  if (res?.session) {
    putSession(nodeId, res.session);
    toast("会话标题已更新", res.session.title, { tone: "success", duration: 2500 });
  }
}

export function setPinned(nodeId: string, session: Session, pinned: boolean) {
  void update(nodeId, pinned ? "无法置顶" : "无法取消置顶", { name: session.name, pinned });
}

/**
 * Archives the session or brings it back. Archiving offers to undo: in the
 * sidebar's footer when it is on screen, else in a toast; Mod+Z either way.
 */
export async function setArchived(nodeId: string, session: Session, archived: boolean) {
  if (archived) return archiveSessions(planArchive(useAppStore.getState().nodes, [{ nodeId, session }]));
  await update(nodeId, "无法取回", { name: session.name, archived });
}

export async function requestArchive(nodeId: string, session: Session, only = false) {
  if (getSetting("confirmArchive") && !(await confirm({ title: "归档「" + session.title + "」？", action: "归档" }))) return;
  const { nodes } = useAppStore.getState();
  const current = nodes[nodeId]?.sessions[session.name];
  if (current) await archiveSessions(planArchive(nodes, [{ nodeId, session: current }], only ? "only" : "tree"));
}

async function changeArchive({ nodeId, session }: Placed, archived: boolean): Promise<boolean> {
  try {
    const res = await nodeApi(nodeId).sessions.updateSession({ name: session.name, archived });
    putSession(nodeId, res.session!);
    return true;
  } catch (err) {
    toast((archived ? "无法归档" : "无法取回") + "「" + session.title + "」", ConnectError.from(err).message, { tone: "error" });
    return false;
  }
}

export async function archiveSessions({ targets, restore, skipped }: ArchivePlan) {
  if (skipped) toast(skipped);
  const done: Placed[] = [];
  for (const p of targets) {
    if (!(await changeArchive(p, true))) break;
    done.push(p);
    for (const child of restore.get(keyOf(p)) ?? []) await changeArchive(child, false);
  }
  if (!done.length || archiveUndo.offerBatch(done)) return;
  const offer = useArchiveUndo.getState().pending;
  toast(done.length === 1 ? "已归档「" + done[0]!.session.title + "」" : "已归档 " + done.length + " 个会话", undefined, {
    tone: "success",
    duration: UNDO_MS,
    actions: [{ label: "撤销", run: () => {
      if (useArchiveUndo.getState().pending === offer) void undoArchive();
    } }],
  });
}

/** Restore parents before their descendants. */
export async function undoArchive() {
  const undo = archiveUndo.take();
  if (undo) {
    for (const p of undo.batch.toReversed()) await changeArchive(p, false);
  }
}

/** Deletes the session once the person confirmed, when the settings ask to; true when it is gone. */
export async function removeSession(nodeId: string, session: Session): Promise<boolean> {
  const hasWorktree = session.worktreePath !== "" && !session.sideSessionOf;
  let removeWorktree = false;
  if (getSetting("confirmDelete") || hasWorktree) {
    const res = await confirmWithOption({
      title: `删除${isDiscussionSession(session) ? "讨论室" : "会话"}「${session.title}」？`,
      description: isDiscussionSession(session)
        ? "讨论室记录会被删除，参与者的子会话将保留并自动归档。"
        : "对话记录会一起删除，无法恢复。",
      action: "删除",
      destructive: true,
      ...(hasWorktree
        ? {
            option: {
              label: "同时清理 Git Worktree 目录",
              description: `仅在无未提交改动时安全移除（${session.worktreeBranch || session.worktreePath}）`,
              defaultChecked: false,
            },
          }
        : {}),
    });
    if (!res.confirmed) return false;
    removeWorktree = res.checked;
  }
  return (
    (await attempt("无法删除会话", () =>
      nodeApi(nodeId).sessions.deleteSession({ name: session.name, removeWorktree }),
    )) !== undefined
  );
}

export async function copyText(text: string, done: string) {
  const copied = await attempt("无法复制", async () => {
    await navigator.clipboard.writeText(text);
    return true;
  });
  if (copied) toast(done, text, { tone: "success", duration: 2500 });
}

export function useSessionActions(
  nodeId: string,
  session: Session,
  opts?: { onRename?: () => void; onHandoff?: () => void },
): SessionAction[] {
  const node = useNode(nodeId)!;
  const editor = useSetting("editor");
  const canOpenIn = useCanOpenIn();
  const navigate = useNavigate();
  const pathname = useLocation({ select: (l) => l.pathname });
  const splitRoot = useSplitSession((s) => s.root);
  const inStage = pathname === "/" || pathname.startsWith("/s/");
  const alreadyOpen = findSessionLeaf(splitRoot, nodeId, session.name) !== undefined;
  const splitFull = countLeaves(splitRoot) >= MAX_PANES && !alreadyOpen;
  // The session's own checkout; none when its workspace was removed under it.
  const root = session.worktreePath || node.workspaces[session.workspace]?.path;
  const agent = node.agents.find((a) => a.id === session.agent);
  const id = sessionIdOf(session.name);
  const archived = session.archiveTime !== undefined;

  const openNative = async () => {
    const res = await attempt("无法打开终端", () =>
      nodeApi(nodeId).terminals.createTerminal({ workspace: session.workspace, agent: session.agent }),
    );
    if (res) void navigate({ to: "/t/$node/$terminal", params: { node: nodeId, terminal: res.terminal!.name.slice("terminals/".length) } });
  };
  const remove = async () => {
    if (await removeSession(nodeId, session)) splitSession.forget(nodeId, session.name);
  };

  const actions: (SessionAction | false)[] = [
    opts?.onRename !== undefined && { id: "rename", label: "重命名", icon: PencilIcon, run: opts.onRename },
    {
      id: "regenerate-title",
      label: session.titleGenerating ? "正在生成标题…" : "AI 重新生成标题",
      icon: SparklesIcon,
      disabled: session.titleGenerating,
      run: () => void regenerateSessionTitle(nodeId, session),
    },
    opts?.onHandoff !== undefined && { id: "handoff", label: "交接上下文…", icon: ArrowRightLeftIcon, run: opts.onHandoff },
    {
      id: "split-open",
      label: "在右侧分屏打开",
      icon: Columns2Icon,
      disabled: splitFull,
      run: () => {
        splitSession.openBeside(nodeId, session.name);
        if (!inStage) void navigate({ to: "/s/$node/$session", params: { node: nodeId, session: id } });
      },
    },
    session.pinned
      ? { id: "unpin", label: "取消置顶", icon: PinOffIcon, run: () => setPinned(nodeId, session, false) }
      : { id: "pin", label: "置顶", icon: PinIcon, run: () => setPinned(nodeId, session, true) },
    archived
      ? { id: "unarchive", label: "取回", icon: ArchiveRestoreIcon, run: () => void setArchived(nodeId, session, false) }
      : { id: "archive", label: "归档", icon: ArchiveIcon, run: () => void requestArchive(nodeId, session) },
    { id: "copy-id", label: "复制会话 ID", icon: CopyIcon, run: () => void copyText(id, "已复制会话 ID") },
    root !== undefined && { id: "copy-path", label: "复制工作目录", icon: FolderIcon, run: () => void copyText(root, "已复制工作目录") },
    canOpenIn &&
      root !== undefined && {
        id: "open-in",
        label: `在 ${editorOf(editor).title} 中打开`,
        icon: CodeXmlIcon,
        run: () => openIn(editor, node.node, root, { directory: true }),
      },
    !isDiscussionSession(session) && {
      id: "native",
      label: "在终端打开原版 CLI",
      icon: SquareTerminalIcon,
      disabled: !agent || agent.unavailableReason !== "",
      run: () => void openNative(),
    },
    { id: "delete", label: "删除会话", icon: Trash2Icon, destructive: true, run: () => void remove() },
  ];
  return actions.filter((a) => a !== false);
}

/** The actions as menu items, the destructive ones set apart; for a Menu or a ContextMenu popup. */
export function SessionActionItems({ actions }: { actions: SessionAction[] }) {
  return actions.map((a) => (
    <Fragment key={a.id}>
      {a.destructive && <MenuSeparator />}
      <MenuItem variant={a.destructive ? "destructive" : "default"} disabled={a.disabled} onClick={a.run}>
        <a.icon />
        {a.label}
      </MenuItem>
    </Fragment>
  ));
}

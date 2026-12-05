// Folder header follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/sidebar/SidebarProjectFolderHeader.tsx.

import { Link, useNavigate, useParams } from "@tanstack/react-router";
import { BookOpenIcon, ChevronDownIcon, CodeXmlIcon, CopyIcon, DownloadIcon, FolderIcon, ListChecksIcon, PlusIcon, SquarePenIcon, SquareTerminalIcon, Trash2Icon } from "lucide-react";
import { useMemo, useState, type ReactElement } from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";
import type { Session } from "@trizano/proto/node/v1/session";
import type { Terminal } from "@trizano/proto/node/v1/terminal";
import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { AggregateDot } from "~/components/SessionBits";
import { KnowledgeDialog } from "~/components/panes/knowledge/KnowledgePane";
import { ImportNativeDialog } from "~/components/session/ImportNativeDialog";
import { copyText } from "~/components/session/SessionActions";
import { ScriptDialog } from "~/components/session/ScriptDialog";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { ContextMenu, ContextMenuItem, ContextMenuPopup, ContextMenuSeparator, ContextMenuTrigger } from "~/components/ui/context-menu";
import { Hint } from "~/components/ui/hint";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { isUnseenCompletion, useSeenRevision } from "~/lib/seen";
import { getSetting, useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { panes } from "~/state/panes";
import { sessionIdOf, timelineKey, useAppStore, useNode } from "~/state/store";
import { attempt } from "~/state/toast";

import { SHOWN, aggregateStatus, collectSubtreePlaced, sessionKey, subtreeStats, type DelegationIndex, type Placed } from "./model";
import { SessionRow } from "./SessionRow";
import { TerminalRow } from "./TerminalRow";
import { folderKey, sidebarView, useSidebarView } from "./view";

/** A workspace with its sessions (nested delegation trees) and agent terminals. */
export function WorkspaceFolder(props: {
  nodeId: string;
  workspace: Workspace;
  sessions: Session[];
  terminals: Terminal[];
  delegation: DelegationIndex;
  /** Sessions are filtered by a search: show every one. */
  searching: boolean;
}) {
  const { nodeId, workspace, sessions, terminals, delegation, searching } = props;
  const navigate = useNavigate();
  const online = useNode(nodeId)!.node.state === NodeState.ONLINE;
  const seenRev = useSeenRevision();
  const key = folderKey(nodeId, workspace.name);
  const collapsed = useSidebarView((s) => s.folded[key] ?? false);
  const all = useSidebarView((s) => s.more[key] ?? false);
  const shown = searching || all ? sessions : sessions.slice(0, SHOWN);
  const open = searching || !collapsed;
  const agg = useMemo(() => {
    void seenRev;
    if (open || !online) return undefined;
    return aggregateStatus(
      collectSubtreePlaced(sessions.map((session) => ({ nodeId, session })), delegation),
      isUnseenCompletion,
    );
  }, [open, online, nodeId, sessions, delegation, seenRev]);

  const openTerminal = async () => {
    const res = await attempt("无法打开终端", () => nodeApi(nodeId).terminals.createTerminal({ workspace: workspace.name }));
    if (res) void navigate({ to: "/t/$node/$terminal", params: { node: nodeId, terminal: res.terminal!.name.slice("terminals/".length) } });
  };

  return (
    <li className="group/workspace-folder relative list-none">
      <WorkspaceMenu nodeId={nodeId} workspace={workspace} sessions={sessions} onOpenTerminal={() => void openTerminal()}>
        <button
          type="button"
          aria-expanded={open}
          onClick={() => sidebarView.toggleFolded(key)}
          title={workspace.path}
          className="flex h-8 w-full cursor-pointer items-center gap-2 rounded-lg px-(--sidebar-row-content-inset) text-left outline-none transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
        >
          <FolderIcon className="size-3.5 shrink-0 text-sidebar-muted-foreground" />
          <span
            className={cn(
              "min-w-0 flex-1 truncate font-medium text-[13px]",
              online ? "text-sidebar-foreground/90" : "text-sidebar-muted-foreground",
            )}
          >
            {workspace.title}
          </span>
          {agg && (
            <AggregateDot
              kind={agg}
              className="group-focus-within/workspace-folder:invisible group-hover/workspace-folder:invisible pointer-coarse:invisible"
            />
          )}
          <span className="text-sidebar-muted-foreground text-xs tabular-nums group-focus-within/workspace-folder:invisible group-hover/workspace-folder:invisible pointer-coarse:invisible">
            {sessions.length || ""}
          </span>
          <ChevronDownIcon className={cn("size-3 shrink-0 text-sidebar-muted-foreground transition-transform", !open && "-rotate-90")} />
        </button>
      </WorkspaceMenu>
      <span className="absolute top-1 right-6 flex items-center gap-0.5 opacity-0 focus-within:opacity-100 group-hover/workspace-folder:opacity-100 pointer-coarse:opacity-100">
        <Hint label="打开终端">
          <Button
            variant="ghost"
            size="icon-xs"
            aria-label={`在 ${workspace.title} 打开终端`}
            onClick={() => void openTerminal()}
          >
            <SquareTerminalIcon />
          </Button>
        </Hint>
        <Hint label="新会话">
          <Button
            variant="ghost"
            size="icon-xs"
            render={<Link to="/" search={{ node: nodeId, workspace: workspace.name }} />}
            aria-label={`在 ${workspace.title} 新建会话`}
          >
            <PlusIcon />
          </Button>
        </Hint>
      </span>
      {open && (
        <ul className="flex flex-col gap-px">
          {terminals.map((t) => (
            <TerminalRow key={t.name} nodeId={nodeId} terminal={t} />
          ))}
          {shown.map((s) => (
            <SessionTreeBranch
              key={s.name}
              placed={{ nodeId, session: s }}
              parentNodeId={nodeId}
              delegation={delegation}
              depth={0}
              isLastChild={false}
              searching={searching}
            />
          ))}
          {!searching && sessions.length > SHOWN && (
            <li className="list-none">
              <button
                type="button"
                onClick={() => sidebarView.setMore(key, !all)}
                className="flex h-7 w-full items-center rounded-md ps-9 text-sidebar-muted-foreground text-xs hover:bg-sidebar-accent hover:text-sidebar-foreground"
              >
                {all ? "收起" : `显示更多（${sessions.length - shown.length}）`}
              </button>
            </li>
          )}
        </ul>
      )}
    </li>
  );
}

/** Renders a session and its delegated children recursively, however deep; the rows' indent stops at MAX_TREE_DEPTH. */
export function SessionTreeBranch({
  placed,
  parentNodeId,
  delegation,
  depth,
  isLastChild,
  ancestorsLast = [],
  searching,
  place = false,
}: {
  placed: Placed;
  parentNodeId: string;
  delegation: DelegationIndex;
  depth: number;
  isLastChild: boolean;
  ancestorsLast?: boolean[];
  searching: boolean;
  place?: boolean;
}) {
  const key = sessionKey(placed.nodeId, placed.session.name);
  const expanded = useSidebarView((s) => s.expandedParents[key]);
  const hideChildSessions = useSetting("hideChildSessions");
  const nodes = useAppStore((s) => s.nodes);
  const kids = searching || hideChildSessions ? [] : (delegation.childrenByParent.get(key) ?? []);
  const stats = kids.length > 0 ? subtreeStats(key, delegation) : undefined;
  const open = expanded ?? (stats !== undefined && (stats.running > 0 || stats.waiting > 0));
  const remoteTitle = depth > 0 && placed.nodeId !== parentNodeId ? (nodes[placed.nodeId]?.node.title ?? placed.nodeId) : undefined;
  const childAncestorsLast = depth > 0 ? [...ancestorsLast, isLastChild] : ancestorsLast;

  return (
    <>
      <SessionRow
        nodeId={placed.nodeId}
        session={placed.session}
        place={place && depth === 0}
        depth={depth}
        isLastChild={isLastChild}
        ancestorsLast={ancestorsLast}
        childStats={stats}
        childrenOpen={open}
        onToggleChildren={kids.length > 0 ? () => sidebarView.setParentExpanded(key, !open) : undefined}
        remoteNodeTitle={remoteTitle}
      />
      {open &&
        kids.map((child, i) => (
          <SessionTreeBranch
            key={sessionKey(child.nodeId, child.session.name)}
            placed={child}
            parentNodeId={placed.nodeId}
            delegation={delegation}
            depth={depth + 1}
            isLastChild={i === kids.length - 1}
            ancestorsLast={childAncestorsLast}
            searching={searching}
          />
        ))}
    </>
  );
}

/** The workspace header's context menu. */
function WorkspaceMenu({
  nodeId,
  workspace,
  sessions,
  onOpenTerminal,
  children,
}: {
  nodeId: string;
  workspace: Workspace;
  sessions: Session[];
  onOpenTerminal: () => void;
  children: ReactElement;
}) {
  const node = useNode(nodeId)!;
  const editor = useSetting("editor");
  const canOpenIn = useCanOpenIn();
  const navigate = useNavigate();
  const params = useParams({ strict: false });
  const [scripts, setScripts] = useState(false);
  const [importing, setImporting] = useState(false);
  const [knowledgeOpen, setKnowledgeOpen] = useState(false);

  const openKnowledge = () => {
    const current =
      params.node === nodeId && params.session
        ? sessions.find((s) => sessionIdOf(s.name) === params.session)
        : undefined;
    const target = current ?? sessions[0];
    if (target) {
      panes.open(timelineKey(nodeId, target.name), "knowledge");
      if (!current) {
        void navigate({ to: "/s/$node/$session", params: { node: nodeId, session: sessionIdOf(target.name) } });
      }
      return;
    }
    setKnowledgeOpen(true);
  };

  const remove = async () => {
    const yes =
      !getSetting("confirmDelete") ||
      (await confirm({
        title: `移除工作区「${workspace.title}」？`,
        description: "只从列表里移除，目录和其中的文件不受影响。工作区里还有会话或终端时不能移除。",
        action: "移除",
        destructive: true,
      }));
    if (yes) void attempt("无法移除工作区", () => nodeApi(nodeId).workspaces.deleteWorkspace({ name: workspace.name }));
  };

  return (
    <>
      <ContextMenu>
        <ContextMenuTrigger render={children} />
        <ContextMenuPopup className="w-52">
          <ContextMenuItem onClick={() => void navigate({ to: "/", search: { node: nodeId, workspace: workspace.name } })}>
            <SquarePenIcon />
            在此新建会话
          </ContextMenuItem>
          <ContextMenuItem onClick={onOpenTerminal}>
            <SquareTerminalIcon />
            打开终端
          </ContextMenuItem>
          <ContextMenuItem onClick={openKnowledge}>
            <BookOpenIcon />
            项目知识
          </ContextMenuItem>
          {canOpenIn && (
            <ContextMenuItem onClick={() => openIn(editor, node.node, workspace.path, { directory: true })}>
              <CodeXmlIcon />在 {editorOf(editor).title} 中打开
            </ContextMenuItem>
          )}
          <ContextMenuItem onClick={() => void copyText(workspace.path, "已复制路径")}>
            <CopyIcon />
            复制路径
          </ContextMenuItem>
          <ContextMenuItem onClick={() => setImporting(true)}>
            <DownloadIcon />
            导入本机 CLI 会话…
          </ContextMenuItem>
          <ContextMenuItem onClick={() => setScripts(true)}>
            <ListChecksIcon />
            项目脚本…
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem variant="destructive" onClick={() => void remove()}>
            <Trash2Icon />
            移除工作区
          </ContextMenuItem>
        </ContextMenuPopup>
      </ContextMenu>
      <ScriptDialog nodeId={nodeId} workspace={workspace} open={scripts} onOpenChange={setScripts} />
      <KnowledgeDialog nodeId={nodeId} workspace={workspace} open={knowledgeOpen} onOpenChange={setKnowledgeOpen} />
      <ImportNativeDialog
        open={importing}
        onOpenChange={setImporting}
        nodeId={nodeId}
        workspaceName={workspace.name}
        workspaceTitle={workspace.title}
      />
    </>
  );
}

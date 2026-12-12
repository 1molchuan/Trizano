// Folder header follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/sidebar/SidebarProjectFolderHeader.tsx.

import { Link, useNavigate, useParams } from "@tanstack/react-router";
import {
  ArchiveIcon,
  BookOpenIcon,
  ChevronRightIcon,
  CodeXmlIcon,
  CopyIcon,
  DownloadIcon,
  FolderIcon,
  FolderOpenIcon,
  ListChecksIcon,
  PlusIcon,
  SquarePenIcon,
  SquareTerminalIcon,
  Trash2Icon,
} from "lucide-react";
import { useState, type ReactElement } from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";
import type { Session } from "@trizano/proto/node/v1/session";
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
import { getSetting, useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { panes } from "~/state/panes";
import { sessionIdOf, timelineKey, useNode } from "~/state/store";
import { attempt } from "~/state/toast";

import { CleanupDialog } from "./CleanupDialog";
import { SHOWN, sessionKey, type FolderSection } from "./model";
import { SessionTree } from "./SessionTree";
import { TerminalRow } from "./TerminalRow";
import { sidebarView } from "./view";

/** A workspace folder (or synthetic "已移除的工作区" folder) with its terminals and session trees. */
export function WorkspaceFolder({ folder }: { folder: FolderSection }) {
  const { key, nodeId, workspace, title, nodeSuffix, folded, more, terminals, roots, hiddenCount, totalCount, focusedRow, aggregate } = folder;
  const navigate = useNavigate();
  const online = useNode(nodeId)!.node.state === NodeState.ONLINE;
  const open = !folded;

  const openTerminal = async () => {
    const res = await attempt("无法打开终端", () => nodeApi(nodeId).terminals.createTerminal({ workspace: workspace!.name }));
    if (res) void navigate({ to: "/t/$node/$terminal", params: { node: nodeId, terminal: res.terminal!.name.slice("terminals/".length) } });
  };

  const headerButton = (
    <button
      type="button"
      aria-expanded={open}
      onClick={() => sidebarView.toggleFolded(key)}
      title={workspace ? (nodeSuffix ? `${workspace.path} · ${nodeSuffix}` : workspace.path) : undefined}
      className="flex h-8 w-full cursor-pointer items-center gap-2 rounded-lg px-(--sidebar-row-content-inset) text-left outline-none transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
    >
      {/* The folder's mark gives way to the chevron while the header is hovered or focused. */}
      <span className="relative flex size-4 shrink-0 items-center justify-center text-sidebar-muted-foreground">
        <span className="flex transition-opacity group-has-focus-visible/ws-head:opacity-0 group-hover/ws-head:opacity-0">
          {open ? <FolderOpenIcon className="size-3.5" /> : <FolderIcon className="size-3.5" />}
        </span>
        <ChevronRightIcon
          className={cn(
            "absolute size-3.5 opacity-0 transition group-has-focus-visible/ws-head:opacity-100 group-hover/ws-head:opacity-100",
            open && "rotate-90",
          )}
        />
      </span>
      <span
        className={cn(
          "min-w-0 flex-1 truncate text-[13px]",
          online && workspace ? "text-sidebar-foreground/80" : "text-sidebar-muted-foreground",
        )}
      >
        {title}
        {nodeSuffix && <span className="text-sidebar-muted-foreground text-xs"> · {nodeSuffix}</span>}
      </span>
      {aggregate && (
        <AggregateDot
          kind={aggregate}
          className="me-0.5 group-has-focus-visible/ws-head:invisible group-hover/ws-head:invisible pointer-coarse:invisible"
        />
      )}
    </button>
  );

  return (
    <li className={cn("list-none", open && "mb-1.5")}>
      <div className="group/ws-head relative">
        {workspace ? (
          <WorkspaceMenu
            nodeId={nodeId}
            workspace={workspace}
            sessions={roots.map((r) => r.placed.session)}
            onOpenTerminal={() => void openTerminal()}
          >
            {headerButton}
          </WorkspaceMenu>
        ) : (
          headerButton
        )}
        {workspace && (
          <span className="absolute top-1 right-1.5 flex items-center opacity-0 focus-within:opacity-100 group-hover/ws-head:opacity-100 pointer-coarse:opacity-100">
            <Hint label="新会话">
              <Button
                variant="ghost"
                size="icon-xs"
                className="text-sidebar-muted-foreground hover:text-sidebar-foreground"
                render={<Link to="/" search={{ node: nodeId, workspace: workspace.name }} />}
                aria-label={`在 ${workspace.title} 新建会话`}
              >
                <PlusIcon />
              </Button>
            </Hint>
          </span>
        )}
      </div>
      {open ? (
        <ul className="flex flex-col">
          {terminals.map((t) => (
            <TerminalRow key={t.name} nodeId={nodeId} terminal={t} />
          ))}
          {roots.map((node) => (
            <SessionTree key={sessionKey(node.placed.nodeId, node.placed.session.name)} node={node} />
          ))}
          {(hiddenCount > 0 || (more && totalCount > SHOWN)) && (
            <li className="list-none">
              <button
                type="button"
                onClick={() => sidebarView.setMore(key, !more)}
                title={more ? undefined : `还有 ${hiddenCount} 个会话`}
                className="flex h-8 w-full cursor-pointer items-center rounded-lg ps-[34px] text-[13px] text-sidebar-muted-foreground/80 outline-none transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
              >
                {more ? "收起" : "更多"}
              </button>
            </li>
          )}
        </ul>
      ) : (
        focusedRow && (
          <ul className="flex flex-col">
            <SessionTree node={focusedRow} />
          </ul>
        )
      )}
    </li>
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
  const [cleanup, setCleanup] = useState(false);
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
          <ContextMenuItem onClick={() => setCleanup(true)}>
            <ArchiveIcon />
            归档 7 天没动静的会话…
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem variant="destructive" onClick={() => void remove()}>
            <Trash2Icon />
            移除工作区
          </ContextMenuItem>
        </ContextMenuPopup>
      </ContextMenu>
      {cleanup && <CleanupDialog nodeId={nodeId} workspace={workspace} close={() => setCleanup(false)} />}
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

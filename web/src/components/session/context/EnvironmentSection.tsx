import { FolderIcon, GitBranchIcon, SquareTerminalIcon } from "lucide-react";

import { NodeState } from "@molchuan/proto/hub/v1/node";

import { Popover, PopoverTrigger } from "~/components/ui/popover";
import { useGitStatus } from "~/lib/git";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { parentDir } from "~/lib/paths";
import { panes } from "~/state/panes";
import { useNode } from "~/state/store";

import { BranchMenu } from "./BranchMenu";
import { ROW, type ContextScope } from "./ContextPopover";

/** "/home/me/src" → "~/src" on a node whose home is /home/me; the home is unknown while the node is offline. */
function tildify(path: string, home: string | undefined): string {
  if (!home || !`${path}/`.startsWith(`${home}/`)) return path;
  return `~${path.slice(home.length)}`;
}

/** The machine, the folder and the branch the session works in; each opens what shows more of it. */
export function EnvironmentSection({ at }: { at: ContextScope }) {
  const node = useNode(at.nodeId)!;
  const workspace = node.workspaces[at.session.workspace]!;
  const editor = editorOf(useSetting("editor"));
  const canOpen = useCanOpenIn();
  const parent = parentDir(workspace.path);
  const online = node.node.state === NodeState.ONLINE;

  return (
    <>
      <button
        type="button"
        title={canOpen ? `在 ${editor.title} 中打开` : undefined}
        disabled={!canOpen}
        className={cn(ROW, "disabled:hover:bg-transparent")}
        onClick={() => {
          openIn(editor.id, node.node, workspace.path, { directory: true });
          at.close();
        }}
      >
        <SquareTerminalIcon className="size-4 shrink-0 text-subtle" />
        <span className="truncate">{node.node.title}</span>
        <span className={cn("size-1.5 shrink-0 rounded-full", online ? "bg-success" : "bg-muted-foreground/40")} />
      </button>
      <button
        type="button"
        title={workspace.path}
        className={ROW}
        onClick={() => {
          panes.open(at.scope, "files");
          at.close();
        }}
      >
        <FolderIcon className="size-4 shrink-0 text-subtle" />
        <span className="truncate">
          {workspace.title} · {tildify(parent, node.node.info?.homeDir)}
        </span>
      </button>
      <BranchRow at={at} />
    </>
  );
}

function BranchRow({ at }: { at: ContextScope }) {
  const { status, error } = useGitStatus(at.nodeId, at.session.workspace, at.session.worktreePath);
  if (!status?.repository) {
    return (
      <div title={error} className={cn(ROW, "text-muted-foreground hover:bg-transparent")}>
        <GitBranchIcon className="size-4 shrink-0 text-subtle" />
        <span className="truncate">{status ? "不在 git 仓库" : error ? "无法读取分支" : "正在读取分支…"}</span>
      </div>
    );
  }
  return (
    <Popover>
      <PopoverTrigger className={ROW}>
        <GitBranchIcon className="size-4 shrink-0 text-subtle" />
        <span className="truncate">{status.branch || `分离于 ${status.head}`}</span>
        {status.files.length > 0 && (
          <span className="ms-auto shrink-0 text-muted-foreground text-xs tabular-nums">
            +{status.insertions} −{status.deletions}
          </span>
        )}
      </PopoverTrigger>
      <BranchMenu at={at} />
    </Popover>
  );
}

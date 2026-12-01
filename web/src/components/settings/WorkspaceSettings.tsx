import { timestampMs } from "@bufbuild/protobuf/wkt";
import { PencilIcon, Trash2Icon } from "lucide-react";
import { useState } from "react";

import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { ScriptDialog } from "~/components/session/ScriptDialog";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { Hint } from "~/components/ui/hint";
import { Input } from "~/components/ui/input";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { getSetting, useSetting } from "~/lib/settings";
import { isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

import { tildePath, useOnlineNodes } from "./nodes";
import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

export function WorkspaceSettings() {
  const online = useOnlineNodes();
  return (
    <div id="workspaces" className="flex scroll-my-6 flex-col gap-8">
      {online.length === 0 ? <SettingsEmpty>没有在线的机器</SettingsEmpty> : online.map((id) => <NodeWorkspaces key={id} nodeId={id} />)}
    </div>
  );
}

function NodeWorkspaces({ nodeId }: { nodeId: string }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const workspaces = Object.values(data.workspaces).sort((a, b) => timestampMs(a.createTime!) - timestampMs(b.createTime!));
  return (
    <SettingsSection title={data.node.title}>
      {workspaces.length === 0 ? (
        <SettingsEmpty>还没有工作区</SettingsEmpty>
      ) : (
        workspaces.map((ws) => <WorkspaceRow key={ws.name} nodeId={nodeId} workspace={ws} />)
      )}
    </SettingsSection>
  );
}

function WorkspaceRow({ nodeId, workspace }: { nodeId: string; workspace: Workspace }) {
  const node = useAppStore((s) => s.nodes[nodeId]!.node);
  const editor = editorOf(useSetting("editor"));
  const canOpenIn = useCanOpenIn();
  const [renaming, setRenaming] = useState(false);
  const [editingScripts, setEditingScripts] = useState(false);
  const api = nodeApi(nodeId).workspaces;

  const rename = (title: string) => {
    setRenaming(false);
    if (title && title !== workspace.title) void attempt("无法重命名工作区", () => api.updateWorkspace({ name: workspace.name, title }));
  };

  const remove = async () => {
    const yes =
      !getSetting("confirmDelete") ||
      (await confirm({
        title: `删除工作区「${workspace.title}」？`,
        description: "只是不再列出它，目录和其中的文件不会动。还有会话或终端的工作区不能删除。",
        action: "删除",
        destructive: true,
      }));
    if (yes) void attempt("无法删除工作区", () => api.deleteWorkspace({ name: workspace.name }));
  };

  return (
    <SettingsRow
      id={`workspace-${nodeId}-${workspace.name.slice("workspaces/".length)}`}
      title={
        renaming ? (
          // Enter or leaving keeps the name; Esc drops it, and leaves the dialog open.
          <Input
            autoFocus
            defaultValue={workspace.title}
            aria-label="工作区名称"
            className="h-7 w-full sm:w-64"
            onFocus={(e) => e.currentTarget.select()}
            onBlur={(e) => rename(e.currentTarget.value.trim())}
            onKeyDown={(e) => {
              if (isComposing(e.nativeEvent)) return;
              if (e.key === "Enter") e.currentTarget.blur();
              if (e.key !== "Escape") return;
              e.stopPropagation();
              setRenaming(false);
            }}
          />
        ) : (
          <>
            {workspace.title}
            <Hint label="重命名">
              <Button variant="ghost" size="icon-xs" className="size-5 text-muted-foreground sm:size-5" aria-label="重命名" onClick={() => setRenaming(true)}>
                <PencilIcon className="size-3" />
              </Button>
            </Hint>
          </>
        )
      }
      description={<span className="font-mono">{tildePath(workspace.path, node.info?.homeDir)}</span>}
      control={
        <>
          <Button size="xs" variant="outline" onClick={() => setEditingScripts(true)}>
            脚本（{workspace.scripts.length}）
          </Button>
          {canOpenIn && (
            <Button size="xs" variant="outline" onClick={() => openIn(editor.id, node, workspace.path, { directory: true })}>
              <editor.icon className="size-3.5" />
              在 {editor.title} 中打开
            </Button>
          )}
          <Hint label="删除工作区">
            <Button size="icon-xs" variant="ghost" className="text-muted-foreground" aria-label="删除工作区" onClick={() => void remove()}>
              <Trash2Icon />
            </Button>
          </Hint>
          <ScriptDialog nodeId={nodeId} workspace={workspace} open={editingScripts} onOpenChange={setEditingScripts} />
        </>
      }
    />
  );
}

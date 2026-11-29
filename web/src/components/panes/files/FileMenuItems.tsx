import { ClipboardCopyIcon, CopyIcon, DownloadIcon, UploadIcon } from "lucide-react";

import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { absolutePath, download, rawUrl } from "~/components/panes/files/files";
import { copyText } from "~/components/session/SessionActions";
import { MenuItem } from "~/components/ui/menu";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { useSetting } from "~/lib/settings";
import { useNode } from "~/state/store";

/** What can be done with a file or folder from its menus: open it in the editor, copy its path, download or upload. */
export function FileMenuItems(props: {
  nodeId: string;
  workspace: Workspace;
  path: string;
  directory?: boolean;
  line?: number;
  onUpload?: () => void;
}) {
  const { nodeId, workspace, path, directory = false, onUpload } = props;
  const node = useNode(nodeId)!.node;
  const editor = editorOf(useSetting("editor"));
  const canOpenIn = useCanOpenIn();
  const absolute = absolutePath(workspace, path);
  return (
    <>
      {directory && onUpload && (
        <MenuItem onClick={onUpload}>
          <UploadIcon />
          上传文件到此目录
        </MenuItem>
      )}
      {canOpenIn && (
        <MenuItem onClick={() => openIn(editor.id, node, absolute, { line: props.line, directory })}>
          <editor.icon className="size-4" />在 {editor.title} 中打开
        </MenuItem>
      )}
      <MenuItem onClick={() => void copyText(absolute, "已复制路径")}>
        <CopyIcon />
        复制路径
      </MenuItem>
      {path !== "" && (
        <MenuItem onClick={() => void copyText(path, "已复制相对路径")}>
          <ClipboardCopyIcon />
          复制相对路径
        </MenuItem>
      )}
      {!directory && (
        <MenuItem onClick={() => download(rawUrl(nodeId, workspace.name, path, { download: true }))}>
          <DownloadIcon />
          下载
        </MenuItem>
      )}
    </>
  );
}

import { AppWindowIcon, ClipboardCopyIcon, CopyIcon, DownloadIcon, ExternalLinkIcon, FolderOpenIcon, UploadIcon } from "lucide-react";

import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { absolutePath, download, rawUrl } from "~/components/panes/files/files";
import { copyText } from "~/components/session/SessionActions";
import { MenuItem } from "~/components/ui/menu";
import { desktopPlatform, isDesktop } from "~/lib/desktop";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { openLocally } from "~/lib/openLocal";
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
      {!directory && isDesktop() && (
        <>
          <MenuItem onClick={() => openLocally(node, workspace, path, "open")}>
            <ExternalLinkIcon />
            用本机默认程序打开
          </MenuItem>
          <MenuItem onClick={() => openLocally(node, workspace, path, "reveal")}>
            <FolderOpenIcon />
            在本机文件夹中显示
          </MenuItem>
          {desktopPlatform() === "windows" && (
            <MenuItem onClick={() => openLocally(node, workspace, path, "openWith")}>
              <AppWindowIcon />
              打开方式…
            </MenuItem>
          )}
        </>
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

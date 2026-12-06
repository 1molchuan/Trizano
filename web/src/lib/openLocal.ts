import { NodeKind, type Node } from "@trizano/proto/hub/v1/node";
import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { absolutePath, baseName, rawUrl } from "~/components/panes/files/files";
import { desktopOpenCopy, desktopOpenPath, type DesktopOpenAction } from "~/lib/desktop";
import { desktopHubHost, LOOPBACK } from "~/lib/openIn";
import { nodeIdOf } from "~/state/store";
import { attempt, toast } from "~/state/toast";

const ERROR_TITLES: Record<DesktopOpenAction, string> = {
  open: "无法用本机默认程序打开",
  reveal: "无法在本机文件夹中显示",
  openWith: "无法打开“打开方式”对话框",
};

/** Opens or reveals a workspace file on this desktop machine directly when local, or via a temp copy otherwise. */
export function openLocally(node: Node, workspace: Workspace, path: string, action: DesktopOpenAction) {
  void attempt(ERROR_TITLES[action], async () => {
    if (node.kind === NodeKind.LOCAL && !node.wslDistro && LOOPBACK.has(await desktopHubHost())) {
      await desktopOpenPath(absolutePath(workspace, path), action);
      return;
    }
    const res = await fetch(rawUrl(nodeIdOf(node.name), workspace.name, path, { download: true }));
    if (!res.ok) {
      throw new Error((await res.text()).trim() || `下载文件失败（${res.status}）`);
    }
    await desktopOpenCopy(baseName(path), await res.arrayBuffer(), action);
    toast("已在本机打开副本，修改不会同步回节点");
  });
}

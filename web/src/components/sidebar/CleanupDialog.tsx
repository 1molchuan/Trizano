import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useState } from "react";

import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { archiveSessions } from "~/components/session/SessionActions";
import { Button } from "~/components/ui/button";
import { Checkbox } from "~/components/ui/checkbox";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogPopup, DialogTitle } from "~/components/ui/dialog";
import { formatRelativeTime } from "~/lib/format";
import { useAppStore } from "~/state/store";

import { inactiveRoots, keyOf, planArchive } from "./archive";

export function CleanupDialog({ nodeId, workspace, close }: { nodeId: string; workspace: Workspace; close: () => void }) {
  const [now] = useState(Date.now);
  const [rows] = useState(() => inactiveRoots(useAppStore.getState().nodes, nodeId, workspace.name, now));
  const [checked, setChecked] = useState(() => new Set(rows.map(keyOf)));

  function archive() {
    const { nodes } = useAppStore.getState();
    const roots = inactiveRoots(nodes, nodeId, workspace.name, now).filter((p) => checked.has(keyOf(p)));
    close();
    void archiveSessions(planArchive(nodes, roots, "cleanup"));
  }

  return (
    <Dialog open onOpenChange={(open) => { if (!open) close(); }}>
      <DialogPopup>
        <DialogHeader>
          <DialogTitle>归档 7 天没动静的会话</DialogTitle>
          <DialogDescription>
            「{workspace.title}」中勾选的会话会连同子会话一起归档。正在运行或待处理的子会话会保留。
          </DialogDescription>
        </DialogHeader>
        <DialogPanel>
          {!rows.length && <p className="text-muted-foreground text-sm">没有符合条件的会话</p>}
          {rows.map((p) => {
            const key = keyOf(p);
            return (
              <label key={key} className="flex min-h-8 cursor-pointer items-center gap-2 text-sm">
                <Checkbox checked={checked.has(key)} onCheckedChange={(value) => {
                  const next = new Set(checked);
                  if (value) next.add(key);
                  else next.delete(key);
                  setChecked(next);
                }} />
                <span className="min-w-0 flex-1 truncate">{p.session.title || "（未命名）"}</span>
                <span className="text-muted-foreground text-xs">{formatRelativeTime(timestampDate(p.session.updateTime!), new Date(now))}</span>
              </label>
            );
          })}
        </DialogPanel>
        <DialogFooter>
          <Button variant="outline" onClick={close}>取消</Button>
          <Button disabled={!checked.size} onClick={archive}>归档 {checked.size} 个会话</Button>
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  );
}

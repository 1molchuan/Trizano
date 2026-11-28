import { ArrowUpIcon, FolderGit2Icon, FolderIcon } from "lucide-react";
import { useEffect, useState } from "react";

import type { BrowseDirectoryResponse } from "@molchuan/proto/node/v1/workspace";

import { Button } from "~/components/ui/button";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPanel,
  DialogPopup,
  DialogTitle,
} from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { ScrollArea } from "~/components/ui/scroll-area";
import { nodeApi } from "~/rpc/client";
import { attempt } from "~/state/toast";

/** Picks a directory on a node and adds it as a workspace. */
export function WorkspaceDialog({
  nodeId,
  nodeTitle,
  open,
  onOpenChange,
  onCreated,
}: {
  nodeId: string;
  nodeTitle: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated?: (workspaceName: string) => void;
}) {
  const [listing, setListing] = useState<BrowseDirectoryResponse | null>(null);
  const [path, setPath] = useState("");

  const browse = async (target: string) => {
    const res = await attempt("无法打开目录", () => nodeApi(nodeId).workspaces.browseDirectory({ path: target }));
    if (res) {
      setListing(res);
      setPath(res.path);
    }
  };

  // Browsing starts from the home directory each time the dialog opens.
  useEffect(() => {
    if (open) void browse("");
  }, [open, nodeId]);

  const create = async () => {
    const res = await attempt("无法添加工作区", () => nodeApi(nodeId).workspaces.createWorkspace({ path }));
    if (res) {
      onOpenChange(false);
      onCreated?.(res.workspace!.name);
    }
  };

  const directories = listing?.entries.filter((e) => e.directory) ?? [];

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogPopup className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>添加工作区</DialogTitle>
          <DialogDescription>选择 {nodeTitle} 上的一个目录，智能体会在这里工作。</DialogDescription>
        </DialogHeader>
        <DialogPanel className="flex flex-col gap-3">
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              void browse(path);
            }}
          >
            <Input value={path} onChange={(e) => setPath(e.target.value)} className="font-mono text-xs" />
            <Button
              type="button"
              variant="outline"
              size="icon"
              disabled={!listing?.parent}
              onClick={() => listing && void browse(listing.parent)}
              aria-label="上一级"
            >
              <ArrowUpIcon />
            </Button>
          </form>
          <ScrollArea className="h-72 rounded-lg border border-border">
            <ul className="p-1">
              {directories.map((entry) => (
                <li key={entry.name}>
                  <button
                    type="button"
                    className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent"
                    onClick={() => void browse(`${listing!.path.replace(/\/$/, "")}/${entry.name}`)}
                  >
                    {entry.gitRepository ? (
                      <FolderGit2Icon className="size-4 shrink-0 text-primary" />
                    ) : (
                      <FolderIcon className="size-4 shrink-0 text-muted-foreground" />
                    )}
                    <span className="truncate">{entry.name}</span>
                  </button>
                </li>
              ))}
              {listing && directories.length === 0 && (
                <li className="px-2 py-6 text-center text-muted-foreground text-xs">没有子目录</li>
              )}
            </ul>
          </ScrollArea>
        </DialogPanel>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={() => void create()} disabled={!listing}>
            使用这个目录
          </Button>
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  );
}

import { ServerIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";

import { Dialog, DialogDescription, DialogHeader, DialogPanel, DialogPopup, DialogTitle } from "~/components/ui/dialog";
import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { cn } from "~/lib/utils";
import { useAppStore } from "~/state/store";
import { toast } from "~/state/toast";

type Step = { step: "node" } | { step: "dir"; nodeId: string };

/** Two-step workspace creation: picks an online machine first when more than one is online, then opens WorkspaceDialog. */
export function AddWorkspaceDialog({
  open,
  onOpenChange,
  onCreated,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: (nodeId: string, workspaceName: string) => void;
}) {
  const [step, setStep] = useState<Step | null>(null);
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);

  useEffect(() => {
    if (!open) {
      setStep(null);
      return;
    }
    const state = useAppStore.getState();
    const online = state.nodeOrder.filter((id) => state.nodes[id]!.node.state === NodeState.ONLINE);
    if (online.length === 0) {
      toast("没有在线的机器", "请先在机器页面连接至少一台机器。", { tone: "error" });
      onOpenChange(false);
      return;
    }
    setStep(online.length === 1 ? { step: "dir", nodeId: online[0]! } : { step: "node" });
  }, [open]);

  const close = () => {
    setStep(null);
    onOpenChange(false);
  };

  if (step?.step === "node") {
    return (
      <Dialog open onOpenChange={(o) => !o && close()}>
        <DialogPopup className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>选择机器</DialogTitle>
            <DialogDescription>选择要添加工作区的机器。</DialogDescription>
          </DialogHeader>
          <DialogPanel className="flex flex-col gap-1">
            {nodeOrder.map((id) => {
              const n = nodes[id]!.node;
              const online = n.state === NodeState.ONLINE;
              return (
                <button
                  key={id}
                  type="button"
                  disabled={!online}
                  onClick={() => setStep({ step: "dir", nodeId: id })}
                  className={cn(
                    "flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-sm outline-none transition-colors",
                    online ? "cursor-pointer hover:bg-accent focus-visible:bg-accent" : "cursor-not-allowed opacity-45",
                  )}
                >
                  <ServerIcon className="size-4 shrink-0 text-muted-foreground" />
                  <span className="min-w-0 flex-1 truncate">{n.title}</span>
                  {!online && <span className="shrink-0 text-muted-foreground text-xs">离线</span>}
                </button>
              );
            })}
          </DialogPanel>
        </DialogPopup>
      </Dialog>
    );
  }

  if (step?.step === "dir") {
    return (
      <WorkspaceDialog
        nodeId={step.nodeId}
        nodeTitle={nodes[step.nodeId]!.node.title}
        open
        onOpenChange={(o) => !o && close()}
        onCreated={(ws) => onCreated(step.nodeId, ws)}
      />
    );
  }

  return null;
}

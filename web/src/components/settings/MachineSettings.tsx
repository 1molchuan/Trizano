import { PlusIcon } from "lucide-react";
import { useState } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";

import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { Dialog, DialogPopup } from "~/components/ui/dialog";
import { Spinner } from "~/components/ui/spinner";
import { getSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { useAppStore, type NodeData } from "~/state/store";
import { attempt } from "~/state/toast";

import { AddNodeForm } from "./AddNodeForm";
import { SettingsRow, SettingsSection } from "./SettingsSection";

export function MachineSettings() {
  const order = useAppStore((s) => s.nodeOrder);
  const [adding, setAdding] = useState(false);
  return (
    <SettingsSection
      id="machines"
      title="机器"
      action={
        <Button size="xs" variant="outline" onClick={() => setAdding(true)}>
          <PlusIcon />
          添加机器
        </Button>
      }
    >
      {order.map((id) => (
        <MachineRow key={id} nodeId={id} />
      ))}
      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogPopup className="sm:max-w-lg">
          <AddNodeForm onDone={() => setAdding(false)} />
        </DialogPopup>
      </Dialog>
    </SettingsSection>
  );
}

function MachineRow({ nodeId }: { nodeId: string }) {
  const { node } = useAppStore((s) => s.nodes[nodeId]!);

  const remove = async () => {
    const yes =
      !getSetting("confirmDelete") ||
      (await confirm({
        title: `移除「${node.title}」？`,
        description: "机器上的节点程序和会话会保留，之后可以重新添加。",
        action: "移除",
        destructive: true,
      }));
    if (yes) void attempt("无法移除机器", () => hub.nodes.removeNode({ name: node.name }));
  };

  return (
    <SettingsRow
      id={`machine-${nodeId}`}
      title={
        <>
          {node.state === NodeState.CONNECTING ? (
            <Spinner className="size-3" />
          ) : (
            <span className={cn("size-1.5 rounded-full", node.state === NodeState.ONLINE ? "bg-success" : "bg-muted-foreground/40")} />
          )}
          {node.title}
        </>
      }
      description={<MachineState node={node} />}
      control={
        nodeId !== "local" && (
          <Button size="xs" variant="ghost" className="text-destructive-foreground" onClick={() => void remove()}>
            移除
          </Button>
        )
      }
    />
  );
}

function MachineState({ node }: { node: NodeData["node"] }) {
  switch (node.state) {
    case NodeState.ONLINE: {
      const i = node.info!;
      return `${i.os}/${i.arch} · 节点 ${i.version} · ${i.user}@${i.hostname} · ${node.transport}`;
    }
    case NodeState.CONNECTING:
      return `${node.phase}…`;
    default:
      return <span className="text-destructive-foreground">{node.error || "离线"}</span>;
  }
}

import { timestampDate, timestampMs } from "@bufbuild/protobuf/wkt";
import { Trash2Icon } from "lucide-react";
import { useState } from "react";

import type { Session } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { removeSession, setArchived } from "~/components/session/SessionActions";
import { Button } from "~/components/ui/button";
import { Hint } from "~/components/ui/hint";
import { formatClock } from "~/lib/format";
import { useAppStore, type NodeData } from "~/state/store";

import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

interface Archived {
  nodeId: string;
  data: NodeData;
  session: Session;
}

/** Archived sessions of every machine, most recently archived first. */
export function ArchivedSettings() {
  const nodes = useAppStore((s) => s.nodes);
  const archived: Archived[] = Object.entries(nodes)
    .flatMap(([nodeId, data]) => Object.values(data.sessions).filter((s) => s.archiveTime).map((session) => ({ nodeId, data, session })))
    .sort((a, b) => timestampMs(b.session.archiveTime!) - timestampMs(a.session.archiveTime!));
  return (
    <SettingsSection id="archived" title="归档的会话">
      {archived.length === 0 ? (
        <SettingsEmpty>没有归档的会话</SettingsEmpty>
      ) : (
        archived.map((a) => <ArchivedRow key={`${a.nodeId}/${a.session.name}`} {...a} />)
      )}
    </SettingsSection>
  );
}

function ArchivedRow({ nodeId, data, session }: Archived) {
  const [busy, setBusy] = useState(false);
  // Both report their own failure; the row goes away once either succeeds.
  const act = async (action: () => Promise<unknown>) => {
    setBusy(true);
    await action();
    setBusy(false);
  };
  // The workspace may have been removed while its sessions stayed archived.
  const workspace = data.workspaces[session.workspace]?.title ?? "已移除的工作区";
  return (
    <SettingsRow
      id={`archived-${nodeId}-${session.name.slice("sessions/".length)}`}
      title={
        <>
          <AgentIcon agent={session.agent} />
          <span className="truncate">{session.title}</span>
        </>
      }
      description={`${data.node.title} / ${workspace} · 归档于 ${formatClock(timestampDate(session.archiveTime!))}`}
      control={
        <>
          <Button size="xs" variant="outline" disabled={busy} onClick={() => void act(() => setArchived(nodeId, session, false))}>
            取回
          </Button>
          <Hint label="删除会话">
            <Button
              size="icon-xs"
              variant="ghost"
              className="text-muted-foreground"
              aria-label="删除会话"
              disabled={busy}
              onClick={() => void act(() => removeSession(nodeId, session))}
            >
              <Trash2Icon />
            </Button>
          </Hint>
        </>
      }
    />
  );
}

import { Link, useNavigate } from "@tanstack/react-router";
import { XIcon } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { cn } from "~/lib/utils";
import { sessionIdOf, useAppStore } from "~/state/store";

export interface SessionTabRef {
  nodeId: string;
  sessionName: string;
}

const STORAGE_KEY = "molchuan:mobile-session-tabs";
const MAX_TABS = 8;

function readTabs(): SessionTabRef[] {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((t): t is SessionTabRef => typeof t?.nodeId === "string" && typeof t?.sessionName === "string");
  } catch {
    return [];
  }
}

function writeTabs(tabs: SessionTabRef[]) {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(tabs.slice(0, MAX_TABS)));
  } catch {
    // Ignore storage quota errors in private browsing.
  }
}

const keyOf = (t: SessionTabRef) => `${t.nodeId}/${t.sessionName}`;

/**
 * Horizontal frosted-glass session tab strip shown on narrow mobile viewports:
 * includes active session, its parent/children, and recently visited sessions
 * with 44px touch targets and per-tab dismiss buttons.
 */
export function MobileSessionTabs({ nodeId, session }: { nodeId: string; session: Session }) {
  const nodes = useAppStore((s) => s.nodes);
  const navigate = useNavigate();
  const [recent, setRecent] = useState<SessionTabRef[]>(readTabs);
  const [dismissed, setDismissed] = useState<Set<string>>(() => new Set());

  const currentKey = `${nodeId}/${session.name}`;

  useEffect(() => {
    setRecent((prev) => {
      const next = [{ nodeId, sessionName: session.name }, ...prev.filter((t) => keyOf(t) !== currentKey)].slice(0, MAX_TABS);
      writeTabs(next);
      return next;
    });
    setDismissed((prev) => {
      if (!prev.has(currentKey)) return prev;
      const next = new Set(prev);
      next.delete(currentKey);
      return next;
    });
  }, [nodeId, session.name, currentKey]);

  const tabs = useMemo(() => {
    const seen = new Set<string>();
    const list: { ref: SessionTabRef; session: Session; relation?: "parent" | "child" }[] = [];
    const push = (ref: SessionTabRef, relation?: "parent" | "child") => {
      const k = keyOf(ref);
      if (seen.has(k) || (k !== currentKey && dismissed.has(k))) return;
      const s = nodes[ref.nodeId]?.sessions[ref.sessionName];
      if (!s || s.archiveTime !== undefined) return;
      seen.add(k);
      list.push({ ref, session: s, relation });
    };

    // 1. Parent session (if delegated).
    if (session.parent?.session) {
      push({ nodeId: session.parent.nodeId || nodeId, sessionName: session.parent.session }, "parent");
    }
    // 2. Current session.
    push({ nodeId, sessionName: session.name });
    // 3. Direct children across all nodes.
    for (const [nid, n] of Object.entries(nodes)) {
      for (const s of Object.values(n.sessions)) {
        if (s.archiveTime !== undefined) continue;
        if (s.parent?.session === session.name && (s.parent.nodeId || nid) === nodeId) {
          push({ nodeId: nid, sessionName: s.name }, "child");
        }
      }
    }
    // 4. Recently visited sessions.
    for (const r of recent) push(r);
    return list.slice(0, MAX_TABS);
  }, [nodes, nodeId, session, recent, dismissed, currentKey]);

  if (tabs.length < 2) return null;

  const closeTab = (ref: SessionTabRef) => {
    const k = keyOf(ref);
    setRecent((prev) => {
      const next = prev.filter((t) => keyOf(t) !== k);
      writeTabs(next);
      return next;
    });
    setDismissed((prev) => new Set(prev).add(k));
    if (k === currentKey) {
      const fallback = tabs.find((t) => keyOf(t.ref) !== k);
      if (fallback) {
        void navigate({
          to: "/s/$node/$session",
          params: { node: fallback.ref.nodeId, session: sessionIdOf(fallback.ref.sessionName) },
        });
      }
    }
  };

  return (
    <nav
      aria-label="近期与关联会话"
      className="glass-surface hairline-b flex h-11 shrink-0 items-center gap-1.5 overflow-x-auto border-divider border-b px-2.5 sm:hidden [scrollbar-width:none]"
    >
      {tabs.map(({ ref, session: s, relation }) => {
        const k = keyOf(ref);
        const active = k === currentKey;
        const busy = s.state === SessionState.RUNNING;
        return (
          <div
            key={k}
            className={cn(
              "inline-flex h-8 shrink-0 items-center rounded-full border ps-2.5 pe-1 text-xs transition-colors",
              active
                ? "border-primary/25 bg-card font-medium text-foreground shadow-2xs"
                : "border-transparent bg-accent/60 text-muted-foreground",
            )}
          >
            <Link
              to="/s/$node/$session"
              params={{ node: ref.nodeId, session: sessionIdOf(ref.sessionName) }}
              className="inline-flex h-full max-w-36 items-center gap-1.5"
            >
              <AgentIcon agent={s.agent} className="size-3.5 shrink-0" />
              {relation && (
                <span className="shrink-0 text-[10px] text-muted-foreground">
                  {relation === "parent" ? "父" : "子"}
                </span>
              )}
              <span className="truncate">{s.title}</span>
              {(busy || s.attention) && (
                <span className={cn("size-1.5 shrink-0 rounded-full", s.attention ? "bg-warning" : "bg-clay status-pulse")} />
              )}
            </Link>
            <button
              type="button"
              aria-label={`关闭标签 ${s.title}`}
              onClick={() => closeTab(ref)}
              className="ms-0.5 flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <XIcon className="size-3" />
            </button>
          </div>
        );
      })}
    </nav>
  );
}

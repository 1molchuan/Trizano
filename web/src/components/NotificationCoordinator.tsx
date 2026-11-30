// Delivery follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/ThreadNotificationCoordinator.tsx.

import { useNavigate, useParams } from "@tanstack/react-router";
import { useEffect, useRef } from "react";

import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import { desktopNotify, desktopSetBadge, isDesktop } from "~/lib/desktop";
import { deliveryOf, noticeOf, noticeText, playSound, takeInterrupted, unlockSound, type NoticeKind } from "~/lib/notifications";
import { getSetting } from "~/lib/settings";
import { sessionIdOf, timelineKey, useAppStore } from "~/state/store";
import { toast, type ToastTone } from "~/state/toast";

const TONE: Record<NoticeKind, ToastTone> = { input: "warning", completed: "success", failed: "error" };
const TITLE = "1molchuan code";

/**
 * Tells the person when a session on any machine finishes, fails or waits
 * for them: a system notification, a sound or a toast, as the settings say
 * and as the window is shown. Counts the waiting sessions in the page title.
 */
export function NotificationCoordinator() {
  const navigate = useNavigate();
  const params = useParams({ strict: false });
  const viewing = params.node && params.session ? timelineKey(params.node, `sessions/${params.session}`) : undefined;
  const latest = useRef({ navigate, viewing });
  const shown = useRef(new Map<string, Notification>());
  useEffect(() => {
    latest.current = { navigate, viewing };
    if (!viewing) return;
    shown.current.get(viewing)?.close();
    shown.current.delete(viewing);
  });

  useEffect(() => {
    const present = (nodeId: string, session: Session, kind: NoticeKind) => {
      const { nodes, timelines } = useAppStore.getState();
      const data = nodes[nodeId]!;
      const key = timelineKey(nodeId, session.name);
      const title = noticeText(kind, session, timelines[key]?.items);
      const body = kind === "failed" ? session.error : `${data.node.title} / ${data.workspaces[session.workspace]?.title ?? session.workspace}`;
      const open = () =>
        void latest.current.navigate({ to: "/s/$node/$session", params: { node: nodeId, session: sessionIdOf(session.name) } });
      const desktop = isDesktop();
      const to = deliveryOf(kind, {
        visible: document.visibilityState === "visible",
        focused: document.hasFocus(),
        onScreen: latest.current.viewing === key,
        mode: getSetting("notifications"),
        inApp: getSetting("inAppNotifications"),
        permission: desktop ? "granted" : typeof Notification === "undefined" ? "denied" : Notification.permission,
      });
      if (to.sound) playSound(kind);
      if (to.toast) toast(title, body, { tone: TONE[kind], action: { label: "打开", run: open } });
      if (to.system) {
        if (desktop) {
          void desktopNotify(title, body, key);
        } else {
          shown.current.get(key)?.close();
          const n = new Notification(title, { body, tag: key, icon: "/favicon.svg" });
          n.onclick = () => {
            window.focus();
            open();
          };
          shown.current.set(key, n);
        }
      }
    };

    // Only changes the live stream brings count: loading everything again tells nothing new.
    return useAppStore.subscribe((state, prev) => {
      if (state.stream !== "live" || prev.stream !== "live") return;
      for (const [nodeId, data] of Object.entries(state.nodes)) {
        const before = prev.nodes[nodeId];
        if (!before || before.sessions === data.sessions) continue;
        for (const session of Object.values(data.sessions)) {
          const old = before.sessions[session.name];
          if (old === session) continue;
          const kind = noticeOf(old, session);
          const stopped =
            old?.state === SessionState.RUNNING && session.state !== SessionState.RUNNING && takeInterrupted(timelineKey(nodeId, session.name));
          if (kind && !(stopped && kind === "completed")) present(nodeId, session, kind);
        }
      }
    });
  }, []);

  useEffect(() => {
    const stop = () => {
      window.removeEventListener("pointerdown", unlock);
      window.removeEventListener("keydown", unlock);
    };
    const unlock = () => {
      unlockSound();
      stop();
    };
    window.addEventListener("pointerdown", unlock);
    window.addEventListener("keydown", unlock);
    return stop;
  }, []);

  const waiting = useAppStore((s) =>
    Object.values(s.nodes).reduce((n, d) => n + Object.values(d.sessions).filter((x) => x.attention && !x.archiveTime).length, 0),
  );
  const running = useAppStore((s) =>
    Object.values(s.nodes).reduce(
      (n, d) => n + Object.values(d.sessions).filter((x) => x.state === SessionState.RUNNING && !x.archiveTime).length,
      0,
    ),
  );
  useEffect(() => {
    document.title = waiting > 0 ? `(${waiting}) ${TITLE}` : TITLE;
    if (isDesktop()) {
      void desktopSetBadge(waiting, running).catch(() => {});
    }
  }, [waiting, running]);

  return null;
}

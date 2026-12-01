import { useEffect } from "react";
import { create } from "zustand";

import type { Node } from "@molchuan/proto/hub/v1/node";
import type { NodeHealth } from "@molchuan/proto/node/v1/system";

import { nodeApi } from "~/rpc/client";

const POLL_MS = 30_000;

interface HealthEntry {
  health?: NodeHealth;
  updatedAt?: number;
}

const useHealthStore = create<Record<string, HealthEntry>>(() => ({}));

const watchers = new Map<string, { count: number; timer?: ReturnType<typeof setInterval>; loading: boolean }>();

async function pollNode(nodeId: string) {
  const entry = watchers.get(nodeId);
  if (!entry || entry.loading) return;
  const rpc = nodeApi(nodeId).system?.getHealth;
  if (!rpc) return;
  entry.loading = true;
  try {
    const res = await rpc({});
    if (res.health) {
      useHealthStore.setState({ [nodeId]: { health: res.health, updatedAt: Date.now() } });
    }
  } catch {
    // Older nodes without GetHealth simply fall back to NodeInfo.health or omit telemetry.
  } finally {
    entry.loading = false;
  }
}

export function useNodeHealth(nodeId: string, online: boolean, fallback?: NodeHealth): NodeHealth | undefined {
  const polled = useHealthStore((s) => s[nodeId]?.health);

  useEffect(() => {
    if (!online) return;
    let w = watchers.get(nodeId);
    if (!w) {
      w = { count: 0, loading: false };
      watchers.set(nodeId, w);
    }
    w.count++;
    if (w.count === 1) {
      void pollNode(nodeId);
      w.timer = setInterval(() => void pollNode(nodeId), POLL_MS);
    }
    return () => {
      const cur = watchers.get(nodeId);
      if (!cur) return;
      cur.count--;
      if (cur.count <= 0) {
        if (cur.timer) clearInterval(cur.timer);
        watchers.delete(nodeId);
      }
    };
  }, [nodeId, online]);

  return polled ?? fallback;
}

export function percentOf(used: bigint, total: bigint): number {
  if (total <= 0n) return 0;
  return Math.min(100, Math.max(0, Math.round((Number(used) / Number(total)) * 100)));
}

export function formatUptime(seconds: bigint): string {
  const s = Number(seconds);
  if (s <= 0) return "—";
  const days = Math.floor(s / 86400);
  const hours = Math.floor((s % 86400) / 3600);
  const mins = Math.floor((s % 3600) / 60);
  if (days > 0) return `${days}天 ${hours}小时`;
  if (hours > 0) return `${hours}小时 ${mins}分`;
  return `${Math.max(1, mins)}分钟`;
}

/** " · 负载 0.42", or nothing for a Windows machine, which keeps no load average. */
export function loadNote(node: Node, health: NodeHealth): string {
  return node.info?.os === "windows" ? "" : ` · 负载 ${health.load1m.toFixed(2)}`;
}

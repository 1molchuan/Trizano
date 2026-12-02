// Moshi-inspired host telemetry detail panel for the selected machine.

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { AlertCircleIcon, ArrowDownIcon, ArrowUpIcon, CpuIcon, HardDriveIcon, MemoryStickIcon, NetworkIcon, ServerOffIcon } from "lucide-react";

import { NodeState, type Node } from "@molchuan/proto/hub/v1/node";
import type { ProcessUsage } from "@molchuan/proto/node/v1/system";

import { pendingUpdate } from "~/components/NodeUpdate";
import { Spinner } from "~/components/ui/spinner";
import { formatClock } from "~/lib/format";
import {
  exactPercentOf,
  formatBinaryBytes,
  formatBinaryRate,
  formatCompactUptime,
  percentOf,
  useNodeHealthStream,
} from "~/lib/health";
import { cn } from "~/lib/utils";

import { SparkChart, UsageBar, usageToneClass } from "./TelemetryCharts";

export function NodeTelemetryDetail({ nodeId, node }: { nodeId: string; node: Node }) {
  const online = node.state === NodeState.ONLINE;
  const connecting = node.state === NodeState.CONNECTING;
  const { health, detail, history, error, streaming } = useNodeHealthStream(nodeId, online, true);
  const update = pendingUpdate(node);

  if (!online) {
    return (
      <section className="rounded-card border border-border bg-card p-6">
        <div className="flex items-start gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-muted text-muted-foreground">
            {connecting ? <Spinner className="size-4" /> : <ServerOffIcon className="size-5" />}
          </div>
          <div className="min-w-0 flex-1">
            <h2 className="font-semibold text-base text-foreground">{node.title}</h2>
            <p className="mt-0.5 text-muted-foreground text-xs">
              {connecting
                ? `${node.phase || "正在连接"}…`
                : node.error || (node.lastSeenTime ? `离线 · 上次在线于 ${formatClock(timestampDate(node.lastSeenTime))}` : "节点当前离线")}
            </p>
            <p className="mt-2 font-mono text-[11px] text-muted-foreground">
              {[node.transport, node.keyFingerprint].filter(Boolean).join(" · ")}
            </p>
          </div>
        </div>
      </section>
    );
  }

  if (error) {
    return (
      <section className="rounded-card border border-destructive/40 bg-error-surface/60 p-5">
        <div className="flex items-start gap-3">
          <AlertCircleIcon className="mt-0.5 size-4 shrink-0 text-destructive-foreground" />
          <div className="min-w-0 flex-1">
            <h2 className="font-semibold text-foreground text-sm">{node.title} · 无法订阅实时探针</h2>
            <p className="mt-1 break-words font-mono text-destructive-foreground text-xs">{error}</p>
            {update && <p className="mt-1.5 text-warning-foreground text-xs">{update}</p>}
          </div>
        </div>
      </section>
    );
  }

  const info = node.info;
  const current = health ?? info?.health;

  if (!current || current.memTotalBytes === 0n) {
    return (
      <section className="flex items-center justify-center gap-2.5 rounded-card border border-border bg-card py-14 text-muted-foreground text-sm">
        <Spinner className="size-4" />
        <span>正在采集 {node.title} 的系统遥测…</span>
      </section>
    );
  }

  const isWindows = info?.os === "windows";
  const cpuPct = Math.min(100, Math.max(0, current.cpuPercent));
  const memPct = exactPercentOf(current.memUsedBytes, current.memTotalBytes);
  const swapPct = exactPercentOf(current.swapUsedBytes, current.swapTotalBytes);

  const cpuSeries = history.map((h) => Math.min(100, Math.max(0, h.cpuPercent)));
  const memSeries = history.map((h) => exactPercentOf(h.memUsedBytes, h.memTotalBytes));
  const rxSeries = history.map((h) => Math.max(0, h.netRxBytesPerSec));
  const txSeries = history.map((h) => Math.max(0, h.netTxBytesPerSec));
  const netMax = Math.max(1024, ...rxSeries, ...txSeries);

  const subtitleParts = [
    info?.kernel || (info ? `${info.os}/${info.arch}` : ""),
    current.uptimeSeconds > 0n ? `运行 ${formatCompactUptime(current.uptimeSeconds)}` : "",
  ].filter(Boolean);

  const cores = info?.cpuCores || current.cpuCorePercents.length;
  const disks =
    detail && detail.disks.length > 0
      ? detail.disks
      : current.diskTotalBytes > 0n
        ? [
            {
              mount: isWindows ? "主磁盘" : "/",
              usedBytes: current.diskUsedBytes,
              availBytes: current.diskTotalBytes >= current.diskUsedBytes ? current.diskTotalBytes - current.diskUsedBytes : 0n,
              totalBytes: current.diskTotalBytes,
            },
          ]
        : [];

  return (
    <div className="flex flex-col gap-4">
      {/* 1. Overview card */}
      <section className="rounded-card border border-border bg-card p-4 sm:p-5">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h2 className="truncate font-semibold text-base text-foreground">{info?.hostname || node.title}</h2>
              {node.title && info?.hostname && node.title !== info.hostname && (
                <span className="rounded-md bg-muted px-1.5 py-0.5 text-[11px] text-muted-foreground">{node.title}</span>
              )}
              {streaming && (
                <span className="inline-flex items-center gap-1 text-[11px] text-muted-foreground">
                  <span className="size-1.5 rounded-full bg-chart-usage" />
                  实时
                </span>
              )}
            </div>
            {subtitleParts.length > 0 && (
              <p className="mt-0.5 font-mono text-muted-foreground text-xs">{subtitleParts.join(" · ")}</p>
            )}
            {update && <p className="mt-1 text-warning-foreground text-xs">{update}</p>}
          </div>
          {info?.osName && <span className="text-muted-foreground text-xs">{info.osName}</span>}
        </div>

        <div className="mt-4 flex flex-col gap-2.5 font-mono text-xs tabular-nums">
          <OverviewRow
            label="处理器"
            pct={Math.round(cpuPct)}
            right={cores > 0 ? `${cores} 核` : "—"}
          />
          <OverviewRow
            label="内存"
            pct={Math.round(memPct)}
            right={formatBinaryBytes(current.memUsedBytes)}
          />
          {current.swapTotalBytes > 0n && (
            <OverviewRow
              label="交换"
              pct={Math.round(swapPct)}
              right={formatBinaryBytes(current.swapUsedBytes)}
            />
          )}
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-1 border-divider border-t pt-3 font-mono text-xs tabular-nums">
          {!isWindows && (
            <span className="text-muted-foreground">
              负载{" "}
              <span className="text-foreground">
                {current.load1m.toFixed(2)} / {current.load5m.toFixed(2)} / {current.load15m.toFixed(2)}
              </span>
            </span>
          )}
          {current.processCount > 0 && (
            <span className="text-muted-foreground">
              进程 <span className="text-foreground">{current.processCount}</span>
            </span>
          )}
          {info?.user && (
            <span className="ms-auto text-muted-foreground">
              {info.user} · 节点 {info.version}
            </span>
          )}
        </div>
      </section>

      {/* 2 & 3. CPU + Memory */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="flex flex-col rounded-card border border-border bg-card p-4 sm:p-5">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <CpuIcon className="size-3.5 text-chart-usage" />
                <h3 className="font-semibold text-foreground text-sm">处理器</h3>
              </div>
              {info?.cpuModel && (
                <p className="mt-0.5 truncate text-muted-foreground text-xs" title={info.cpuModel}>
                  {info.cpuModel}
                </p>
              )}
            </div>
            <span className="shrink-0 font-mono font-semibold text-foreground text-sm tabular-nums">
              {cpuPct.toFixed(1)}%
            </span>
          </div>

          <div className="mt-4">
            <SparkChart values={cpuSeries} max={100} color="var(--chart-usage)" height={76} ariaLabel="处理器占用折线图" />
          </div>

          {current.cpuCorePercents.length > 0 && (
            <div
              className={cn(
                "mt-3 grid gap-1.5",
                current.cpuCorePercents.length <= 4
                  ? "grid-cols-4"
                  : current.cpuCorePercents.length <= 8
                    ? "grid-cols-4 sm:grid-cols-8"
                    : "grid-cols-6 sm:grid-cols-8",
              )}
            >
              {current.cpuCorePercents.map((pct, i) => {
                const clamped = Math.min(100, Math.max(0, pct));
                return (
                  <div
                    key={i}
                    title={`CPU ${i}: ${clamped.toFixed(1)}%`}
                    className="relative flex h-6 flex-col justify-end overflow-hidden rounded-md border border-border/70 bg-muted/40"
                  >
                    <div
                      style={{ height: `${Math.max(clamped > 0 ? 8 : 0, clamped)}%` }}
                      className={cn("w-full transition-[height] duration-300", usageToneClass(clamped), "opacity-85")}
                    />
                    <span className="pointer-events-none absolute inset-0 flex items-center justify-center font-mono text-[10px] text-foreground/80 tabular-nums">
                      {Math.round(clamped)}
                    </span>
                  </div>
                );
              })}
            </div>
          )}
        </section>

        <section className="flex flex-col rounded-card border border-border bg-card p-4 sm:p-5">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <MemoryStickIcon className="size-3.5 text-chart-usage" />
                <h3 className="font-semibold text-foreground text-sm">内存</h3>
              </div>
              <p className="mt-0.5 font-mono text-muted-foreground text-xs tabular-nums">
                {formatBinaryBytes(current.memUsedBytes)} / {formatBinaryBytes(current.memTotalBytes)}
              </p>
            </div>
            <span className="shrink-0 font-mono font-semibold text-foreground text-sm tabular-nums">
              {memPct.toFixed(1)}%
            </span>
          </div>

          <div className="mt-4">
            <SparkChart values={memSeries} max={100} color="var(--chart-usage)" height={76} fill ariaLabel="内存占用面积图" />
          </div>

          <dl className="mt-3 flex flex-col gap-1.5 border-divider border-t pt-3 font-mono text-xs tabular-nums">
            <DetailKV label="可用" value={formatBinaryBytes(current.memAvailableBytes)} />
            {current.memBuffersBytes > 0n && <DetailKV label="缓冲" value={formatBinaryBytes(current.memBuffersBytes)} />}
            {current.memCachedBytes > 0n && <DetailKV label="缓存" value={formatBinaryBytes(current.memCachedBytes)} />}
            {current.swapTotalBytes > 0n && (
              <DetailKV
                label="交换"
                value={`${formatBinaryBytes(current.swapUsedBytes)} / ${formatBinaryBytes(current.swapTotalBytes)}`}
              />
            )}
          </dl>
        </section>
      </div>

      {/* 4 & 5. Network + Disks */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <section className="flex flex-col rounded-card border border-border bg-card p-4 sm:p-5">
          <div className="flex items-center gap-1.5">
            <NetworkIcon className="size-3.5 text-chart-net-down" />
            <h3 className="font-semibold text-foreground text-sm">网络</h3>
          </div>

          <div className="mt-3 flex flex-col gap-3">
            <div>
              <div className="mb-1 flex items-center justify-between font-mono text-xs tabular-nums">
                <span className="inline-flex items-center gap-1.5 text-muted-foreground">
                  <span className="size-2 rounded-full bg-chart-net-down" />
                  下行
                </span>
                <span className="font-medium text-foreground">{formatBinaryRate(current.netRxBytesPerSec)}</span>
              </div>
              <SparkChart values={rxSeries} max={netMax} color="var(--chart-net-down)" height={52} ariaLabel="网络下行折线图" />
            </div>

            <div>
              <div className="mb-1 flex items-center justify-between font-mono text-xs tabular-nums">
                <span className="inline-flex items-center gap-1.5 text-muted-foreground">
                  <span className="size-2 rounded-full bg-chart-net-up" />
                  上行
                </span>
                <span className="font-medium text-foreground">{formatBinaryRate(current.netTxBytesPerSec)}</span>
              </div>
              <SparkChart values={txSeries} max={netMax} color="var(--chart-net-up)" height={52} ariaLabel="网络上行折线图" />
            </div>
          </div>

          {detail && detail.netInterfaces.length > 0 && (
            <div className="mt-3 flex flex-col gap-1.5 border-divider border-t pt-3 font-mono text-xs tabular-nums">
              {detail.netInterfaces.slice(0, 6).map((nic) => (
                <div key={nic.name} className="flex items-center justify-between gap-2">
                  <span className="truncate text-muted-foreground">{nic.name}</span>
                  <div className="flex shrink-0 items-center gap-3 text-foreground">
                    <span className="inline-flex items-center gap-0.5">
                      <ArrowDownIcon className="size-3 text-chart-net-down" />
                      {formatBinaryRate(nic.rxBytesPerSec)}
                    </span>
                    <span className="inline-flex items-center gap-0.5">
                      <ArrowUpIcon className="size-3 text-chart-net-up" />
                      {formatBinaryRate(nic.txBytesPerSec)}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="flex flex-col rounded-card border border-border bg-card p-4 sm:p-5">
          <div className="flex items-center gap-1.5">
            <HardDriveIcon className="size-3.5 text-chart-usage" />
            <h3 className="font-semibold text-foreground text-sm">磁盘</h3>
          </div>

          {disks.length === 0 ? (
            <p className="py-6 text-center text-muted-foreground text-xs">暂无磁盘信息</p>
          ) : (
            <div className="mt-3 flex flex-col gap-3.5 font-mono text-xs tabular-nums">
              {disks.map((d) => {
                const pct = percentOf(d.usedBytes, d.totalBytes);
                return (
                  <div key={d.mount} className="flex flex-col gap-1.5">
                    <div className="flex items-baseline justify-between gap-2">
                      <span className="min-w-0 truncate font-medium text-foreground" title={d.mount}>
                        {d.mount}
                      </span>
                      <span className="shrink-0 text-muted-foreground">
                        可用 {formatBinaryBytes(d.availBytes)} / {formatBinaryBytes(d.totalBytes)}
                      </span>
                    </div>
                    <div className="flex items-center gap-2.5">
                      <UsageBar pct={pct} className="flex-1" />
                      <span className="w-9 shrink-0 text-right text-foreground">{pct}%</span>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </section>
      </div>

      {/* 6. Top processes */}
      {detail && (detail.topCpu.length > 0 || detail.topMem.length > 0) && (
        <section className="rounded-card border border-border bg-card p-4 sm:p-5">
          <h3 className="font-semibold text-foreground text-sm">占用最高的程序</h3>
          <div className="mt-3 grid grid-cols-1 gap-5 md:grid-cols-2">
            <ProcessList
              title="处理器"
              items={detail.topCpu}
              formatValue={(p) => `${p.cpuPercent.toFixed(1)}%`}
            />
            <ProcessList
              title="内存"
              items={detail.topMem}
              formatValue={(p) => formatBinaryBytes(p.rssBytes)}
            />
          </div>
        </section>
      )}
    </div>
  );
}

function OverviewRow({ label, pct, right }: { label: string; pct: number; right: string }) {
  return (
    <div className="grid grid-cols-[3.5rem_1fr_3rem_5.5rem] items-center gap-2.5">
      <span className="text-muted-foreground">{label}</span>
      <UsageBar pct={pct} />
      <span className="text-right text-foreground">{pct}%</span>
      <span className="truncate text-right text-muted-foreground">{right}</span>
    </div>
  );
}

function DetailKV({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-2">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="text-foreground">{value}</dd>
    </div>
  );
}

function ProcessList({
  title,
  items,
  formatValue,
}: {
  title: string;
  items: ProcessUsage[];
  formatValue: (p: ProcessUsage) => string;
}) {
  return (
    <div className="flex flex-col gap-2">
      <div className="text-muted-foreground text-xs">{title}</div>
      {items.length === 0 ? (
        <p className="text-muted-foreground text-xs">—</p>
      ) : (
        <ul className="flex flex-col gap-1.5 font-mono text-xs tabular-nums">
          {items.map((p) => (
            <li key={p.name} className="flex items-center justify-between gap-2">
              <span className="flex min-w-0 items-center gap-1.5">
                <span className="truncate text-foreground" title={p.name}>
                  {p.name}
                </span>
                {p.count > 1 && <span className="shrink-0 text-[11px] text-muted-foreground">×{p.count}</span>}
              </span>
              <span className="shrink-0 text-foreground">{formatValue(p)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

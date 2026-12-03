import { GlobeIcon, PlusIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { BrowserNavKind, type BrowserTab } from "@molchuan/proto/node/v1/browser";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import { PaneTabs } from "~/components/panes/PaneTabs";
import type { PaneProps } from "~/components/panes/registry";
import { desktopOpenExternal, desktopStopForward, isDesktop } from "~/lib/desktop";
import { nodeApi } from "~/rpc/client";
import { forwardTabsStore, useForwardTabs, type ForwardTab, type ForwardViewportPreset } from "~/state/forwardTabs";
import { panes, useBrowserTab } from "~/state/panes";
import { useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

import { useSpaceHold } from "./AnnotationOverlay";
import { BrowserToolbar, VIEWPORT_PRESETS } from "./BrowserToolbar";
import { ForwardSurface, type ForwardSurfaceHandle } from "./ForwardSurface";
import { openBrowserUrl } from "./open";
import { StreamSurface, type StreamSurfaceHandle } from "./StreamSurface";
import { normalizeBrowserUrl, parseLoopbackPort } from "./url";

const EMPTY_TABS: Record<string, BrowserTab> = {};

function formatTabLabel(title: string, url: string): string {
  if (title) return title;
  if (!url || url === "about:blank") return "新标签页";
  try {
    const u = new URL(url);
    return u.host + (u.pathname !== "/" ? u.pathname : "");
  } catch {
    return url;
  }
}

function activeStreamPresetId(tab: BrowserTab | undefined): ForwardViewportPreset {
  if (!tab || !tab.viewportLocked) return "auto";
  const match = VIEWPORT_PRESETS.find((p) => p.width === tab.width && p.height === tab.height);
  return match?.id ?? "desktop";
}

export function BrowserPane({ scope, nodeId, workspace }: PaneProps) {
  const allStreamTabs = useAppStore((s) => s.nodes[nodeId]?.browserTabs ?? EMPTY_TABS);
  const streamTabs = useMemo(() => Object.values(allStreamTabs), [allStreamTabs]);
  const forwardTabs = useForwardTabs(nodeId);
  const chosen = useBrowserTab(nodeId);

  const activeForward: ForwardTab | undefined = useMemo(() => {
    const hit = forwardTabs.find((t) => t.id === chosen);
    if (hit) return hit;
    if (streamTabs.some((t) => t.name === chosen)) return undefined;
    return forwardTabs.at(-1);
  }, [forwardTabs, streamTabs, chosen]);

  const storeStreamTab = useMemo(() => {
    if (activeForward) return undefined;
    return streamTabs.find((t) => t.name === chosen) ?? streamTabs.at(-1);
  }, [activeForward, streamTabs, chosen]);

  const [liveStreamState, setLiveStreamState] = useState<BrowserTab | undefined>(undefined);
  const streamTab =
    liveStreamState && storeStreamTab && liveStreamState.name === storeStreamTab.name
      ? liveStreamState
      : storeStreamTab;

  const activeTabId = activeForward?.id ?? streamTab?.name ?? null;
  const activeUrl = activeForward?.url ?? streamTab?.url ?? "";
  const presetId: ForwardViewportPreset = activeForward
    ? activeForward.viewportPreset
    : activeStreamPresetId(streamTab);

  const [annotating, setAnnotating] = useState(false);
  const [containerSize, setContainerSize] = useState({ width: 0, height: 0 });
  const [creating, setCreating] = useState(false);
  const spaceHeld = useSpaceHold(annotating);

  const stageRef = useRef<HTMLDivElement>(null);
  const streamRef = useRef<StreamSurfaceHandle>(null);
  const forwardRef = useRef<ForwardSurfaceHandle>(null);

  useEffect(() => {
    const el = stageRef.current;
    if (!el) return;
    const ro = new ResizeObserver((entries) => {
      const rect = entries[0]?.contentRect;
      if (!rect) return;
      setContainerSize({ width: Math.floor(rect.width), height: Math.floor(rect.height) });
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const stageMeasured = containerSize.width > 0 && containerSize.height > 0;

  const createStreamTab = async (rawUrl = "") => {
    if (!stageMeasured) return;
    setCreating(true);
    try {
      const url = rawUrl ? normalizeBrowserUrl(rawUrl) : "about:blank";
      const res = await attempt("无法打开浏览器标签", () =>
        nodeApi(nodeId).browser.createTab({
          workspace: workspace.name,
          url,
          width: containerSize.width,
          height: containerSize.height,
        }),
      );
      if (res?.tab) panes.setBrowserTab(nodeId, res.tab.name);
    } finally {
      setCreating(false);
    }
  };

  const tabItems = useMemo(
    () => [
      ...forwardTabs.map((t) => ({
        id: t.id,
        label: formatTabLabel(t.title, t.url),
        title: t.url || t.title,
        icon: GlobeIcon,
      })),
      ...streamTabs.map((t) => ({
        id: t.name,
        label: formatTabLabel(t.title, t.url),
        title: t.url || t.title,
        icon: GlobeIcon,
      })),
    ],
    [forwardTabs, streamTabs],
  );

  const closeTab = async (id: string) => {
    const fwd = forwardTabs.find((t) => t.id === id);
    if (fwd) {
      await attempt("无法停止端口转发", () => desktopStopForward(fwd.port));
      forwardTabsStore.remove(nodeId, fwd.id);
    } else {
      await attempt("无法关闭浏览器标签", () => nodeApi(nodeId).browser.closeTab({ name: id }));
    }
    if (activeTabId === id) {
      const rest = tabItems.filter((t) => t.id !== id);
      panes.setBrowserTab(nodeId, rest.at(-1)?.id ?? null);
    }
  };

  const submitUrl = async (raw: string) => {
    const url = normalizeBrowserUrl(raw);
    if (isDesktop()) {
      const loopback = parseLoopbackPort(url);
      if (loopback) {
        if (activeForward && activeForward.port === loopback.port) {
          forwardTabsStore.navigate(nodeId, activeForward.id, loopback.url);
          return;
        }
        await openBrowserUrl(scope, nodeId, workspace.name, loopback.url, { navigateExisting: true });
        return;
      }
      if (streamTab) {
        streamRef.current?.nav(BrowserNavKind.GOTO, url);
        return;
      }
      await createStreamTab(url);
      return;
    }
    if (!streamTab) {
      await createStreamTab(url);
      return;
    }
    streamRef.current?.nav(BrowserNavKind.GOTO, url);
  };

  const applyPreset = (id: ForwardViewportPreset) => {
    if (activeForward) {
      forwardTabsStore.setViewportPreset(nodeId, activeForward.id, id);
    } else {
      streamRef.current?.applyPreset(id);
    }
  };

  const hasActiveTab = Boolean(activeForward || streamTab);

  return (
    <PaneFrame
      scope={scope}
      kind="browser"
      tabs={
        tabItems.length > 0 ? (
          <div className="flex min-w-0 flex-1 items-center gap-1">
            <PaneTabs
              tabs={tabItems}
              active={activeTabId}
              label="浏览器标签"
              onSelect={(id) => panes.setBrowserTab(nodeId, id)}
              onClose={(id) => void closeTab(id)}
            />
            <PaneButton
              icon={PlusIcon}
              label="新建标签页"
              disabled={creating || !stageMeasured}
              onClick={() => void createStreamTab()}
            />
          </div>
        ) : undefined
      }
      toolbar={
        <BrowserToolbar
          hasActiveTab={hasActiveTab}
          tabKey={activeTabId}
          url={activeUrl}
          canGoBack={activeForward ? activeForward.canGoBack : Boolean(streamTab?.canGoBack)}
          canGoForward={activeForward ? activeForward.canGoForward : Boolean(streamTab?.canGoForward)}
          loading={Boolean(streamTab?.loading)}
          presetId={presetId}
          annotating={annotating}
          spaceHeld={spaceHeld}
          showOpenExternal={Boolean(activeForward)}
          onBack={() =>
            activeForward ? forwardRef.current?.nav("back") : streamRef.current?.nav(BrowserNavKind.BACK)
          }
          onForward={() =>
            activeForward ? forwardRef.current?.nav("forward") : streamRef.current?.nav(BrowserNavKind.FORWARD)
          }
          onReload={() =>
            activeForward ? forwardRef.current?.nav("reload") : streamRef.current?.nav(BrowserNavKind.RELOAD)
          }
          onSubmitUrl={(raw) => void submitUrl(raw)}
          onSelectPreset={applyPreset}
          onToggleAnnotating={() => setAnnotating((v) => !v)}
          onExitAnnotating={() => setAnnotating(false)}
          onOpenExternal={() => {
            if (!activeForward) return;
            void attempt("无法在系统浏览器中打开", () => desktopOpenExternal(activeForward.url));
          }}
        />
      }
    >
      <div
        ref={stageRef}
        className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-muted/40 select-none"
      >
        {!hasActiveTab ? (
          <PaneEmpty
            icon={GlobeIcon}
            action={
              stageMeasured
                ? { label: creating ? "正在新建…" : "新建标签页", run: () => void createStreamTab() }
                : undefined
            }
          >
            在上方地址栏输入 URL，或从「服务」窗格打开开发服务器
          </PaneEmpty>
        ) : activeForward ? (
          <ForwardSurface
            ref={forwardRef}
            scope={scope}
            nodeId={nodeId}
            tab={activeForward}
            title={formatTabLabel(activeForward.title, activeForward.url)}
            containerSize={containerSize}
            annotating={annotating}
            spaceHeld={spaceHeld}
          />
        ) : (
          <StreamSurface
            ref={streamRef}
            scope={scope}
            nodeId={nodeId}
            tab={streamTab!}
            containerSize={containerSize}
            annotating={annotating}
            spaceHeld={spaceHeld}
            onLiveState={setLiveStreamState}
          />
        )}
      </div>
    </PaneFrame>
  );
}

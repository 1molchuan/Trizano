import {
  ArrowLeftIcon,
  ArrowRightIcon,
  CrosshairIcon,
  GlobeIcon,
  MonitorIcon,
  PlusIcon,
  RotateCwIcon,
  SmartphoneIcon,
  TabletIcon,
  XIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";

import {
  BrowserKeyKind,
  BrowserMouseKind,
  BrowserNavKind,
  type BrowserFrame,
  type BrowserHitResult,
  type BrowserTab,
  type CaptureAnnotationResponse,
} from "@molchuan/proto/node/v1/browser";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import { PaneTabs } from "~/components/panes/PaneTabs";
import type { PaneProps } from "~/components/panes/registry";
import { Button } from "~/components/ui/button";
import { Menu, MenuPopup, MenuRadioGroup, MenuRadioItem, MenuTrigger } from "~/components/ui/menu";
import { Spinner } from "~/components/ui/spinner";
import { useIsMobile } from "~/hooks/useMediaQuery";
import { isMac } from "~/lib/platform";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { panes, useBrowserTab } from "~/state/panes";
import { useAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";
import { useScopeWebAnnotations, webAnnotationsStore } from "~/state/webAnnotations";

import { attachBrowserTab, type BrowserSocket, type BrowserSocketStatus } from "./socket";
import { normalizeBrowserUrl } from "./url";

const EMPTY_TABS: Record<string, BrowserTab> = {};

interface ViewportPreset {
  id: "auto" | "mobile" | "tablet" | "desktop";
  label: string;
  width?: number;
  height?: number;
  dpr?: number;
  mobile?: boolean;
}

const VIEWPORT_PRESETS: ViewportPreset[] = [
  { id: "auto", label: "自动" },
  { id: "mobile", label: "手机 390×844", width: 390, height: 844, dpr: 2, mobile: true },
  { id: "tablet", label: "平板 820×1180", width: 820, height: 1180, dpr: 2, mobile: true },
  { id: "desktop", label: "桌面 1280×800", width: 1280, height: 800, dpr: 1, mobile: false },
];

const SPECIAL_KEYS = new Set([
  "Enter", "Backspace", "Tab", "Escape", "Delete",
  "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight",
  "Home", "End", "PageUp", "PageDown",
  "F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12",
]);

function cdpModifiers(e: { altKey: boolean; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean }): number {
  return (e.altKey ? 1 : 0) | (e.ctrlKey ? 2 : 0) | (e.metaKey ? 4 : 0) | (e.shiftKey ? 8 : 0);
}

function tabLabel(t: BrowserTab): string {
  if (t.title) return t.title;
  if (!t.url || t.url === "about:blank") return "新标签页";
  try {
    const u = new URL(t.url);
    return u.host + (u.pathname !== "/" ? u.pathname : "");
  } catch {
    return t.url;
  }
}

function activePresetId(tab: BrowserTab | undefined): ViewportPreset["id"] {
  if (!tab || !tab.viewportLocked) return "auto";
  const match = VIEWPORT_PRESETS.find((p) => p.width === tab.width && p.height === tab.height);
  return match?.id ?? "desktop";
}

interface PendingCapture {
  tabName: string;
  data: CaptureAnnotationResponse;
}

export function BrowserPane({ scope, nodeId, workspace }: PaneProps) {
  const allTabs = useAppStore((s) => s.nodes[nodeId]?.browserTabs ?? EMPTY_TABS);
  const tabs = useMemo(() => Object.values(allTabs), [allTabs]);
  const chosen = useBrowserTab(nodeId);
  const storeTab = tabs.find((t) => t.name === chosen) ?? tabs.at(-1);
  const isMobile = useIsMobile();

  const [liveState, setLiveState] = useState<BrowserTab | undefined>(undefined);
  const tab = liveState && storeTab && liveState.name === storeTab.name ? liveState : storeTab;
  const tabName = storeTab?.name;

  const [socketStatus, setSocketStatus] = useState<BrowserSocketStatus>({ kind: "connecting" });
  const [address, setAddress] = useState("");
  const [addressFocused, setAddressFocused] = useState(false);
  const [annotating, setAnnotating] = useState(false);
  const [spaceHeld, setSpaceHeld] = useState(false);
  const [hoverHit, setHoverHit] = useState<BrowserHitResult | null>(null);
  const [dragBox, setDragBox] = useState<{ x: number; y: number; width: number; height: number } | null>(null);
  const [capturing, setCapturing] = useState(false);
  const [pendingCapture, setPendingCapture] = useState<PendingCapture | null>(null);
  const [commentText, setCommentText] = useState("");
  const [containerSize, setContainerSize] = useState({ width: 0, height: 0 });
  const [creating, setCreating] = useState(false);

  const stageRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const imeRef = useRef<HTMLTextAreaElement>(null);
  const commentRef = useRef<HTMLTextAreaElement>(null);
  const socketRef = useRef<BrowserSocket | null>(null);
  const tabRef = useRef<BrowserTab | undefined>(tab);
  tabRef.current = tab;

  const lastHitSent = useRef(0);
  const dragOrigin = useRef<{ x: number; y: number } | null>(null);
  const touchState = useRef<{ id: number; startX: number; startY: number; lastX: number; lastY: number; scrolled: boolean } | null>(null);
  const decodingFrame = useRef(false);
  const latestFrame = useRef<BrowserFrame | null>(null);

  const scopeAnnotations = useScopeWebAnnotations(scope);
  const tabAnnotations = useMemo(() => {
    if (!tab) return [];
    return scopeAnnotations
      .map((ann, globalIdx) => ({ ann, number: globalIdx + 1 }))
      .filter(({ ann }) => ann.tabName === tab.name && ann.url === tab.url);
  }, [scopeAnnotations, tab]);

  // Sync address bar with tab URL when not typing.
  useEffect(() => {
    if (!addressFocused) {
      setAddress(tab?.url && tab.url !== "about:blank" ? tab.url : "");
    }
  }, [tab?.url, tab?.name, addressFocused]);

  // Reset transient annotation UI when switching tabs.
  useEffect(() => {
    setHoverHit(null);
    setDragBox(null);
    setPendingCapture(null);
    setCommentText("");
    setLiveState(undefined);
  }, [tabName]);

  // Measure the pane stage container (mounted in both empty and active states).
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

  const drawFrame = useCallback(async (frame: BrowserFrame) => {
    if (decodingFrame.current) {
      latestFrame.current = frame;
      socketRef.current?.frameAck(frame.seq);
      return;
    }
    decodingFrame.current = true;
    try {
      const mime = frame.format === 2 ? "image/png" : "image/jpeg";
      const blob = new Blob([new Uint8Array(frame.data)], { type: mime });
      const bmp = await createImageBitmap(blob);
      const canvas = canvasRef.current;
      if (canvas) {
        if (canvas.width !== bmp.width || canvas.height !== bmp.height) {
          canvas.width = bmp.width;
          canvas.height = bmp.height;
        }
        const ctx = canvas.getContext("2d");
        ctx?.drawImage(bmp, 0, 0);
      }
      bmp.close();
    } finally {
      socketRef.current?.frameAck(frame.seq);
      decodingFrame.current = false;
      const queued = latestFrame.current;
      if (queued) {
        latestFrame.current = null;
        void drawFrame(queued);
      }
    }
  }, []);

  // Attach WebSocket stream to the active tab.
  useEffect(() => {
    if (!tabName) {
      socketRef.current = null;
      return;
    }
    const sock = attachBrowserTab(nodeId, tabName, {
      frame: (frame) => void drawFrame(frame),
      state: (next) => setLiveState(next),
      hit: (hit) => setHoverHit(hit.tag ? hit : null),
      openUrl: (newTabName) => {
        if (newTabName.startsWith("tabs/")) {
          panes.setBrowserTab(nodeId, newTabName);
        }
      },
      notice: (msg) => toast("浏览器提示", msg, { tone: "info", duration: 3500 }),
      status: (st) => setSocketStatus(st),
    });
    socketRef.current = sock;
    return () => {
      sock.close();
      if (socketRef.current === sock) socketRef.current = null;
    };
  }, [nodeId, tabName, drawFrame]);

  // Send auto viewport size when unlocked and container changes.
  useEffect(() => {
    if (!tabName || !tab || tab.viewportLocked) return;
    if (socketStatus.kind !== "attached") return;
    if (containerSize.width <= 0 || containerSize.height <= 0) return;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const timer = setTimeout(() => {
      socketRef.current?.setViewport({
        width: containerSize.width,
        height: containerSize.height,
        dpr,
        locked: false,
        mobile: isMobile,
      });
    }, 120);
    return () => clearTimeout(timer);
  }, [tabName, tab?.viewportLocked, socketStatus.kind, containerSize.width, containerSize.height, isMobile]);

  // Spacebar hold temporarily passes input through to webpage while annotating.
  useEffect(() => {
    if (!annotating) {
      setSpaceHeld(false);
      return;
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.code !== "Space") return;
      const active = document.activeElement;
      if (active?.tagName === "INPUT" || active?.tagName === "TEXTAREA") return;
      e.preventDefault();
      setSpaceHeld(true);
      setHoverHit(null);
    };
    const onKeyUp = (e: KeyboardEvent) => {
      if (e.code === "Space") setSpaceHeld(false);
    };
    const onBlur = () => setSpaceHeld(false);
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("blur", onBlur);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("blur", onBlur);
    };
  }, [annotating]);

  useEffect(() => {
    if (pendingCapture) {
      commentRef.current?.focus();
    }
  }, [pendingCapture]);

  // Compute proportional canvas display size inside container.
  const pageW = tab?.width || 1280;
  const pageH = tab?.height || 800;
  const displayBox = useMemo(() => {
    if (containerSize.width <= 0 || containerSize.height <= 0) {
      return { width: pageW, height: pageH, scale: 1 };
    }
    const scale = Math.min(containerSize.width / pageW, containerSize.height / pageH);
    return {
      width: Math.max(1, Math.floor(pageW * scale)),
      height: Math.max(1, Math.floor(pageH * scale)),
      scale,
    };
  }, [containerSize.width, containerSize.height, pageW, pageH]);

  const toPageCoords = useCallback(
    (clientX: number, clientY: number) => {
      const canvas = canvasRef.current;
      if (!canvas) return { x: 0, y: 0 };
      const r = canvas.getBoundingClientRect();
      const x = Math.max(0, Math.min(pageW, ((clientX - r.left) / Math.max(1, r.width)) * pageW));
      const y = Math.max(0, Math.min(pageH, ((clientY - r.top) / Math.max(1, r.height)) * pageH));
      return { x, y };
    },
    [pageW, pageH],
  );

  // Attach non-passive wheel listener to canvas wrapper for smooth scroll forwarding.
  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const onWheel = (e: WheelEvent) => {
      if (annotating && !spaceHeld) return;
      e.preventDefault();
      const { x, y } = toPageCoords(e.clientX, e.clientY);
      socketRef.current?.mouse({
        kind: BrowserMouseKind.WHEEL,
        x,
        y,
        dx: e.deltaX,
        dy: e.deltaY,
        modifiers: cdpModifiers(e),
      });
    };
    canvas.addEventListener("wheel", onWheel, { passive: false });
    return () => canvas.removeEventListener("wheel", onWheel);
  }, [annotating, spaceHeld, toPageCoords, tabName]);

  const stageMeasured = containerSize.width > 0 && containerSize.height > 0;

  const createTab = async (rawUrl = "") => {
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
      if (res?.tab) {
        panes.setBrowserTab(nodeId, res.tab.name);
      }
    } finally {
      setCreating(false);
    }
  };

  const closeTab = async (name: string) => {
    await attempt("无法关闭浏览器标签", () => nodeApi(nodeId).browser.closeTab({ name }));
    if (chosen === name) {
      const rest = tabs.filter((t) => t.name !== name);
      panes.setBrowserTab(nodeId, rest.at(-1)?.name ?? null);
    }
  };

  const submitAddress = async (e: FormEvent) => {
    e.preventDefault();
    const url = normalizeBrowserUrl(address);
    setAddress(url);
    if (!tab) {
      await createTab(url);
      return;
    }
    socketRef.current?.nav({ kind: BrowserNavKind.GOTO, url });
    (document.activeElement as HTMLElement | null)?.blur();
  };

  const applyPreset = (id: ViewportPreset["id"]) => {
    const preset = VIEWPORT_PRESETS.find((p) => p.id === id);
    if (!preset || !socketRef.current) return;
    if (preset.id === "auto") {
      if (!stageMeasured) return;
      socketRef.current.setViewport({
        width: containerSize.width,
        height: containerSize.height,
        dpr: Math.min(window.devicePixelRatio || 1, 2),
        locked: false,
        mobile: isMobile,
      });
      return;
    }
    socketRef.current.setViewport({
      width: preset.width!,
      height: preset.height!,
      dpr: preset.dpr!,
      locked: true,
      mobile: preset.mobile!,
    });
  };

  const runCapture = async (rect: { x: number; y: number; width: number; height: number }) => {
    if (!tabName || capturing) return;
    setCapturing(true);
    try {
      const res = await attempt("采集页面批注失败", () =>
        nodeApi(nodeId).browser.captureAnnotation({
          tab: tabName,
          rect,
          withScreenshot: true,
        }),
      );
      if (res) {
        setPendingCapture({ tabName, data: res });
        setCommentText("");
      }
    } finally {
      setCapturing(false);
    }
  };

  const submitAnnotation = () => {
    if (!pendingCapture) return;
    const { tabName: capturedTab, data } = pendingCapture;
    const b = data.bounds ?? { x: 0, y: 0, width: 0, height: 0 };
    const shot = data.screenshot;
    webAnnotationsStore.add(scope, {
      tabName: capturedTab,
      url: data.url,
      viewportWidth: data.viewportWidth,
      viewportHeight: data.viewportHeight,
      dpr: data.dpr || 1,
      bounds: { x: b.x, y: b.y, width: b.width, height: b.height },
      ...(data.element
        ? {
            element: {
              tag: data.element.tag,
              text: data.element.text,
              selector: data.element.selector,
              component: data.element.component,
              source: data.element.source,
            },
          }
        : {}),
      ancestorSelector: data.ancestorSelector,
      items: data.items.map((it) => ({
        tag: it.tag,
        text: it.text,
        selector: it.selector,
        component: it.component,
        source: it.source,
      })),
      comment: commentText.trim(),
      ...(shot
        ? {
            attachment: {
              id: shot.id,
              name: shot.name,
              mimeType: shot.mimeType,
              size: Number(shot.size),
            },
          }
        : {}),
      includeScreenshot: Boolean(shot),
    });
    setPendingCapture(null);
    setCommentText("");
  };

  const presetId = activePresetId(tab);
  const presetObj = VIEWPORT_PRESETS.find((p) => p.id === presetId)!;
  const PresetIcon = presetId === "mobile" ? SmartphoneIcon : presetId === "tablet" ? TabletIcon : MonitorIcon;

  const tabItems = tabs.map((t) => ({
    id: t.name,
    label: tabLabel(t),
    title: t.url || t.title,
    icon: GlobeIcon,
  }));

  const showOverlay = annotating && !spaceHeld;

  return (
    <PaneFrame
      scope={scope}
      kind="browser"
      tabs={
        tabs.length > 0 ? (
          <div className="flex min-w-0 flex-1 items-center gap-1">
            <PaneTabs
              tabs={tabItems}
              active={tab?.name ?? null}
              label="浏览器标签"
              onSelect={(name) => panes.setBrowserTab(nodeId, name)}
              onClose={(name) => void closeTab(name)}
            />
            <PaneButton icon={PlusIcon} label="新建标签页" disabled={creating || !stageMeasured} onClick={() => void createTab()} />
          </div>
        ) : undefined
      }
      toolbar={
        <div className="hairline-b flex shrink-0 flex-col border-divider border-b">
          <div className="flex h-10 items-center gap-1 px-2">
            <PaneButton
              icon={ArrowLeftIcon}
              label="后退"
              disabled={!tab?.canGoBack}
              onClick={() => socketRef.current?.nav({ kind: BrowserNavKind.BACK })}
            />
            <PaneButton
              icon={ArrowRightIcon}
              label="前进"
              disabled={!tab?.canGoForward}
              onClick={() => socketRef.current?.nav({ kind: BrowserNavKind.FORWARD })}
            />
            <PaneButton
              icon={RotateCwIcon}
              label="刷新"
              disabled={!tab}
              className={cn(tab?.loading && "[&_svg]:animate-spin")}
              onClick={() => socketRef.current?.nav({ kind: BrowserNavKind.RELOAD })}
            />
            <form onSubmit={(e) => void submitAddress(e)} className="min-w-0 flex-1">
              <input
                value={address}
                onChange={(e) => setAddress(e.target.value)}
                onFocus={(e) => {
                  setAddressFocused(true);
                  e.currentTarget.select();
                }}
                onBlur={() => setAddressFocused(false)}
                placeholder="输入 URL，如 http://127.0.0.1:5173"
                aria-label="浏览器地址栏"
                className="h-7 w-full rounded-lg border border-border bg-card px-2.5 font-mono text-xs text-foreground outline-none transition-colors focus:border-border-strong focus:ring-2 focus:ring-ring/25"
              />
            </form>
            <Menu>
              <MenuTrigger
                disabled={!tab}
                aria-label="切换视口尺寸"
                className="inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 rounded-lg border border-border bg-card px-2 text-xs text-foreground/85 outline-none hover:bg-accent disabled:opacity-50"
              >
                <PresetIcon className="size-3.5" />
                <span className="hidden sm:inline">{presetObj.label}</span>
              </MenuTrigger>
              <MenuPopup align="end" className="w-44">
                <MenuRadioGroup value={presetId} onValueChange={(v) => applyPreset(v as ViewportPreset["id"])}>
                  {VIEWPORT_PRESETS.map((p) => (
                    <MenuRadioItem key={p.id} value={p.id}>
                      {p.label}
                    </MenuRadioItem>
                  ))}
                </MenuRadioGroup>
              </MenuPopup>
            </Menu>
            <Button
              type="button"
              variant={annotating ? "default" : "outline"}
              size="xs"
              disabled={!tab}
              aria-pressed={annotating}
              onClick={() => {
                setAnnotating((v) => !v);
                setHoverHit(null);
                setDragBox(null);
                setPendingCapture(null);
              }}
              className="h-7 shrink-0 gap-1"
            >
              <CrosshairIcon className="size-3.5" />
              <span>批注</span>
            </Button>
          </div>
          {annotating && (
            <div className="flex items-center justify-between gap-2 bg-primary/10 px-3 py-1.5 text-primary text-xs">
              <span>
                {spaceHeld
                  ? "已按住空格键：当前输入将直接操作网页，松开恢复批注"
                  : "点击任意位置即可添加批注，也可拖动选取区域。按住空格键时可暂时操作网页"}
              </span>
              <button
                type="button"
                onClick={() => {
                  setAnnotating(false);
                  setPendingCapture(null);
                }}
                className="shrink-0 cursor-pointer rounded px-1.5 py-0.5 font-medium hover:bg-primary/15"
              >
                退出
              </button>
            </div>
          )}
        </div>
      }
    >
      <div
        ref={stageRef}
        className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-muted/40 select-none"
      >
        {!tab ? (
          <PaneEmpty
            icon={GlobeIcon}
            action={stageMeasured ? { label: creating ? "正在新建…" : "新建标签页", run: () => void createTab() } : undefined}
          >
            在上方地址栏输入 URL，或从「服务」窗格打开开发服务器
          </PaneEmpty>
        ) : (
          <>
          {/* Hidden textarea for IME composition (Chinese/Japanese) and clipboard paste */}
          <textarea
            ref={imeRef}
            aria-label="网页输入"
            autoCapitalize="off"
            autoComplete="off"
            autoCorrect="off"
            spellCheck={false}
            className="pointer-events-none fixed -top-96 -left-96 size-px opacity-0"
            onCompositionEnd={(e) => {
              if (e.data) socketRef.current?.insertText(e.data);
              e.currentTarget.value = "";
            }}
            onInput={(e) => {
              if ((e.nativeEvent as InputEvent).isComposing) return;
              const val = e.currentTarget.value;
              if (val) {
                socketRef.current?.insertText(val);
                e.currentTarget.value = "";
              }
            }}
            onPaste={(e) => {
              e.preventDefault();
              const text = e.clipboardData.getData("text/plain");
              if (text) socketRef.current?.insertText(text);
            }}
            onKeyDown={(e) => {
              if (isComposing(e.nativeEvent) || e.key === "Process") return;
              const mods = cdpModifiers(e);
              // Let native paste event handle Cmd/Ctrl+V.
              if ((isMac ? e.metaKey : e.ctrlKey) && e.key.toLowerCase() === "v") return;
              const isPrintable = e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey;
              if (isPrintable) return;
              if (SPECIAL_KEYS.has(e.key) || e.ctrlKey || e.metaKey || e.altKey) {
                e.preventDefault();
                socketRef.current?.key({
                  kind: BrowserKeyKind.DOWN,
                  key: e.key,
                  code: e.code,
                  keyCode: e.keyCode,
                  modifiers: mods,
                });
              }
            }}
            onKeyUp={(e) => {
              if (isComposing(e.nativeEvent) || e.key === "Process") return;
              const isPrintable = e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey;
              if (isPrintable) return;
              if (SPECIAL_KEYS.has(e.key) || e.ctrlKey || e.metaKey || e.altKey) {
                e.preventDefault();
                socketRef.current?.key({
                  kind: BrowserKeyKind.UP,
                  key: e.key,
                  code: e.code,
                  keyCode: e.keyCode,
                  modifiers: cdpModifiers(e),
                });
              }
            }}
          />

          <div
            className="relative shadow-sm ring-1 ring-border/70"
            style={{ width: displayBox.width, height: displayBox.height }}
          >
            <canvas
              ref={canvasRef}
              className="block size-full touch-none bg-white"
              onContextMenu={(e) => e.preventDefault()}
              onPointerDown={(e) => {
                if (showOverlay) return;
                e.currentTarget.setPointerCapture(e.pointerId);
                const { x, y } = toPageCoords(e.clientX, e.clientY);
                if (e.pointerType === "touch") {
                  touchState.current = {
                    id: e.pointerId,
                    startX: e.clientX,
                    startY: e.clientY,
                    lastX: e.clientX,
                    lastY: e.clientY,
                    scrolled: false,
                  };
                  return;
                }
                imeRef.current?.focus({ preventScroll: true });
                socketRef.current?.mouse({
                  kind: BrowserMouseKind.DOWN,
                  x,
                  y,
                  button: e.button,
                  clicks: e.detail || 1,
                  modifiers: cdpModifiers(e),
                });
              }}
              onPointerMove={(e) => {
                if (showOverlay) return;
                const { x, y } = toPageCoords(e.clientX, e.clientY);
                if (e.pointerType === "touch") {
                  const st = touchState.current;
                  if (!st || st.id !== e.pointerId) return;
                  const dist = Math.hypot(e.clientX - st.startX, e.clientY - st.startY);
                  if (dist > 6) st.scrolled = true;
                  if (st.scrolled) {
                    const dx = (st.lastX - e.clientX) / Math.max(0.1, displayBox.scale);
                    const dy = (st.lastY - e.clientY) / Math.max(0.1, displayBox.scale);
                    st.lastX = e.clientX;
                    st.lastY = e.clientY;
                    socketRef.current?.mouse({ kind: BrowserMouseKind.WHEEL, x, y, dx, dy });
                  }
                  return;
                }
                socketRef.current?.mouse({
                  kind: BrowserMouseKind.MOVE,
                  x,
                  y,
                  modifiers: cdpModifiers(e),
                });
              }}
              onPointerUp={(e) => {
                if (showOverlay) return;
                const { x, y } = toPageCoords(e.clientX, e.clientY);
                if (e.pointerType === "touch") {
                  const st = touchState.current;
                  touchState.current = null;
                  if (st && !st.scrolled) {
                    imeRef.current?.focus({ preventScroll: true });
                    socketRef.current?.mouse({ kind: BrowserMouseKind.DOWN, x, y, button: 0, clicks: 1 });
                    socketRef.current?.mouse({ kind: BrowserMouseKind.UP, x, y, button: 0, clicks: 1 });
                  }
                  return;
                }
                socketRef.current?.mouse({
                  kind: BrowserMouseKind.UP,
                  x,
                  y,
                  button: e.button,
                  clicks: e.detail || 1,
                  modifiers: cdpModifiers(e),
                });
              }}
            />

            {/* Numbered pins for submitted annotations on this tab & URL */}
            {tabAnnotations.map(({ ann, number }) => {
              const left = ann.bounds.x * displayBox.scale;
              const top = ann.bounds.y * displayBox.scale;
              return (
                <div
                  key={ann.id}
                  title={ann.comment || (ann.element ? `<${ann.element.tag}>` : "框选批注")}
                  style={{ left: Math.max(4, left), top: Math.max(4, top) }}
                  className="pointer-events-none absolute z-10 flex size-5 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full bg-primary font-semibold text-[11px] text-primary-foreground shadow ring-2 ring-background tabular-nums"
                >
                  {number}
                </div>
              );
            })}

            {/* Annotation capture overlay */}
            {annotating && (
              <div
                aria-label="网页批注覆盖层"
                className={cn(
                  "absolute inset-0 z-20",
                  spaceHeld ? "pointer-events-none" : "cursor-crosshair",
                )}
                onPointerMove={(e) => {
                  if (spaceHeld) return;
                  const pt = toPageCoords(e.clientX, e.clientY);
                  if (dragOrigin.current) {
                    const ox = dragOrigin.current.x;
                    const oy = dragOrigin.current.y;
                    setDragBox({
                      x: Math.min(ox, pt.x),
                      y: Math.min(oy, pt.y),
                      width: Math.abs(pt.x - ox),
                      height: Math.abs(pt.y - oy),
                    });
                    return;
                  }
                  const now = performance.now();
                  if (now - lastHitSent.current >= 60) {
                    lastHitSent.current = now;
                    socketRef.current?.hitTest(pt.x, pt.y);
                  }
                }}
                onPointerLeave={() => {
                  if (!dragOrigin.current) setHoverHit(null);
                }}
                onPointerDown={(e) => {
                  if (spaceHeld || e.button !== 0) return;
                  e.preventDefault();
                  e.currentTarget.setPointerCapture(e.pointerId);
                  setPendingCapture(null);
                  const pt = toPageCoords(e.clientX, e.clientY);
                  dragOrigin.current = pt;
                  setDragBox(null);
                }}
                onPointerUp={(e) => {
                  if (spaceHeld || !dragOrigin.current) return;
                  const origin = dragOrigin.current;
                  dragOrigin.current = null;
                  const pt = toPageCoords(e.clientX, e.clientY);
                  const dx = Math.abs(pt.x - origin.x);
                  const dy = Math.abs(pt.y - origin.y);
                  setDragBox(null);
                  if (dx > 6 || dy > 6) {
                    void runCapture({
                      x: Math.min(origin.x, pt.x),
                      y: Math.min(origin.y, pt.y),
                      width: dx,
                      height: dy,
                    });
                  } else {
                    void runCapture({ x: pt.x, y: pt.y, width: 0, height: 0 });
                  }
                }}
              >
                {/* Hover highlight box */}
                {!dragBox && hoverHit?.rect && (
                  <div
                    style={{
                      left: hoverHit.rect.x * displayBox.scale,
                      top: hoverHit.rect.y * displayBox.scale,
                      width: hoverHit.rect.width * displayBox.scale,
                      height: hoverHit.rect.height * displayBox.scale,
                    }}
                    className="pointer-events-none absolute rounded-xs border-2 border-primary bg-primary/12"
                  >
                    {hoverHit.label && (
                      <span className="absolute -top-5 left-0 max-w-60 truncate rounded bg-primary px-1.5 py-0.5 font-mono text-[10px] text-primary-foreground shadow">
                        {hoverHit.label}
                      </span>
                    )}
                  </div>
                )}

                {/* Active region drag box */}
                {dragBox && (
                  <div
                    style={{
                      left: dragBox.x * displayBox.scale,
                      top: dragBox.y * displayBox.scale,
                      width: dragBox.width * displayBox.scale,
                      height: dragBox.height * displayBox.scale,
                    }}
                    className="pointer-events-none absolute border-2 border-primary border-dashed bg-primary/15"
                  >
                    <span className="absolute -top-5 left-0 rounded bg-primary px-1.5 py-0.5 font-mono text-[10px] text-primary-foreground tabular-nums shadow">
                      {Math.round(dragBox.width)}×{Math.round(dragBox.height)}
                    </span>
                  </div>
                )}
              </div>
            )}

            {/* Comment popover after element click or region drag */}
            {pendingCapture && (
              <div
                role="dialog"
                aria-label="添加网页批注"
                onPointerDown={(e) => e.stopPropagation()}
                className="absolute right-3 bottom-3 left-3 z-30 mx-auto max-w-sm rounded-xl border border-border bg-popover p-3 text-popover-foreground shadow-panel"
              >
                <div className="mb-2 flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="truncate font-medium text-xs">
                      {pendingCapture.data.element
                        ? `<${pendingCapture.data.element.tag}>${pendingCapture.data.element.text ? ` "${pendingCapture.data.element.text}"` : ""}`
                        : `框选区域 ${Math.round(pendingCapture.data.bounds?.width ?? 0)}×${Math.round(pendingCapture.data.bounds?.height ?? 0)}`}
                    </div>
                    <div className="mt-0.5 truncate font-mono text-[10px] text-muted-foreground">
                      {pendingCapture.data.element
                        ? pendingCapture.data.element.source || pendingCapture.data.element.selector
                        : pendingCapture.data.ancestorSelector &&
                            pendingCapture.data.ancestorSelector !== "body" &&
                            pendingCapture.data.ancestorSelector !== "html"
                          ? pendingCapture.data.ancestorSelector
                          : `${pendingCapture.data.items.length} 个命中元素`}
                    </div>
                  </div>
                  <button
                    type="button"
                    aria-label="取消批注"
                    onClick={() => setPendingCapture(null)}
                    className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
                  >
                    <XIcon className="size-3.5" />
                  </button>
                </div>
                <textarea
                  ref={commentRef}
                  rows={2}
                  value={commentText}
                  onChange={(e) => setCommentText(e.target.value)}
                  onKeyDown={(e) => {
                    if (isComposing(e.nativeEvent)) return;
                    if (e.key === "Escape") {
                      e.preventDefault();
                      setPendingCapture(null);
                      return;
                    }
                    if (e.key === "Enter" && (isMac ? e.metaKey : e.ctrlKey)) {
                      e.preventDefault();
                      submitAnnotation();
                    }
                  }}
                  placeholder={`写下修改意见…（${isMac ? "⌘" : "Ctrl"}+Enter 提交）`}
                  className="w-full resize-none rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs text-foreground outline-none focus:border-border-strong focus:ring-2 focus:ring-ring/25"
                />
                <div className="mt-2 flex items-center justify-end gap-1.5">
                  <Button type="button" variant="ghost" size="xs" onClick={() => setPendingCapture(null)}>
                    取消
                  </Button>
                  <Button type="button" size="xs" onClick={submitAnnotation}>
                    添加批注
                  </Button>
                </div>
              </div>
            )}

            {/* Connection / capture status overlay */}
            {(socketStatus.kind === "connecting" || socketStatus.kind === "reconnecting" || socketStatus.kind === "closed" || capturing) && (
              <div className="pointer-events-none absolute inset-x-0 top-2 z-30 flex justify-center">
                <div className="inline-flex items-center gap-1.5 rounded-full border border-border bg-popover/95 px-2.5 py-1 text-popover-foreground text-xs shadow-sm backdrop-blur-xs">
                  {(socketStatus.kind === "connecting" || socketStatus.kind === "reconnecting" || capturing) && (
                    <Spinner className="size-3" />
                  )}
                  <span>
                    {capturing
                      ? "正在截取批注…"
                      : socketStatus.kind === "connecting"
                        ? "正在连接浏览器…"
                        : socketStatus.kind === "reconnecting"
                          ? "正在重新连接浏览器…"
                          : socketStatus.kind === "closed"
                            ? socketStatus.reason
                            : ""}
                  </span>
                </div>
              </div>
            )}
          </div>
          </>
        )}
      </div>
    </PaneFrame>
  );
}

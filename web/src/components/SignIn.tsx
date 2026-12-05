import {
  CheckIcon,
  ExternalLinkIcon,
  GlobeIcon,
  KeyRoundIcon,
  LaptopIcon,
  Link2Icon,
  RefreshCwIcon,
  ServerIcon,
  Trash2Icon,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ConnectError } from "@connectrpc/connect";
import { PairingState } from "@trizano/proto/hub/v1/auth";

import { Alert, AlertDescription } from "~/components/ui/alert";
import { Button } from "~/components/ui/button";
import { Card, CardDescription, CardFooter, CardHeader, CardPanel, CardTitle } from "~/components/ui/card";
import { confirm } from "~/components/ui/confirm";
import { Input } from "~/components/ui/input";
import { Spinner } from "~/components/ui/spinner";
import { Switch } from "~/components/ui/switch";
import {
  bytesToBase64Url,
  desktopDeviceTitle,
  desktopOpenExternal,
  desktopPublicKeyBytes,
  desktopSignBytes,
  getDesktopState,
  hasCustomTitleBar,
  isDesktop,
  isHubUrl,
  onDesktopDragMouseDown,
  pinDesktopHub,
  removeDesktopHub,
  saveDesktopHub,
  selectDesktopHub,
  setDesktopHubAuth,
  type DesktopHub,
  type DesktopState,
} from "~/lib/desktop";
import { consumeBootstrapToken } from "~/lib/bootstrap";
import { bootAndConnectStandalone, connectDesktopHub, desktopLoginWithDeviceKey } from "~/lib/desktopAuth";
import { assertPasskey, createPasskey, guessDeviceTitle, passkeyBlocker } from "~/lib/passkey";
import { isComposing } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { signedInAt, useAuth } from "~/state/auth";
import { attempt, toast } from "~/state/toast";

type Step =
  | { kind: "choose" }
  | { kind: "naming" }
  | { kind: "pairing"; code: string; proven: boolean }
  | { kind: "ended"; message: string };

/**
 * Browser: Passkey sign-in & pairing.
 * Desktop: Desktop-first dual-mode onboarding & connection screen:
 *   Mode 1 — 本机独立端点（T3code 模式，自带 Hub + Node 并衍生本地 127.0.0.1 Web 端）
 *   Mode 2 — 连接已有 Hub / 同步现有 Web（自定义任意链接 + 当前设备 P-256 密钥配对）
 */
export function SignIn({ connectionError }: { connectionError?: string } = {}) {
  if (isDesktop()) return <DesktopSignIn connectionError={connectionError} />;
  return <BrowserSignIn />;
}

function DesktopSignIn({ connectionError }: { connectionError?: string }) {
  const [state, setState] = useState<DesktopState | null>(null);
  const [tab, setTab] = useState<"standalone" | "remote">(connectionError ? "remote" : "standalone");
  const [step, setStep] = useState<Step>({ kind: "choose" });
  const [busy, setBusy] = useState(false);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [localError, setLocalError] = useState<string | undefined>(connectionError);

  // Mode 1: Standalone local endpoint settings
  const [portText, setPortText] = useState("47910");
  const [listenAll, setListenAll] = useState(false);

  // Mode 2: Remote Hub URL + device identity
  const [urlInput, setUrlInput] = useState("");
  const [hubTitleInput, setHubTitleInput] = useState("");
  const [deviceTitle, setDeviceTitle] = useState(desktopDeviceTitle);

  const pairing = useRef<AbortController | null>(null);
  useEffect(() => () => pairing.current?.abort(), []);
  useEffect(() => setLocalError(connectionError), [connectionError]);

  useEffect(() => {
    void getDesktopState()
      .then((s) => {
        setState(s);
        setPortText(String(s.standalone.port || 47910));
        setListenAll(s.standalone.listenAll);
        setDeviceTitle(s.deviceTitle || desktopDeviceTitle());
        const active = s.hubs.find((h) => h.id === s.activeId) ?? s.hubs[0];
        if (active) {
          setUrlInput(active.url);
          setHubTitleInput(active.title);
        }
        if (s.mode === "remote" || connectionError) {
          setTab("remote");
        } else if (s.mode === "standalone") {
          setTab("standalone");
        }
      })
      .catch((err) => setLocalError(String(err)));
  }, [connectionError]);

  const activeHub = state?.hubs.find((h) => h.id === state.activeId) ?? state?.hubs[0];

  const startStandalone = async () => {
    const parsedPort = Number.parseInt(portText.trim(), 10);
    if (!Number.isFinite(parsedPort) || parsedPort < 1024 || parsedPort > 65535) {
      setLocalError("端口号需为 1024 - 65535 之间的整数");
      return;
    }
    setBusy(true);
    setLocalError(undefined);
    setNotice(null);
    setStatusMsg("正在启动本机独立端点并自动初始化…");
    try {
      const signIn = await bootAndConnectStandalone({
        port: parsedPort,
        listenAll,
        deviceTitle,
      });
      setState(signIn.state);
      signedInAt(signIn.device);
    } catch (err) {
      setLocalError(ConnectError.from(err).rawMessage);
    } finally {
      setBusy(false);
      setStatusMsg(null);
    }
  };

  /**
   * Signs into the hub just saved or picked; one this device has not paired
   * with stays here to pair. The global sign-in state changes only once a hub
   * took the device: clearing its error while `me` is unknown would unmount
   * this screen.
   */
  const enterHub = async (next: DesktopState) => {
    setState(next);
    const selected = next.hubs.find((h) => h.id === next.activeId)!;
    setUrlInput(selected.url);
    setHubTitleInput(selected.title);
    setStep({ kind: "choose" });
    const signIn = await connectDesktopHub(next);
    if (!signIn) {
      setNotice("已连上这个 Hub，但当前设备还没有配对（或配对已被移除），请在下方配对。");
      return;
    }
    setState(signIn.state);
    signedInAt(signIn.device);
  };

  /** Runs one hub step at a time, with its error shown on this screen. */
  const run = async (status: string | null, action: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setLocalError(undefined);
    setNotice(null);
    setStatusMsg(status);
    try {
      await action();
    } catch (err) {
      setLocalError(ConnectError.from(err).rawMessage);
    } finally {
      setBusy(false);
      setStatusMsg(null);
    }
  };

  const connectRemoteUrl = () => {
    const targetUrl = urlInput.trim();
    if (!isHubUrl(targetUrl)) {
      setLocalError("请输入要连接的 Hub / Web 地址，例如 https://code.example.com 或 http://127.0.0.1:47900");
      return;
    }
    return run("正在连接目标 Hub…", async () =>
      enterHub(await saveDesktopHub({ title: hubTitleInput.trim() || targetUrl.replace(/^https?:\/\//, ""), url: targetUrl })),
    );
  };

  const switchSavedHub = (id: string) => run("正在连接目标 Hub…", async () => enterHub(await selectDesktopHub(id)));

  const deleteSavedHub = async (h: DesktopHub) => {
    const yes = await confirm({ title: `删除已保存的「${h.title}」？`, description: h.url, action: "删除", destructive: true });
    if (!yes) return;
    await run(null, async () => {
      const next = await removeDesktopHub(h.id);
      setState(next);
      const selected = next.hubs.find((x) => x.id === next.activeId)!;
      setUrlInput(selected.url);
      setHubTitleInput(selected.title);
    });
  };

  const loginRemote = () =>
    run(null, async () => {
      const signIn = await desktopLoginWithDeviceKey(activeHub!.id, activeHub!.deviceName!);
      setState(signIn.state);
      signedInAt(signIn.device);
    });

  const pairRemote = async () => {
    const cleanUrl = urlInput.trim();
    if (!isHubUrl(cleanUrl)) {
      setLocalError("请先填写要连接的 Hub / Web 地址");
      return;
    }
    if (busy) return;
    pairing.current?.abort();
    const abort = new AbortController();
    pairing.current = abort;
    const { signal } = abort;
    setBusy(true);
    setLocalError(undefined);
    setNotice(null);
    try {
      // Ensure the entered URL is saved & selected before initiating pairing.
      const saved = await saveDesktopHub({
        title: hubTitleInput.trim() || cleanUrl.replace(/^https?:\/\//, ""),
        url: cleanUrl,
      });
      signal.throwIfAborted();
      const targetHub = saved.hubs.find((h) => h.id === saved.activeId)!;
      setState(await pinDesktopHub(targetHub.id));

      const spki = await desktopPublicKeyBytes();
      const nameToSend = deviceTitle.trim() || desktopDeviceTitle();
      const start = await hub.auth.startPairing({ title: nameToSend, credential: { case: "deviceKey", value: spki } }, { signal });
      setStep({ kind: "pairing", code: start.code, proven: false });
      const challenge = start.proofRequest.case === "challenge" ? start.proofRequest.value : new Uint8Array();
      const msg = new TextEncoder().encode(`trizano-pair-v1\n${start.pairing}\n${bytesToBase64Url(challenge)}`);
      const sig = await desktopSignBytes(msg);
      await hub.auth.finishPairing({ pairing: start.pairing, proof: { case: "signature", value: sig } }, { signal });
      setStep({ kind: "pairing", code: start.code, proven: true });
      setBusy(false);

      for (;;) {
        const res = await hub.auth.awaitPairing({ pairing: start.pairing }, { signal });
        if (res.state === PairingState.APPROVED) {
          const signIn = res.signIn!;
          setState(await setDesktopHubAuth(targetHub.id, signIn.token, signIn.device!.name));
          signedInAt(signIn.device!);
          return;
        }
        if (res.state === PairingState.DENIED) return setStep({ kind: "ended", message: "这次配对被拒绝了。" });
        if (res.state === PairingState.EXPIRED) return setStep({ kind: "ended", message: "配对已过期，请重新开始。" });
      }
    } catch (err) {
      // A cancelled pairing was already reset by whoever cancelled it.
      if (signal.aborted) return;
      setBusy(false);
      setLocalError(ConnectError.from(err).rawMessage);
      setStep({ kind: "choose" });
    }
  };

  const cancelPairing = () => {
    pairing.current?.abort();
    setStep({ kind: "choose" });
    setBusy(false);
  };

  return (
    <main className="relative flex min-h-0 flex-1 items-center-safe justify-center overflow-y-auto bg-background p-4">
      {hasCustomTitleBar() && (
        <div
          data-drag-region
          onMouseDown={onDesktopDragMouseDown}
          className="fixed inset-x-0 top-0 h-10"
        />
      )}
      <Card className="w-full max-w-md">
        <CardHeader>
          <div className="mb-2 flex items-center gap-2">
            <img src="/favicon.svg" alt="" className="size-6" />
            <span className="font-semibold text-sm tracking-tight">Trizano</span>
            <span className="ms-auto rounded border border-border bg-muted/60 px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
              DESKTOP
            </span>
          </div>
          <CardTitle>{step.kind === "pairing" ? "等待批准当前设备" : "选择桌面端工作模式"}</CardTitle>
          <CardDescription>
            {step.kind === "pairing"
              ? `正在将「${deviceTitle}」接入 ${activeHub?.url ?? urlInput}`
              : "像 T3code 一样独立建立本机端点并衍生本地 Web，或直接同步你已有的远端 Web / Hub。"}
          </CardDescription>
        </CardHeader>

        <CardPanel className="flex flex-col gap-3.5">
          {/* Dual-mode segmented switcher — ALWAYS visible on desktop */}
          {step.kind !== "pairing" && (
            <div className="grid grid-cols-2 gap-1.5 rounded-xl border border-border bg-muted/40 p-1">
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setTab("standalone");
                  setLocalError(undefined);
                  setStep({ kind: "choose" });
                }}
                className={`flex cursor-pointer flex-col items-start gap-0.5 rounded-lg px-3 py-2 text-left transition-colors ${
                  tab === "standalone"
                    ? "bg-card text-foreground shadow-xs ring-1 ring-border"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <span className="flex items-center gap-1.5 font-medium text-xs">
                  <LaptopIcon className="size-3.5 text-primary" />
                  本机独立端点
                </span>
                <span className="text-[11px] opacity-75">新建本机服务 + 本地 Web</span>
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  setTab("remote");
                  setLocalError(undefined);
                  setStep({ kind: "choose" });
                }}
                className={`flex cursor-pointer flex-col items-start gap-0.5 rounded-lg px-3 py-2 text-left transition-colors ${
                  tab === "remote"
                    ? "bg-card text-foreground shadow-xs ring-1 ring-border"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <span className="flex items-center gap-1.5 font-medium text-xs">
                  <Link2Icon className="size-3.5 text-primary" />
                  连接已有 Hub
                </span>
                <span className="text-[11px] opacity-75">与现有网站 / 服务器同步</span>
              </button>
            </div>
          )}

          {/* MODE 1: Standalone T3code-style desktop-first local endpoint */}
          {tab === "standalone" && step.kind !== "pairing" && (
            <div className="flex flex-col gap-3 rounded-xl border border-border bg-muted/20 p-3">
              <p className="text-muted-foreground text-xs leading-relaxed">
                在本机启动独立的 Trizano 端点（完全隔离，不连接外部网站），自动完成当前设备认证，同时在{" "}
                <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px] text-foreground">
                  http://localhost:{portText || "47910"}
                </code>{" "}
                提供完整 Web 端。
              </p>

              <div className="flex items-center gap-2">
                <label className="flex flex-1 flex-col gap-1 text-xs">
                  <span className="text-muted-foreground">本地 Web / API 端口</span>
                  <Input
                    value={portText}
                    onChange={(e) => setPortText(e.target.value.replace(/[^0-9]/g, ""))}
                    placeholder="47910"
                    className="h-8 font-mono text-xs"
                  />
                </label>
                <div className="flex flex-col items-end gap-1 pt-4">
                  <label className="flex items-center gap-2 text-xs">
                    <span className="text-muted-foreground">局域网访问</span>
                    <Switch checked={listenAll} onCheckedChange={setListenAll} aria-label="允许局域网设备访问本机端点" />
                  </label>
                </div>
              </div>

              {state?.standalone.running && (
                <div className="flex items-center justify-between gap-2 rounded-lg border border-border bg-card px-2.5 py-2 text-xs">
                  <span className="flex min-w-0 items-center gap-1.5">
                    <span className="size-2 shrink-0 rounded-full bg-success" />
                    <span className="truncate font-mono text-[11px]">{state.standalone.webUrl}</span>
                  </span>
                  <Button
                    size="xs"
                    variant="ghost"
                    onClick={() => void desktopOpenExternal(state.standalone.webUrl)}
                  >
                    <ExternalLinkIcon className="size-3" />
                    打开 Web
                  </Button>
                </div>
              )}

              {state && !state.standalone.bundledAvailable && (
                <Alert variant="warning">
                  <AlertDescription>未检测到内嵌的本机服务端二进制，请重新安装完整桌面包或切换到「连接已有 Hub」。</AlertDescription>
                </Alert>
              )}
            </div>
          )}

          {/* MODE 2: Connect & Sync with existing Hub / Web */}
          {tab === "remote" && step.kind !== "pairing" && (
            <div className="flex flex-col gap-3">
              {/* Always-visible Hub URL input */}
              <div className="flex flex-col gap-2 rounded-xl border border-border bg-muted/20 p-3">
                <label className="flex flex-col gap-1 text-xs">
                  <span className="flex items-center gap-1.5 font-medium text-foreground">
                    <GlobeIcon className="size-3.5 text-muted-foreground" />
                    目标 Hub / 网站链接
                  </span>
                  <Input
                    value={urlInput}
                    onChange={(e) => setUrlInput(e.target.value)}
                    placeholder="https://code.example.com 或 http://127.0.0.1:47900"
                    className="h-8 font-mono text-xs"
                    onKeyDown={(e) => {
                      if (e.key === "Enter" && !isComposing(e.nativeEvent)) void connectRemoteUrl();
                    }}
                  />
                </label>
                <div className="flex items-center gap-2">
                  <Input
                    value={hubTitleInput}
                    onChange={(e) => setHubTitleInput(e.target.value)}
                    placeholder="备注名称（可选，如 Mac mini）"
                    className="h-8 flex-1 text-xs"
                  />
                  <Button size="sm" variant="outline" disabled={busy || !isHubUrl(urlInput)} onClick={() => void connectRemoteUrl()}>
                    <CheckIcon className="size-3.5" />
                    连接
                  </Button>
                </div>

                {/* Saved Hub quick switcher */}
                {state && state.hubs.length > 0 && (
                  <div className="mt-1 flex flex-col gap-1 border-border/70 border-t pt-2">
                    <span className="text-[11px] text-muted-foreground">已保存端点</span>
                    {state.hubs.map((h) => {
                      const selected = h.id === activeHub?.id && urlInput.trim().replace(/\/+$/, "") === h.url;
                      return (
                        <div key={h.id} className="flex items-center gap-1">
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => void switchSavedHub(h.id)}
                            className={`flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors ${
                              selected
                                ? "bg-accent font-medium text-foreground"
                                : "text-muted-foreground hover:bg-accent/50 hover:text-foreground"
                            }`}
                          >
                            <span className="min-w-0 flex-1">
                              <span className="block truncate">{h.title}</span>
                              <span className="block truncate font-mono text-[10px] opacity-75">{h.url}</span>
                            </span>
                            {h.deviceName && (
                              <span className="shrink-0 rounded bg-primary/15 px-1.5 py-0.5 text-[10px] text-primary">已配对</span>
                            )}
                          </button>
                          {state.hubs.length > 1 && (
                            <Button
                              size="icon-xs"
                              variant="ghost"
                              aria-label={`删除 ${h.title}`}
                              className="text-muted-foreground hover:text-destructive-foreground"
                              disabled={busy}
                              onClick={() => void deleteSavedHub(h)}
                            >
                              <Trash2Icon className="size-3" />
                            </Button>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              {/* Current Device Identity (shows real computer name, NEVER browser name) */}
              <label className="flex flex-col gap-1 text-xs">
                <span className="flex items-center gap-1.5 text-muted-foreground">
                  <LaptopIcon className="size-3.5" />
                  当前设备标识（审批时会显示此设备名）
                </span>
                <Input
                  value={deviceTitle}
                  onChange={(e) => setDeviceTitle(e.target.value)}
                  placeholder={desktopDeviceTitle()}
                  className="h-8 text-xs"
                />
              </label>
            </div>
          )}

          {step.kind === "pairing" && <PairingCode code={step.code} proven={step.proven} desktop />}
          {step.kind === "ended" && <p className="text-sm">{step.message}</p>}

          {notice && <p className="text-muted-foreground text-xs">{notice}</p>}

          {statusMsg && (
            <p className="flex items-center gap-2 text-muted-foreground text-xs">
              <Spinner className="size-3.5" />
              {statusMsg}
            </p>
          )}

          {localError && (
            <Alert variant="warning">
              <AlertDescription className="flex flex-col gap-2 text-xs">
                <span>{localError}</span>
                {tab === "remote" && (
                  <Button
                    size="xs"
                    variant="outline"
                    className="self-start"
                    disabled={busy}
                    onClick={() => void connectRemoteUrl()}
                  >
                    <RefreshCwIcon className="size-3" />
                    重试连接
                  </Button>
                )}
              </AlertDescription>
            </Alert>
          )}
        </CardPanel>

        <CardFooter className="flex-col items-stretch gap-2">
          {step.kind === "pairing" ? (
            <Button variant="ghost" onClick={cancelPairing}>
              取消配对
            </Button>
          ) : tab === "standalone" ? (
            <Button
              onClick={() => void startStandalone()}
              disabled={busy || (state !== null && !state.standalone.bundledAvailable)}
            >
              {busy ? <Spinner /> : <ServerIcon />}
              {state?.standalone.running ? "进入本机端点" : "启动本机端点并进入"}
            </Button>
          ) : (
            <>
              {activeHub?.deviceName && activeHub.url === urlInput.trim().replace(/\/+$/, "") && (
                <Button onClick={() => void loginRemote()} disabled={busy}>
                  {busy ? <Spinner /> : <KeyRoundIcon />}
                  使用当前设备密钥登录
                </Button>
              )}
              <Button
                variant={activeHub?.deviceName && activeHub.url === urlInput.trim().replace(/\/+$/, "") ? "outline" : "default"}
                onClick={() => void pairRemote()}
                disabled={busy || !isHubUrl(urlInput) || deviceTitle.trim() === ""}
              >
                {busy ? <Spinner /> : <LaptopIcon />}
                将当前设备配对到此 Hub
              </Button>
            </>
          )}
        </CardFooter>
      </Card>
    </main>
  );
}

/** Browser-only Passkey login & pairing flow. */
function BrowserSignIn() {
  const blocker = passkeyBlocker();
  const [bootstrapToken] = useState<string | null>(() => consumeBootstrapToken());
  const [step, setStep] = useState<Step>(() => (bootstrapToken ? { kind: "naming" } : { kind: "choose" }));
  const [title, setTitle] = useState(guessDeviceTitle);
  const [busy, setBusy] = useState(false);
  const pairing = useRef<AbortController | null>(null);
  useEffect(() => () => pairing.current?.abort(), []);

  const login = async () => {
    setBusy(true);
    await attempt("登录失败", async () => {
      const start = await hub.auth.startLogin({ credential: { case: "passkey", value: {} } });
      const assertion = await assertPasskey(start.proofRequest.value as string);
      const { signIn } = await hub.auth.finishLogin({ login: start.login, proof: { case: "passkeyAssertion", value: assertion } });
      useAuth.setState({ me: signIn!.device! });
    });
    setBusy(false);
  };

  const pair = async () => {
    if (busy) return;
    pairing.current?.abort();
    const abort = new AbortController();
    pairing.current = abort;
    const { signal } = abort;
    setBusy(true);
    try {
      const start = await hub.auth.startPairing(
        { title: title.trim(), credential: { case: "passkey", value: {} }, bootstrap: bootstrapToken ?? "" },
        { signal },
      );
      setStep({ kind: "pairing", code: start.code, proven: false });
      const credential = await createPasskey(start.proofRequest.value as string);
      await hub.auth.finishPairing({ pairing: start.pairing, proof: { case: "passkeyCredential", value: credential } }, { signal });
      setStep({ kind: "pairing", code: start.code, proven: true });
      for (;;) {
        const res = await hub.auth.awaitPairing({ pairing: start.pairing }, { signal });
        if (res.state === PairingState.APPROVED) {
          useAuth.setState({ me: res.signIn!.device! });
          return;
        }
        if (res.state === PairingState.DENIED) {
          setStep({ kind: "ended", message: "这次配对被拒绝了。" });
          break;
        }
        if (res.state === PairingState.EXPIRED) {
          setStep({ kind: "ended", message: "配对已过期，请重新开始。" });
          break;
        }
      }
    } catch (err) {
      // A cancelled pairing was already reset by whoever cancelled it.
      if (signal.aborted) return;
      toast("配对失败", ConnectError.from(err).rawMessage);
      setStep({ kind: "naming" });
    }
    setBusy(false);
  };

  const cancel = () => {
    pairing.current?.abort();
    setStep({ kind: "choose" });
    setBusy(false);
  };

  return (
    <main className="flex min-h-0 flex-1 items-center-safe justify-center overflow-y-auto bg-background p-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <div className="mb-2 flex items-center gap-2">
            <img src="/favicon.svg" alt="" className="size-6" />
            <span className="font-semibold text-sm tracking-tight">Trizano</span>
          </div>
          <CardTitle>{step.kind === "pairing" ? "等待批准" : step.kind === "naming" ? "配对这台设备" : "登录"}</CardTitle>
          <CardDescription>
            {step.kind === "pairing"
              ? "让已登录的设备或 hub 的主人核对下面的验证码。"
              : step.kind === "naming"
                ? "这台设备会创建一个只属于这个 hub 的 passkey，主人批准后就能登录。"
                : "用这台设备上的 passkey 登录；第一次使用请先配对。"}
          </CardDescription>
        </CardHeader>
        <CardPanel className="flex flex-col gap-3">
          {blocker && (
            <Alert variant="warning">
              <AlertDescription>{blocker}</AlertDescription>
            </Alert>
          )}
          {bootstrapToken && step.kind !== "ended" && (
            <Alert variant="info">
              <AlertDescription>首台设备：验证通过后自动批准</AlertDescription>
            </Alert>
          )}
          {step.kind === "naming" && (
            <label className="flex flex-col gap-1.5 text-sm">
              <span className="text-muted-foreground text-xs">设备名称，主人审批时会看到</span>
              <Input value={title} onChange={(e) => setTitle(e.target.value)} />
            </label>
          )}
          {step.kind === "pairing" && <PairingCode code={step.code} proven={step.proven} desktop={false} bootstrap={!!bootstrapToken} />}
          {step.kind === "ended" && <p className="text-sm">{step.message}</p>}
        </CardPanel>
        <CardFooter className="flex-col items-stretch gap-2">
          {step.kind === "choose" && (
            <>
              <Button onClick={() => void login()} disabled={busy || !!blocker}>
                {busy ? <Spinner /> : <KeyRoundIcon />}
                用 passkey 登录
              </Button>
              <Button variant="outline" onClick={() => setStep({ kind: "naming" })} disabled={!!blocker}>
                <LaptopIcon />
                配对这台设备
              </Button>
            </>
          )}
          {step.kind === "naming" && (
            <>
              <Button onClick={() => void pair()} disabled={busy || title.trim() === ""}>
                <KeyRoundIcon />
                创建 passkey 并请求批准
              </Button>
              <Button variant="ghost" onClick={cancel}>
                返回
              </Button>
            </>
          )}
          {step.kind === "pairing" && (
            <Button variant="ghost" onClick={cancel}>
              取消
            </Button>
          )}
          {step.kind === "ended" && <Button onClick={() => setStep({ kind: "naming" })}>重新配对</Button>}
        </CardFooter>
      </Card>
    </main>
  );
}

function PairingCode({ code, proven, desktop, bootstrap = false }: { code: string; proven: boolean; desktop: boolean; bootstrap?: boolean }) {
  if (bootstrap && !proven) {
    return (
      <p className="flex items-center justify-center gap-2 py-2 text-muted-foreground text-xs">
        <Spinner className="size-3" />
        请在浏览器弹窗里创建 passkey，验证通过后将自动完成配对…
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-3">
      <p className="text-center font-mono font-semibold text-3xl tracking-[0.35em]" aria-label="验证码">
        {code}
      </p>
      <p className="flex items-center justify-center gap-2 text-muted-foreground text-xs">
        <Spinner className="size-3" />
        {proven ? "等待主人批准…" : desktop ? "正在使用当前桌面设备密钥签名…" : "请在浏览器弹窗里创建 passkey…"}
      </p>
      <div className="rounded-lg border border-border bg-muted/40 p-2.5 text-xs">
        <p className="text-muted-foreground">在已登录的设备上点「批准」，或在 hub 所在的机器上运行：</p>
        <code className="mt-1 block font-mono">trizano-carbon approve {code}</code>
      </div>
    </div>
  );
}

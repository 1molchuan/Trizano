import { CheckIcon, KeyRoundIcon, LaptopIcon, PencilIcon, PlusIcon, RefreshCwIcon, ServerIcon, Trash2Icon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ConnectError } from "@connectrpc/connect";
import { PairingState } from "@molchuan/proto/hub/v1/auth";

import { Alert, AlertDescription } from "~/components/ui/alert";
import { Button } from "~/components/ui/button";
import { Card, CardDescription, CardFooter, CardHeader, CardPanel, CardTitle } from "~/components/ui/card";
import { Input } from "~/components/ui/input";
import { Spinner } from "~/components/ui/spinner";
import {
  bytesToBase64Url,
  desktopPublicKeyBytes,
  desktopSignBytes,
  getDesktopState,
  isDesktop,
  isMacDesktop,
  removeDesktopHub,
  saveDesktopHub,
  selectDesktopHub,
  setDesktopHubAuth,
  type DesktopState,
} from "~/lib/desktop";
import { assertPasskey, createPasskey, guessDeviceTitle, passkeyBlocker } from "~/lib/passkey";
import { hub } from "~/rpc/client";
import { checkSignIn, useAuth } from "~/state/auth";
import { attempt, toast } from "~/state/toast";

type Step =
  | { kind: "choose" }
  | { kind: "naming" }
  | { kind: "pairing"; code: string; proven: boolean }
  | { kind: "ended"; message: string };

/**
 * Signs this client in with its passkey (browser) or P-256 device key (Tauri
 * desktop), or pairs it until the owner approves the 6-digit code.
 */
export function SignIn({ connectionError }: { connectionError?: string } = {}) {
  const desktop = isDesktop();
  const blocker = desktop ? undefined : passkeyBlocker();
  const [step, setStep] = useState<Step>({ kind: "choose" });
  const [title, setTitle] = useState(guessDeviceTitle);
  const [busy, setBusy] = useState(false);
  const [desktopState, setDesktopState] = useState<DesktopState | null>(null);
  const [editingHub, setEditingHub] = useState<"add" | "edit" | null>(null);
  const [hubTitle, setHubTitle] = useState("");
  const [hubUrl, setHubUrl] = useState("");
  const pairing = useRef<AbortController | null>(null);
  useEffect(() => () => pairing.current?.abort(), []);

  useEffect(() => {
    if (!desktop) return;
    void getDesktopState()
      .then((s) => {
        setDesktopState(s);
        if (s.hostname && title === guessDeviceTitle()) {
          setTitle(`${s.hostname} Desktop`);
        }
      })
      .catch((err) => toast("无法读取桌面配置", String(err)));
  }, [desktop]);

  const activeHub = desktopState?.hubs.find((h) => h.id === desktopState.activeId) ?? desktopState?.hubs[0];

  const switchHub = async (id: string) => {
    setBusy(true);
    try {
      const next = await selectDesktopHub(id);
      setDesktopState(next);
      setEditingHub(null);
      setStep({ kind: "choose" });
      useAuth.setState({ me: undefined, error: undefined });
      await checkSignIn();
    } catch (err) {
      toast("切换 Hub 失败", String(err));
    } finally {
      setBusy(false);
    }
  };

  const commitHubForm = async () => {
    const cleanUrl = hubUrl.trim();
    if (!cleanUrl) return;
    setBusy(true);
    try {
      const next = await saveDesktopHub({
        id: editingHub === "edit" ? activeHub?.id : undefined,
        title: hubTitle.trim() || cleanUrl.replace(/^https?:\/\//, ""),
        url: cleanUrl,
      });
      setDesktopState(next);
      setEditingHub(null);
      setStep({ kind: "choose" });
      useAuth.setState({ me: undefined, error: undefined });
      await checkSignIn();
    } catch (err) {
      toast("无法保存 Hub 地址", String(err));
    } finally {
      setBusy(false);
    }
  };

  const deleteActiveHub = async () => {
    if (!activeHub || !desktopState || desktopState.hubs.length <= 1) return;
    setBusy(true);
    try {
      const next = await removeDesktopHub(activeHub.id);
      setDesktopState(next);
      setEditingHub(null);
      useAuth.setState({ me: undefined, error: undefined });
      await checkSignIn();
    } catch (err) {
      toast("无法删除 Hub", String(err));
    } finally {
      setBusy(false);
    }
  };

  const login = async () => {
    setBusy(true);
    await attempt("登录失败", async () => {
      if (desktop) {
        if (!activeHub?.deviceName) {
          throw new Error("当前 Hub 尚未配对本机密钥，请先点击「配对这台桌面设备」");
        }
        const start = await hub.auth.startLogin({ credential: { case: "device", value: activeHub.deviceName } });
        const challenge = start.proofRequest.case === "challenge" ? start.proofRequest.value : new Uint8Array();
        const msg = new TextEncoder().encode(`molchuan-login-v1\n${start.login}\n${bytesToBase64Url(challenge)}`);
        const sig = await desktopSignBytes(msg);
        const { signIn } = await hub.auth.finishLogin({ login: start.login, proof: { case: "signature", value: sig } });
        if (signIn?.token) {
          await setDesktopHubAuth(activeHub.id, signIn.token, signIn.device?.name);
        }
        useAuth.setState({ me: signIn!.device!, error: undefined });
        return;
      }
      const start = await hub.auth.startLogin({ credential: { case: "passkey", value: {} } });
      const assertion = await assertPasskey(start.proofRequest.value as string);
      const { signIn } = await hub.auth.finishLogin({ login: start.login, proof: { case: "passkeyAssertion", value: assertion } });
      useAuth.setState({ me: signIn!.device! });
    });
    setBusy(false);
  };

  const pair = async () => {
    const abort = new AbortController();
    pairing.current = abort;
    try {
      if (desktop) {
        if (!activeHub) throw new Error("请先选择或添加 Hub 地址");
        const spki = await desktopPublicKeyBytes();
        const start = await hub.auth.startPairing({ title: title.trim(), credential: { case: "deviceKey", value: spki } });
        setStep({ kind: "pairing", code: start.code, proven: false });
        const challenge = start.proofRequest.case === "challenge" ? start.proofRequest.value : new Uint8Array();
        const msg = new TextEncoder().encode(`molchuan-pair-v1\n${start.pairing}\n${bytesToBase64Url(challenge)}`);
        const sig = await desktopSignBytes(msg);
        await hub.auth.finishPairing({ pairing: start.pairing, proof: { case: "signature", value: sig } });
        setStep({ kind: "pairing", code: start.code, proven: true });
        for (;;) {
          const res = await hub.auth.awaitPairing({ pairing: start.pairing }, { signal: abort.signal });
          if (res.state === PairingState.APPROVED) {
            if (res.signIn?.token) {
              await setDesktopHubAuth(activeHub.id, res.signIn.token, res.signIn.device?.name);
            }
            useAuth.setState({ me: res.signIn!.device!, error: undefined });
            return;
          }
          if (res.state === PairingState.DENIED) return setStep({ kind: "ended", message: "这次配对被拒绝了。" });
          if (res.state === PairingState.EXPIRED) return setStep({ kind: "ended", message: "配对已过期，请重新开始。" });
        }
      }

      const start = await hub.auth.startPairing({ title: title.trim(), credential: { case: "passkey", value: {} } });
      setStep({ kind: "pairing", code: start.code, proven: false });
      const credential = await createPasskey(start.proofRequest.value as string);
      await hub.auth.finishPairing({ pairing: start.pairing, proof: { case: "passkeyCredential", value: credential } });
      setStep({ kind: "pairing", code: start.code, proven: true });
      for (;;) {
        const res = await hub.auth.awaitPairing({ pairing: start.pairing }, { signal: abort.signal });
        if (res.state === PairingState.APPROVED) {
          useAuth.setState({ me: res.signIn!.device! });
          return;
        }
        if (res.state === PairingState.DENIED) return setStep({ kind: "ended", message: "这次配对被拒绝了。" });
        if (res.state === PairingState.EXPIRED) return setStep({ kind: "ended", message: "配对已过期，请重新开始。" });
      }
    } catch (err) {
      if (abort.signal.aborted) return;
      toast("配对失败", ConnectError.from(err).rawMessage);
      setStep({ kind: "naming" });
    }
  };

  const cancel = () => {
    pairing.current?.abort();
    setStep({ kind: "choose" });
  };

  const canDeviceLogin = desktop && !!activeHub?.deviceName && !connectionError;

  return (
    <main className="relative flex min-h-dvh items-center justify-center bg-background p-4">
      {isMacDesktop() && <div data-tauri-drag-region className="fixed inset-x-0 top-0 h-10" />}
      <Card className="w-full max-w-sm">
        <CardHeader>
          <div className="mb-2 flex items-center gap-2">
            <img src="/favicon.svg" alt="" className="size-6" />
            <span className="font-semibold text-sm tracking-tight">
              1molchuan <span className="text-muted-foreground">code</span>
            </span>
            {desktop && (
              <span className="ms-auto rounded border border-border bg-muted/60 px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                DESKTOP
              </span>
            )}
          </div>
          <CardTitle>{step.kind === "pairing" ? "等待批准" : step.kind === "naming" ? "配对这台设备" : "登录"}</CardTitle>
          <CardDescription>
            {step.kind === "pairing"
              ? "让已登录的设备或 hub 的主人核对下面的验证码。"
              : step.kind === "naming"
                ? desktop
                  ? "桌面端将使用本机 P-256 设备密钥向目标 Hub 申请配对，支持任意域名、IP 或本机地址。"
                  : "这台设备会创建一个只属于这个 hub 的 passkey，主人批准后就能登录。"
                : desktop
                  ? "连接你的 1molchuan Hub；首次连接请先配对本机设备密钥。"
                  : "用这台设备上的 passkey 登录；第一次使用请先配对。"}
          </CardDescription>
        </CardHeader>
        <CardPanel className="flex flex-col gap-3">
          {desktop && desktopState && (
            <div className="flex flex-col gap-2 rounded-lg border border-border bg-muted/30 p-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 font-medium text-xs">
                  <ServerIcon className="size-3.5 text-muted-foreground" />
                  目标 Hub
                </span>
                <div className="flex items-center gap-1">
                  {activeHub && editingHub === null && (
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      aria-label="编辑 Hub"
                      onClick={() => {
                        setHubTitle(activeHub.title);
                        setHubUrl(activeHub.url);
                        setEditingHub("edit");
                      }}
                    >
                      <PencilIcon className="size-3" />
                    </Button>
                  )}
                  {editingHub === null && (
                    <Button
                      size="icon-xs"
                      variant="ghost"
                      aria-label="添加 Hub"
                      onClick={() => {
                        setHubTitle("");
                        setHubUrl("http://");
                        setEditingHub("add");
                      }}
                    >
                      <PlusIcon className="size-3.5" />
                    </Button>
                  )}
                </div>
              </div>

              {editingHub !== null ? (
                <div className="flex flex-col gap-2 pt-1">
                  <Input
                    value={hubTitle}
                    onChange={(e) => setHubTitle(e.target.value)}
                    placeholder="名称（例如 Mac mini Hub）"
                    className="h-8 text-xs"
                  />
                  <Input
                    value={hubUrl}
                    onChange={(e) => setHubUrl(e.target.value)}
                    placeholder="https://code.example.com 或 http://127.0.0.1:47900"
                    className="h-8 font-mono text-xs"
                    onKeyDown={(e) => {
                      if (e.key === "Enter") void commitHubForm();
                    }}
                  />
                  <div className="flex items-center justify-between gap-1.5">
                    {editingHub === "edit" && desktopState.hubs.length > 1 ? (
                      <Button size="xs" variant="ghost" className="text-destructive-foreground" disabled={busy} onClick={() => void deleteActiveHub()}>
                        <Trash2Icon className="size-3" />
                        删除
                      </Button>
                    ) : (
                      <span />
                    )}
                    <div className="flex items-center gap-1.5">
                      <Button size="xs" variant="ghost" disabled={busy} onClick={() => setEditingHub(null)}>
                        取消
                      </Button>
                      <Button size="xs" disabled={busy || hubUrl.trim() === ""} onClick={() => void commitHubForm()}>
                        <CheckIcon className="size-3" />
                        保存并连接
                      </Button>
                    </div>
                  </div>
                </div>
              ) : (
                <div className="flex flex-col gap-1">
                  {desktopState.hubs.map((h) => {
                    const selected = h.id === activeHub?.id;
                    return (
                      <button
                        key={h.id}
                        type="button"
                        disabled={busy}
                        onClick={() => !selected && void switchHub(h.id)}
                        className={`flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors ${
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
                    );
                  })}
                </div>
              )}
            </div>
          )}

          {connectionError && (
            <Alert variant="warning">
              <AlertDescription className="flex flex-col gap-2">
                <span>无法连接 Hub：{connectionError}</span>
                <Button
                  size="xs"
                  variant="outline"
                  className="self-start"
                  disabled={busy}
                  onClick={() => void checkSignIn()}
                >
                  <RefreshCwIcon className="size-3" />
                  重试连接
                </Button>
              </AlertDescription>
            </Alert>
          )}

          {blocker && (
            <Alert variant="warning">
              <AlertDescription>{blocker}</AlertDescription>
            </Alert>
          )}
          {step.kind === "naming" && (
            <label className="flex flex-col gap-1.5 text-sm">
              <span className="text-muted-foreground text-xs">设备名称，主人审批时会看到</span>
              <Input value={title} onChange={(e) => setTitle(e.target.value)} />
            </label>
          )}
          {step.kind === "pairing" && <PairingCode code={step.code} proven={step.proven} desktop={desktop} />}
          {step.kind === "ended" && <p className="text-sm">{step.message}</p>}
        </CardPanel>
        <CardFooter className="flex-col items-stretch gap-2">
          {step.kind === "choose" && (
            <>
              {desktop ? (
                <>
                  {canDeviceLogin && (
                    <Button onClick={() => void login()} disabled={busy}>
                      {busy ? <Spinner /> : <KeyRoundIcon />}
                      用设备密钥登录
                    </Button>
                  )}
                  <Button
                    variant={canDeviceLogin ? "outline" : "default"}
                    onClick={() => setStep({ kind: "naming" })}
                    disabled={busy || !!connectionError}
                  >
                    <LaptopIcon />
                    配对这台桌面设备
                  </Button>
                </>
              ) : (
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
            </>
          )}
          {step.kind === "naming" && (
            <>
              <Button onClick={() => void pair()} disabled={title.trim() === "" || !!connectionError}>
                <KeyRoundIcon />
                {desktop ? "用本机密钥请求批准" : "创建 passkey 并请求批准"}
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

function PairingCode({ code, proven, desktop }: { code: string; proven: boolean; desktop: boolean }) {
  return (
    <div className="flex flex-col gap-3">
      <p className="text-center font-mono font-semibold text-3xl tracking-[0.35em]" aria-label="验证码">
        {code}
      </p>
      <p className="flex items-center justify-center gap-2 text-muted-foreground text-xs">
        <Spinner className="size-3" />
        {proven ? "等待主人批准…" : desktop ? "正在使用本机设备密钥签名…" : "请在浏览器弹窗里创建 passkey…"}
      </p>
      <div className="rounded-lg border border-border bg-muted/40 p-2.5 text-xs">
        <p className="text-muted-foreground">在已登录的设备上点「批准」，或在 hub 所在的机器上运行：</p>
        <code className="mt-1 block font-mono">molchuan approve {code}</code>
      </div>
    </div>
  );
}

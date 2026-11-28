import { KeyRoundIcon, LaptopIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ConnectError } from "@connectrpc/connect";
import { PairingState } from "@molchuan/proto/hub/v1/auth";

import { Alert, AlertDescription } from "~/components/ui/alert";
import { Button } from "~/components/ui/button";
import { Card, CardDescription, CardFooter, CardHeader, CardPanel, CardTitle } from "~/components/ui/card";
import { Input } from "~/components/ui/input";
import { Spinner } from "~/components/ui/spinner";
import { assertPasskey, createPasskey, guessDeviceTitle, passkeyBlocker } from "~/lib/passkey";
import { hub } from "~/rpc/client";
import { useAuth } from "~/state/auth";
import { attempt, toast } from "~/state/toast";

type Step =
  | { kind: "choose" }
  | { kind: "naming" }
  | { kind: "pairing"; code: string; proven: boolean }
  | { kind: "ended"; message: string };

/**
 * Signs this browser in with its passkey, or pairs it: the browser creates
 * a passkey for the hub and waits until the owner approves the code it shows.
 */
export function SignIn() {
  const blocker = passkeyBlocker();
  const [step, setStep] = useState<Step>({ kind: "choose" });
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
    const abort = new AbortController();
    pairing.current = abort;
    try {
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

  return (
    <main className="flex min-h-dvh items-center justify-center bg-background p-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <div className="mb-2 flex items-center gap-2">
            <img src="/favicon.svg" alt="" className="size-6" />
            <span className="font-semibold text-sm tracking-tight">
              1molchuan <span className="text-muted-foreground">code</span>
            </span>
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
          {step.kind === "naming" && (
            <label className="flex flex-col gap-1.5 text-sm">
              <span className="text-muted-foreground text-xs">设备名称，主人审批时会看到</span>
              <Input value={title} onChange={(e) => setTitle(e.target.value)} />
            </label>
          )}
          {step.kind === "pairing" && <PairingCode code={step.code} proven={step.proven} />}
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
              <Button onClick={() => void pair()} disabled={title.trim() === ""}>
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

function PairingCode({ code, proven }: { code: string; proven: boolean }) {
  return (
    <div className="flex flex-col gap-3">
      <p className="text-center font-mono font-semibold text-3xl tracking-[0.35em]" aria-label="验证码">
        {code}
      </p>
      <p className="flex items-center justify-center gap-2 text-muted-foreground text-xs">
        <Spinner className="size-3" />
        {proven ? "等待主人批准…" : "请在浏览器弹窗里创建 passkey…"}
      </p>
      <div className="rounded-lg border border-border bg-muted/40 p-2.5 text-xs">
        <p className="text-muted-foreground">在已登录的设备上点「批准」，或在 hub 所在的机器上运行：</p>
        <code className="mt-1 block font-mono">molchuan approve {code}</code>
      </div>
    </div>
  );
}

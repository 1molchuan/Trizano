import { Code, ConnectError } from "@connectrpc/connect";
import { PairingState, type Device } from "@molchuan/proto/hub/v1/auth";

import {
  autoApproveStandalonePairing,
  bytesToBase64Url,
  desktopDeviceTitle,
  desktopPublicKeyBytes,
  desktopSignBytes,
  setDesktopHubAuth,
  startDesktopStandalone,
  type DesktopState,
} from "~/lib/desktop";
import { hub } from "~/rpc/client";

/** Signs into the currently proxied Hub using this desktop's P-256 DeviceKey. */
export async function desktopLoginWithDeviceKey(hubId: string, deviceName: string): Promise<Device> {
  const start = await hub.auth.startLogin({ credential: { case: "device", value: deviceName } });
  const challenge = start.proofRequest.case === "challenge" ? start.proofRequest.value : new Uint8Array();
  const msg = new TextEncoder().encode(`molchuan-login-v1\n${start.login}\n${bytesToBase64Url(challenge)}`);
  const sig = await desktopSignBytes(msg);
  const { signIn } = await hub.auth.finishLogin({ login: start.login, proof: { case: "signature", value: sig } });
  if (signIn?.token) {
    await setDesktopHubAuth(hubId, signIn.token, signIn.device?.name);
  }
  return signIn!.device!;
}

/**
 * Starts the desktop-owned standalone local Hub (`127.0.0.1:<port>`) and
 * automatically authenticates (reusing saved token/DeviceKey, or running
 * one-time local admin-socket auto-approval on first setup).
 */
export async function bootAndConnectStandalone(opts?: {
  port?: number;
  listenAll?: boolean;
  deviceTitle?: string;
}): Promise<{ state: DesktopState; device: Device }> {
  const state = await startDesktopStandalone({ port: opts?.port, listenAll: opts?.listenAll });

  // 1. Existing persisted Bearer token may already be valid.
  try {
    const { device } = await hub.auth.me({});
    if (device) return { state, device };
  } catch (err) {
    if (ConnectError.from(err).code !== Code.Unauthenticated) throw err;
  }

  // 2. If already paired with this standalone Hub, re-sign in silently via DeviceKey.
  if (state.standalone.deviceName) {
    try {
      const device = await desktopLoginWithDeviceKey("standalone", state.standalone.deviceName);
      return { state, device };
    } catch {
      // Device record may have been reset; fall through to fresh local auto-pairing.
    }
  }

  // 3. First-time setup: pair with our P-256 DeviceKey and auto-approve via local admin socket.
  const spki = await desktopPublicKeyBytes();
  const title = (opts?.deviceTitle ?? state.deviceTitle ?? desktopDeviceTitle()).trim() || "本机桌面端";
  const start = await hub.auth.startPairing({ title, credential: { case: "deviceKey", value: spki } });
  const challenge = start.proofRequest.case === "challenge" ? start.proofRequest.value : new Uint8Array();
  const msg = new TextEncoder().encode(`molchuan-pair-v1\n${start.pairing}\n${bytesToBase64Url(challenge)}`);
  const sig = await desktopSignBytes(msg);
  await hub.auth.finishPairing({ pairing: start.pairing, proof: { case: "signature", value: sig } });
  await autoApproveStandalonePairing(start.code);

  const res = await hub.auth.awaitPairing({ pairing: start.pairing });
  if (res.state !== PairingState.APPROVED || !res.signIn?.device) {
    throw new Error("本机端点自动初始化未完成，请重试");
  }
  if (res.signIn.token) {
    await setDesktopHubAuth("standalone", res.signIn.token, res.signIn.device.name);
  }
  return { state, device: res.signIn.device };
}

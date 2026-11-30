// Native Tauri v2 desktop bridge. Zero extra npm runtime dependencies so the
// browser bundle stays lean; all native calls invoke whitelisted Rust commands
// exposed via Tauri's IPC bridge when running inside 1molchuan Desktop.

export type DesktopPlatform = "macos" | "windows" | "linux";

export interface DesktopInfo {
  platform: DesktopPlatform;
  version: string;
  hostname?: string;
}

export interface DesktopHub {
  id: string;
  title: string;
  url: string;
  deviceName?: string;
  hasToken: boolean;
}

export interface DesktopState {
  activeId: string;
  hubs: DesktopHub[];
  devicePublicKeyB64: string;
  hostname: string;
}

interface TauriInternals {
  invoke<T>(cmd: string, args?: Record<string, unknown>): Promise<T>;
}

declare global {
  interface Window {
    __MOLCHUAN_DESKTOP_INFO__?: DesktopInfo;
    __TAURI_INTERNALS__?: TauriInternals;
  }
}

export function isDesktop(): boolean {
  return typeof window !== "undefined" && (window.__MOLCHUAN_DESKTOP_INFO__ !== undefined || window.__TAURI_INTERNALS__ !== undefined);
}

export function desktopPlatform(): DesktopPlatform | null {
  if (typeof window === "undefined") return null;
  if (window.__MOLCHUAN_DESKTOP_INFO__?.platform) return window.__MOLCHUAN_DESKTOP_INFO__.platform;
  if (window.__TAURI_INTERNALS__ === undefined) return null;
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes("mac")) return "macos";
  if (ua.includes("win")) return "windows";
  return "linux";
}

export function isMacDesktop(): boolean {
  return desktopPlatform() === "macos";
}

export function desktopVersion(): string | null {
  return typeof window !== "undefined" ? (window.__MOLCHUAN_DESKTOP_INFO__?.version ?? null) : null;
}

async function invoke<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  const internals = window.__TAURI_INTERNALS__;
  if (!internals) throw new Error("当前不在桌面客户端环境中");
  return internals.invoke<T>(cmd, args);
}

/** Standard base64url without padding (matches Go base64.RawURLEncoding). */
export function bytesToBase64Url(bytes: Uint8Array): string {
  let bin = "";
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]!);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function bytesToBase64(bytes: Uint8Array): string {
  let bin = "";
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]!);
  return btoa(bin);
}

export function base64ToBytes(b64: string): Uint8Array {
  const normalized = b64.replace(/-/g, "+").replace(/_/g, "/");
  const pad = normalized.length % 4 === 0 ? "" : "=".repeat(4 - (normalized.length % 4));
  const bin = atob(normalized + pad);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export function getDesktopState(): Promise<DesktopState> {
  return invoke<DesktopState>("desktop_get_state");
}

export function saveDesktopHub(hub: { id?: string; title: string; url: string }): Promise<DesktopState> {
  return invoke<DesktopState>("desktop_save_hub", {
    id: hub.id ?? null,
    title: hub.title,
    url: hub.url,
  });
}

export function selectDesktopHub(id: string): Promise<DesktopState> {
  return invoke<DesktopState>("desktop_select_hub", { id });
}

export function removeDesktopHub(id: string): Promise<DesktopState> {
  return invoke<DesktopState>("desktop_remove_hub", { id });
}

export function setDesktopHubAuth(hubId: string, token: string, deviceName?: string): Promise<DesktopState> {
  return invoke<DesktopState>("desktop_set_hub_auth", {
    hubId,
    token,
    deviceName: deviceName ?? null,
  });
}

export function clearDesktopHubToken(hubId?: string): Promise<DesktopState> {
  return invoke<DesktopState>("desktop_clear_hub_token", {
    hubId: hubId ?? null,
  });
}

export async function desktopPublicKeyBytes(): Promise<Uint8Array> {
  const b64 = await invoke<string>("desktop_device_key_public");
  return base64ToBytes(b64);
}

export async function desktopSignBytes(message: Uint8Array): Promise<Uint8Array> {
  const sigB64 = await invoke<string>("desktop_device_key_sign", {
    messageB64: bytesToBase64(message),
  });
  return base64ToBytes(sigB64);
}

export function desktopOpenExternal(url: string): Promise<void> {
  return invoke<void>("desktop_open_external", { url });
}

export function desktopSetBadge(waiting: number, running: number): Promise<void> {
  return invoke<void>("desktop_set_badge", { waiting, running });
}

export function desktopNotify(title: string, body: string, tag?: string): Promise<void> {
  return invoke<void>("desktop_notify", { title, body, tag: tag ?? null });
}

export function desktopFocusWindow(): Promise<void> {
  return invoke<void>("desktop_focus_window");
}

/**
 * Passkeys need a secure context: https, or http on localhost. An IP address
 * cannot hold one, so 127.0.0.1 has to be opened as localhost.
 */
export function passkeyBlocker(): string | undefined {
  const { hostname, port, protocol } = window.location;
  if (hostname === "127.0.0.1" || hostname === "[::1]") {
    return `passkey 不能绑定在 IP 地址上，请改用 ${protocol}//localhost${port ? `:${port}` : ""} 打开。`;
  }
  if (!window.isSecureContext) return "passkey 需要 https 连接（本机可用 http://localhost）。";
  if (!("PublicKeyCredential" in window)) return "这个浏览器不支持 passkey。";
  return undefined;
}

/** Creates a passkey from the hub's options and returns the credential as JSON. */
export async function createPasskey(optionsJSON: string): Promise<string> {
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(JSON.parse(optionsJSON));
  const credential = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential;
  return JSON.stringify(credential.toJSON());
}

/** Signs the hub's challenge with a passkey and returns the assertion as JSON. */
export async function assertPasskey(optionsJSON: string): Promise<string> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(JSON.parse(optionsJSON));
  const credential = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential;
  return JSON.stringify(credential.toJSON());
}

/** A name for this browser the owner recognizes, like "Chrome · macOS". */
export function guessDeviceTitle(): string {
  const ua = navigator.userAgent;
  const browser = /Edg\//.test(ua)
    ? "Edge"
    : /Chrome\//.test(ua)
      ? "Chrome"
      : /Firefox\//.test(ua)
        ? "Firefox"
        : /Safari\//.test(ua)
          ? "Safari"
          : "浏览器";
  const os = /iPhone|iPad/.test(ua)
    ? "iOS"
    : /Android/.test(ua)
      ? "Android"
      : /Mac OS X/.test(ua)
        ? "macOS"
        : /Windows/.test(ua)
          ? "Windows"
          : /Linux/.test(ua)
            ? "Linux"
            : "";
  return os ? `${browser} · ${os}` : browser;
}

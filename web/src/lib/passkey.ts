/** An IP address as the URL gives its host: dotted IPv4, or IPv6 in brackets. */
function ipLiteral(hostname: string): boolean {
  return /^\d{1,3}(\.\d{1,3}){3}$/.test(hostname) || hostname.startsWith("[");
}

/**
 * Passkeys need a secure context: https, or http on localhost. WebAuthn takes
 * no IP address as the site, so 127.0.0.1 has to be opened as localhost and
 * a LAN address through a name.
 */
export function passkeyBlocker(): string | undefined {
  const { hostname, port, protocol } = window.location;
  if (hostname === "127.0.0.1" || hostname === "[::1]") {
    return `passkey 不能绑定在 IP 地址上，请改用 ${protocol}//localhost${port ? `:${port}` : ""} 打开。`;
  }
  if (ipLiteral(hostname)) return "passkey 不能绑定在 IP 地址上，请通过域名打开（如 Tailscale 的 MagicDNS 名称）。";
  if (!window.isSecureContext) return "passkey 需要 https 连接（本机可用 http://localhost）。";
  if (!("PublicKeyCredential" in window)) return "这个浏览器不支持 passkey。";
  // The JSON helpers came with Safari 18.4 and Chrome 132.
  if (
    typeof PublicKeyCredential.parseCreationOptionsFromJSON !== "function" ||
    typeof PublicKeyCredential.parseRequestOptionsFromJSON !== "function" ||
    typeof PublicKeyCredential.prototype.toJSON !== "function"
  ) {
    return "这个浏览器版本过旧，不支持 passkey，请升级到 Safari 18.4、Chrome 132 或更新的版本。";
  }
  return undefined;
}

/** Creates a passkey from the hub's options and returns the credential as JSON. */
export async function createPasskey(optionsJSON: string): Promise<string> {
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(JSON.parse(optionsJSON));
  const credential = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null;
  if (!credential) throw new Error("没有创建 passkey");
  return JSON.stringify(credential.toJSON());
}

/** Signs the hub's challenge with a passkey and returns the assertion as JSON. */
export async function assertPasskey(optionsJSON: string): Promise<string> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(JSON.parse(optionsJSON));
  const credential = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null;
  if (!credential) throw new Error("没有选择 passkey");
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

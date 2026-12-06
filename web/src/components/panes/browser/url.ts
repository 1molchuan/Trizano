const CODE_EXTENSIONS = new Set([
  "ts", "tsx", "js", "jsx", "mjs", "cjs", "go", "py", "rs", "kt", "java",
  "c", "cc", "cpp", "h", "hpp", "cs", "rb", "php", "swift", "css", "scss",
  "less", "html", "htm", "xml", "svg", "json", "yaml", "yml", "toml", "ini",
  "md", "txt", "proto", "sql", "sh", "bash", "zsh", "fish", "lock", "env",
  "vue", "svelte", "astro", "gradle", "kts", "png", "jpg", "jpeg", "gif", "webp",
]);

/** Normalizes user-entered text in the browser address bar into a navigable URL. */
export function normalizeBrowserUrl(raw: string): string {
  const s = raw.trim();
  if (!s) return "about:blank";
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(s) || s === "about:blank") return s;
  if (/^:\d+(\/|$)/.test(s)) return `http://127.0.0.1${s}`;
  if (/^(localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1\])(:\d+)?(\/|$)/i.test(s)) {
    return `http://${s}`;
  }
  return `https://${s}`;
}

/**
 * Detects whether a NewTabLauncher query looks like a URL rather than a workspace
 * file search, returning the normalized URL or null.
 */
export function parseLauncherUrl(raw: string): string | null {
  const s = raw.trim();
  if (!s || /\s/.test(s)) return null;
  if (/^https?:\/\//i.test(s)) return s;
  if (/^:\d{2,5}(\/.*)?$/.test(s)) return `http://127.0.0.1${s}`;
  if (/^(localhost|127\.0\.0\.1)(:\d{1,5})?(\/.*)?$/i.test(s)) return `http://${s}`;
  const host = s.split("/", 1)[0]!.split(":", 1)[0]!;
  const dot = host.lastIndexOf(".");
  if (dot <= 0 || dot === host.length - 1) return null;
  const tld = host.slice(dot + 1).toLowerCase();
  if (!/^[a-z]{2,12}$/.test(tld) || CODE_EXTENSIONS.has(tld)) return null;
  if (!/^[a-zA-Z0-9.-]+$/.test(host)) return null;
  return `https://${s}`;
}

const LOOPBACK_HOSTS = new Set(["127.0.0.1", "localhost", "0.0.0.0", "[::1]"]);

/** Whether raw is an http(s) URL pointing to a loopback or wildcard host. */
export function isLoopbackUrl(raw: string): boolean {
  let u: URL;
  try {
    u = new URL(raw);
  } catch {
    return false;
  }
  return (u.protocol === "http:" || u.protocol === "https:") && LOOPBACK_HOSTS.has(u.hostname.toLowerCase());
}

/**
 * If raw is an http loopback URL with an explicit port (127.0.0.1, localhost,
 * 0.0.0.0, or [::1]), returns the port and normalized 127.0.0.1 URL for desktop
 * port-forwarded rendering; otherwise returns null.
 */
export function parseLoopbackPort(raw: string): { port: number; url: string } | null {
  let u: URL;
  try {
    u = new URL(raw);
  } catch {
    return null;
  }
  if (u.protocol !== "http:") return null;
  if (!LOOPBACK_HOSTS.has(u.hostname.toLowerCase())) return null;
  if (!u.port) return null;
  const port = Number(u.port);
  if (!Number.isInteger(port) || port < 1 || port > 65535) return null;
  return {
    port,
    url: `http://127.0.0.1:${port}${u.pathname}${u.search}${u.hash}`,
  };
}

/** Extracts the first-device bootstrap token from a URL hash fragment. */
export function parseBootstrapHash(hash: string): string | null {
  const raw = hash.startsWith("#") ? hash.slice(1) : hash;
  if (!raw) return null;
  const token = new URLSearchParams(raw).get("bootstrap")?.trim();
  return token ? token : null;
}

/**
 * Reads any `#bootstrap=` token from `window.location.hash` and removes it
 * from the URL bar without reloading.
 */
export function consumeBootstrapToken(): string | null {
  const token = parseBootstrapHash(window.location.hash);
  if (!token) return null;
  const params = new URLSearchParams(window.location.hash.slice(1));
  params.delete("bootstrap");
  const rest = params.toString();
  const next = window.location.pathname + window.location.search + (rest ? `#${rest}` : "");
  window.history.replaceState(null, "", next);
  return token;
}

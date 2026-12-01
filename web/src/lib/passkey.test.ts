import { afterEach, describe, expect, it, vi } from "vitest";

import { assertPasskey, createPasskey, passkeyBlocker } from "./passkey";

/** A browser at url with passkeys, optionally without the JSON helpers. */
function at(url: string, opts: { secure?: boolean; json?: boolean } = {}) {
  const { secure = true, json = true } = opts;
  const { hostname, port, protocol } = new URL(url);
  const PublicKeyCredential = Object.assign(function PublicKeyCredential() {}, {
    prototype: json ? { toJSON() {} } : {},
    ...(json && { parseCreationOptionsFromJSON: (o: unknown) => o, parseRequestOptionsFromJSON: (o: unknown) => o }),
  });
  vi.stubGlobal("PublicKeyCredential", PublicKeyCredential);
  vi.stubGlobal("window", { location: { hostname, port, protocol }, isSecureContext: secure, PublicKeyCredential });
}

afterEach(() => vi.unstubAllGlobals());

describe("passkeyBlocker", () => {
  it("lets a name over https or localhost through", () => {
    at("https://mac-mini.tailnet.ts.net");
    expect(passkeyBlocker()).toBeUndefined();
    at("http://localhost:5733");
    expect(passkeyBlocker()).toBeUndefined();
  });

  it("sends loopback addresses to localhost", () => {
    at("http://127.0.0.1:47900");
    expect(passkeyBlocker()).toContain("http://localhost:47900");
    at("http://[::1]:47900");
    expect(passkeyBlocker()).toContain("http://localhost:47900");
  });

  it("refuses any other IP address, even over https", () => {
    at("https://192.168.1.20:47910");
    expect(passkeyBlocker()).toContain("域名");
    at("https://[fd7a:115c::1]");
    expect(passkeyBlocker()).toContain("域名");
  });

  it("asks for https elsewhere, and for a newer browser without the JSON helpers", () => {
    at("http://mac-mini.lan", { secure: false });
    expect(passkeyBlocker()).toContain("https");
    at("https://mac-mini.tailnet.ts.net", { json: false });
    expect(passkeyBlocker()).toContain("版本过旧");
  });
});

describe("passkey ceremonies", () => {
  it("fails plainly when the browser hands back no credential", async () => {
    at("https://mac-mini.tailnet.ts.net");
    vi.stubGlobal("navigator", { credentials: { create: async () => null, get: async () => null } });
    await expect(createPasskey("{}")).rejects.toThrow("没有创建 passkey");
    await expect(assertPasskey("{}")).rejects.toThrow("没有选择 passkey");
  });
});

import { describe, expect, it } from "vitest";

import { base64ToBytes, bytesToBase64, bytesToBase64Url, isHubUrl } from "./desktop";

describe("isHubUrl", () => {
  it("takes an http(s) address with a host, the scheme optional", () => {
    expect(isHubUrl("https://code.example.com")).toBe(true);
    expect(isHubUrl("  http://127.0.0.1:47900/ ")).toBe(true);
    expect(isHubUrl("127.0.0.1:47900")).toBe(true);
    expect(isHubUrl("mac-mini.tail1234.ts.net")).toBe(true);
  });

  it("refuses a bare scheme, an empty field and other schemes", () => {
    expect(isHubUrl("https://")).toBe(false);
    expect(isHubUrl("http://")).toBe(false);
    expect(isHubUrl("   ")).toBe(false);
    expect(isHubUrl("ftp://example.com")).toBe(false);
    expect(isHubUrl("file:///etc/passwd")).toBe(false);
  });
});

describe("desktop encoding helpers", () => {
  it("encodes base64url without padding matching Go RawURLEncoding", () => {
    const raw = new Uint8Array([0xfb, 0xff, 0xfe, 0x01, 0x02]);
    const urlB64 = bytesToBase64Url(raw);
    expect(urlB64).not.toContain("+");
    expect(urlB64).not.toContain("/");
    expect(urlB64).not.toContain("=");
    expect(Array.from(base64ToBytes(urlB64))).toEqual(Array.from(raw));
  });

  it("round-trips standard base64 cleanly", () => {
    const raw = new Uint8Array([0, 1, 127, 128, 254, 255]);
    expect(Array.from(base64ToBytes(bytesToBase64(raw)))).toEqual(Array.from(raw));
  });
});

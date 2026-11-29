import { describe, expect, it } from "vitest";

import { attachmentUrl, isImageMime } from "./uploads";

describe("uploads helpers", () => {
  it("builds attachment URLs with optional download flag", () => {
    expect(attachmentUrl("local", "abc123")).toBe("/nodes/local/attachments/abc123");
    expect(attachmentUrl("local", "abc123", { download: true })).toBe("/nodes/local/attachments/abc123?download=1");
  });

  it("detects image MIME types case-insensitively", () => {
    expect(isImageMime("image/png")).toBe(true);
    expect(isImageMime("IMAGE/WEBP")).toBe(true);
    expect(isImageMime("application/pdf")).toBe(false);
  });
});

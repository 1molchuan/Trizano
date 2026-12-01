import { describe, expect, it } from "vitest";

import { retryUrl, zoomedWidth } from "./ImageLightbox";

describe("retryUrl", () => {
  it("adds a cache-busting query to node URLs on a retry", () => {
    expect(retryUrl("/nodes/a/media?path=%2Fx.png", 0)).toBe("/nodes/a/media?path=%2Fx.png");
    expect(retryUrl("/nodes/a/media?path=%2Fx.png", 2)).toBe("/nodes/a/media?path=%2Fx.png&_r=2");
    expect(retryUrl("/a.png", 1)).toBe("/a.png?_r=1");
  });

  it("leaves data: and blob: URLs whole", () => {
    expect(retryUrl("data:image/png;base64,AAAA", 3)).toBe("data:image/png;base64,AAAA");
    expect(retryUrl("blob:http://localhost/1234", 1)).toBe("blob:http://localhost/1234");
  });
});

describe("zoomedWidth", () => {
  it("scales the fitted size, so zooming out of a large image shrinks what is shown", () => {
    // A 4000px image fitted at 1000px: 50% shows it at 500px, 125% at 1250px, not 5000px.
    expect(zoomedWidth(1000, 0.5)).toBe(500);
    expect(zoomedWidth(1000, 1.25)).toBe(1250);
    expect(zoomedWidth(1000, 1)).toBeUndefined();
  });
});

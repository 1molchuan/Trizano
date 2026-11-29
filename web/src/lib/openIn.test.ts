import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { NodeSchema } from "@molchuan/proto/hub/v1/node";
import { NodeInfoSchema } from "@molchuan/proto/node/v1/system";

let held: Map<string, string>;

beforeEach(() => {
  held = new Map();
  vi.stubGlobal("window", {
    localStorage: {
      getItem: (k: string) => held.get(k) ?? null,
      setItem: (k: string, v: string) => void held.set(k, v),
      removeItem: (k: string) => void held.delete(k),
    },
    addEventListener: () => {},
    removeEventListener: () => {},
  });
  vi.stubGlobal("location", { hostname: "localhost" });
  vi.resetModules();
});

const load = () => import("./openIn");
const hex = (s: string) => Array.from(new TextEncoder().encode(s), (b) => b.toString(16).padStart(2, "0")).join("");

describe("openInUrl", () => {
  it("opens on this machine through file URLs", async () => {
    const { openInUrl } = await load();
    expect(openInUrl("vscode", { host: null, path: "/home/u/app", directory: true })).toBe("vscode://file/home/u/app");
    expect(openInUrl("vscode", { host: null, path: "/home/u/app/a.go", directory: false })).toBe("vscode://file/home/u/app/a.go");
    expect(openInUrl("cursor", { host: null, path: "/home/u/app/a.go", line: 12, directory: false })).toBe(
      "cursor://file/home/u/app/a.go:12:1",
    );
    expect(openInUrl("zed", { host: null, path: "/home/u/app", directory: true })).toBe("zed://file/home/u/app");
  });

  it("opens folders and files over Remote-SSH, each VS Code kind with its scheme", async () => {
    const { openInUrl } = await load();
    expect(openInUrl("vscode", { host: "devbox", path: "/home/u/app", directory: true })).toBe(
      "vscode://vscode-remote/ssh-remote+devbox/home/u/app?windowId=_blank",
    );
    expect(openInUrl("windsurf", { host: "devbox", path: "/home/u/app/a.go", directory: false })).toBe(
      "windsurf://vscode-remote/ssh-remote+devbox/home/u/app/a.go:1:1",
    );
    expect(openInUrl("vscode-insiders", { host: "root@1.2.3.4", path: "/srv/a.go", line: 7, directory: false })).toBe(
      "vscode-insiders://vscode-remote/ssh-remote+root%401.2.3.4/srv/a.go:7:1",
    );
  });

  it("opens over ssh in Zed", async () => {
    const { openInUrl } = await load();
    expect(openInUrl("zed", { host: "root@1.2.3.4", path: "/srv/app", directory: true })).toBe("zed://ssh/root@1.2.3.4/srv/app");
    expect(openInUrl("zed", { host: "devbox", path: "/srv/a.go", line: 3, directory: false })).toBe("zed://ssh/devbox/srv/a.go");
  });

  it("encodes each path segment", async () => {
    const { openInUrl } = await load();
    expect(openInUrl("vscode", { host: "devbox", path: "/home/u/我的 项目", directory: true })).toBe(
      "vscode://vscode-remote/ssh-remote+devbox/home/u/%E6%88%91%E7%9A%84%20%E9%A1%B9%E7%9B%AE?windowId=_blank",
    );
    expect(openInUrl("zed", { host: null, path: "/a b/c#d", directory: false })).toBe("zed://file/a%20b/c%23d");
  });

  it("sends a destination holding + as hex JSON", async () => {
    const { openInUrl } = await load();
    expect(openInUrl("vscode", { host: "me+x@box", path: "/w", directory: true })).toBe(
      `vscode://vscode-remote/ssh-remote+${hex('{"hostName":"box","user":"me+x"}')}/w?windowId=_blank`,
    );
    expect(openInUrl("vscode", { host: "box+1", path: "/w", directory: true })).toBe(
      `vscode://vscode-remote/ssh-remote+${hex('{"hostName":"box+1"}')}/w?windowId=_blank`,
    );
  });
});

describe("editorHost", () => {
  const node = (sshHost: string) => create(NodeSchema, { name: "nodes/mac", sshHost, info: create(NodeInfoSchema, { user: "xc" }) });

  it("prefers this device's setting, then the hub's ssh destination", async () => {
    const { editorHost } = await load();
    expect(editorHost(node("vps-hk"))).toBe("vps-hk");
    const { setSetting } = await import("./settings");
    setSetting("editorHosts", { mac: "devbox" });
    expect(editorHost(node("vps-hk"))).toBe("devbox");
  });

  it("reaches the hub's own machine at the page's host, or opens locally on it", async () => {
    const { editorHost } = await load();
    expect(editorHost(node(""))).toBeNull();
    vi.stubGlobal("location", { hostname: "mac-mini.tailnet.ts.net" });
    expect(editorHost(node(""))).toBe("xc@mac-mini.tailnet.ts.net");
  });
});

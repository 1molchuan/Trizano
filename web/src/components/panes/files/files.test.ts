import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { ancestors, baseName, charPositions, dirName, filesView, listingKey, rawUrl, relativePath, useFilesView } from "./files";

const listDirectory = vi.fn();
vi.mock("~/rpc/client", () => ({ nodeApi: () => ({ files: { listDirectory } }) }));

const workspace = { name: "workspaces/w1", path: "/home/me/proj" } as Workspace;

describe("paths", () => {
  it("splits relative paths", () => {
    expect(baseName("docs/images/a.png")).toBe("a.png");
    expect(dirName("docs/images/a.png")).toBe("docs/images");
    expect(dirName("a.png")).toBe("");
    expect(ancestors("docs/images/a.png")).toEqual(["docs", "docs/images"]);
    expect(ancestors("a.png")).toEqual([]);
  });

  it("makes an agent's path relative to the workspace", () => {
    expect(relativePath(workspace, "/home/me/proj/web/x.ts")).toBe("web/x.ts");
    expect(relativePath(workspace, "./web/x.ts")).toBe("web/x.ts");
    expect(relativePath(workspace, "web/x.ts")).toBe("web/x.ts");
    expect(relativePath(workspace, "/home/me/proj")).toBe("");
    expect(relativePath(workspace, "/home/me/project/x.ts")).toBeNull();
    expect(relativePath(workspace, "/etc/passwd")).toBeNull();
  });

  it("builds /raw URLs", () => {
    expect(rawUrl("n1", "workspaces/w1", "docs/a b.png")).toBe("/nodes/n1/raw?workspace=workspaces%2Fw1&path=docs%2Fa%20b.png");
    expect(rawUrl("n1", "workspaces/w1", "a", { download: true })).toBe("/nodes/n1/raw?workspace=workspaces%2Fw1&path=a&download=1");
  });

  it("turns UTF-8 byte offsets into character indexes", () => {
    expect(charPositions("src/main.go", [4, 5])).toEqual([4, 5]);
    // "文" is 3 bytes, "😀" 4 bytes and one character.
    expect(charPositions("文档/😀a.md", [0, 3, 7, 11])).toEqual([0, 1, 3, 4]);
  });
});

describe("filesView", () => {
  const key = "n1/workspaces/w1";

  beforeEach(() => {
    useFilesView.setState({ listings: {}, expanded: {}, cursor: {}, version: {} });
    listDirectory.mockReset();
  });

  it("lists a directory once per refresh", async () => {
    listDirectory.mockResolvedValue({ entries: [{ path: "a" }], truncated: false });
    await Promise.all([filesView.load("n1", key, "workspaces/w1", ""), filesView.load("n1", key, "workspaces/w1", "")]);
    await filesView.load("n1", key, "workspaces/w1", "");
    expect(listDirectory).toHaveBeenCalledTimes(1);
    expect(listDirectory).toHaveBeenCalledWith({ workspace: "workspaces/w1", path: "" });
    expect(useFilesView.getState().listings[listingKey(key, "")]).toEqual({ entries: [{ path: "a" }], truncated: false, version: 0 });

    filesView.refresh(key);
    await filesView.load("n1", key, "workspaces/w1", "");
    expect(listDirectory).toHaveBeenCalledTimes(2);
    expect(useFilesView.getState().listings[listingKey(key, "")]!.version).toBe(1);
  });

  it("closes a directory that is gone", async () => {
    filesView.reveal(key, "a/b/c.txt");
    listDirectory.mockRejectedValue(new ConnectError("gone", Code.NotFound));
    await filesView.load("n1", key, "workspaces/w1", "a");
    expect(useFilesView.getState().expanded[key]).toEqual([]);
  });

  it("reveals a path by opening what holds it", () => {
    filesView.reveal(key, "a/b/c.txt");
    expect(useFilesView.getState().expanded[key]).toEqual(["a", "a/b"]);
    expect(useFilesView.getState().cursor[key]).toBe("a/b/c.txt");
    filesView.reveal(key, "d", true);
    expect(useFilesView.getState().expanded[key]).toEqual(["a", "a/b", "d"]);
    filesView.toggle(key, "a");
    expect(useFilesView.getState().expanded[key]).toEqual(["d"]);
    filesView.collapseAll(key);
    expect(useFilesView.getState().expanded[key]).toEqual([]);
  });
});

describe("filesView.expire", () => {
  it("lists a workspace's folders again but keeps them meanwhile", async () => {
    useFilesView.setState({ listings: {}, expanded: {}, cursor: {}, version: {} });
    listDirectory.mockReset().mockResolvedValue({ entries: [], truncated: false });
    await filesView.load("n1", "n1/workspaces/w1", "workspaces/w1", "");
    await filesView.load("n2", "n2/workspaces/w1", "workspaces/w1", "");
    filesView.expire("n1/workspaces/w1");
    const { listings } = useFilesView.getState();
    expect(listings["n1/workspaces/w1:"]!.version).toBe(-1);
    expect(listings["n2/workspaces/w1:"]!.version).toBe(0);
    await filesView.load("n1", "n1/workspaces/w1", "workspaces/w1", "");
    expect(listDirectory).toHaveBeenCalledTimes(3);
  });
});

import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { NodeKind, NodeSchema, NodeState, type Node } from "@molchuan/proto/hub/v1/node";

import {
  buildTopology,
  CARD,
  CLIENT,
  flattenTopology,
  HEAD,
  layoutTopology,
  linkState,
  nodeLinkLabel,
  routeLabel,
  wire,
} from "./machinesLayout";

function makeNode(
  id: string,
  init: { title?: string; state?: NodeState; kind?: NodeKind; transport?: string; sshHost?: string; wslDistro?: string } = {},
): Node {
  return create(NodeSchema, {
    name: `nodes/${id}`,
    title: id,
    state: NodeState.ONLINE,
    kind: id === "local" ? NodeKind.LOCAL : NodeKind.SSH,
    transport: id === "local" ? "local" : `ssh ${id}`,
    ...init,
  });
}

describe("buildTopology & layoutTopology", () => {
  it("builds a two-tier tree when only local and direct machines exist", () => {
    const nodes: Record<string, Node> = {
      local: makeNode("local", { title: "vps-89" }),
      mac: makeNode("mac", { sshHost: "mac", kind: NodeKind.SSH }),
      home: makeNode("home", { kind: NodeKind.REVERSE, transport: "reverse" }),
    };
    const tree = buildTopology(nodes, ["local", "mac", "home"])!;
    expect(tree.children.map((c) => [c.id, c.linkLabel])).toEqual([
      ["mac", "SSH"],
      ["home", "← 主动接入"],
    ]);

    const layout = layoutTopology(tree, "Tailscale");
    expect(layout.columns.map((c) => c.title)).toEqual(["此设备", "Hub", "机器"]);
    expect(layout.edges.map((e) => [e.id, e.label])).toEqual([
      ["client->local", "Tailscale"],
      ["local->mac", "SSH"],
      ["local->home", "← 主动接入"],
    ]);
    const body = 2 * CARD.h + 16;
    expect(layout.height).toBe(HEAD + body);
    expect(layout.client.y + CLIENT.h / 2).toBe(HEAD + body / 2);
  });

  it("nests remote Windows WSL distros as a third tier when their SSH host is also a node", () => {
    const nodes: Record<string, Node> = {
      local: makeNode("local"),
      win: makeNode("win", { sshHost: "win-pc", kind: NodeKind.SSH }),
      wsl1: makeNode("wsl1", { sshHost: "win-pc", wslDistro: "Ubuntu-24.04", kind: NodeKind.SSH }),
      wsl2: makeNode("wsl2", { sshHost: "win-pc", wslDistro: "Debian", kind: NodeKind.SSH }),
      orphanWsl: makeNode("orphanWsl", { sshHost: "other-win", wslDistro: "Ubuntu", kind: NodeKind.SSH }),
      localWsl: makeNode("localWsl", { sshHost: "", wslDistro: "Ubuntu-22.04", kind: NodeKind.SSH }),
    };
    const tree = buildTopology(nodes, ["local", "win", "wsl1", "wsl2", "orphanWsl", "localWsl"])!;
    expect(tree.children.map((c) => [c.id, c.linkLabel])).toEqual([
      ["win", "SSH"],
      ["orphanWsl", "SSH · WSL"],
      ["localWsl", "WSL"],
    ]);
    expect(tree.children[0]!.children.map((c) => [c.id, c.linkLabel])).toEqual([
      ["wsl1", "WSL"],
      ["wsl2", "WSL"],
    ]);

    const layout = layoutTopology(tree, "本机");
    expect(layout.columns.map((c) => c.title)).toEqual(["此设备", "Hub", "机器", "子环境"]);
    const wsl1Pos = layout.nodes.find((n) => n.id === "wsl1")!.at;
    const wsl2Pos = layout.nodes.find((n) => n.id === "wsl2")!.at;
    const winPos = layout.nodes.find((n) => n.id === "win")!.at;
    expect(wsl2Pos.y - wsl1Pos.y).toBe(CARD.h + 16);
    expect(winPos.y).toBe((wsl1Pos.y + wsl2Pos.y) / 2);

    // Narrow-screen flattened list preserves hierarchy depths and link labels.
    const rows = flattenTopology(tree);
    expect(rows.map((r) => [r.id, r.depth, r.linkLabel])).toEqual([
      ["local", 0, ""],
      ["win", 1, "SSH"],
      ["wsl1", 2, "WSL"],
      ["wsl2", 2, "WSL"],
      ["orphanWsl", 1, "SSH · WSL"],
      ["localWsl", 1, "WSL"],
    ]);
  });

  it("omits remote columns when only the local hub node exists", () => {
    const tree = buildTopology({ local: makeNode("local") }, ["local"])!;
    const layout = layoutTopology(tree, "本机");
    expect(layout.columns.map((c) => c.title)).toEqual(["此设备", "Hub"]);
    expect(layout.nodes).toHaveLength(1);
  });
});

describe("wire and labels", () => {
  it("curves from source into straight run-in with centered pill", () => {
    const w = wire(100, 50, 400, 150);
    expect(w.d.startsWith("M100 50C")).toBe(true);
    expect(w.d.endsWith("L400 150")).toBe(true);
    expect(w.label.y).toBe(150);
    expect(w.label.x).toBeLessThan(400);
  });

  it("formats route, link, and state labels", () => {
    expect(routeLabel(new URL("http://localhost:5733/"))).toBe("本机");
    expect(routeLabel(new URL("https://mac.tail351ef3.ts.net:47900/"))).toBe("Tailscale");
    expect(routeLabel(new URL("https://code.example.com/"))).toBe("HTTPS");
    expect(nodeLinkLabel(makeNode("r", { kind: NodeKind.REVERSE, transport: "reverse" }), false)).toBe("← 主动接入");
    expect(linkState(NodeState.ONLINE)).toBe("online");
    expect(linkState(NodeState.CONNECTING)).toBe("connecting");
    expect(linkState(NodeState.OFFLINE)).toBe("offline");
  });
});

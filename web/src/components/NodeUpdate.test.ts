import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { NodeKind, NodeSchema, NodeState } from "@molchuan/proto/hub/v1/node";

import { pendingUpdate } from "./NodeUpdate";

describe("pendingUpdate", () => {
  it("says the hub updates a local or ssh node once its turns end", () => {
    const node = create(NodeSchema, { state: NodeState.ONLINE, kind: NodeKind.SSH, pendingBuild: "13a8e8e1ab69" });
    expect(pendingUpdate(node)).toBe("节点程序有新版本 13a8e8e1ab69，进行中的对话结束后自动更新");
  });

  it("says a reverse node is updated by hand", () => {
    const node = create(NodeSchema, { state: NodeState.ONLINE, kind: NodeKind.REVERSE, pendingBuild: "13a8e8e1ab69" });
    expect(pendingUpdate(node)).toBe("节点程序有新版本 13a8e8e1ab69，需要在这台机器上手动更新");
  });

  it("says nothing for a node on the hub's build or not online", () => {
    expect(pendingUpdate(create(NodeSchema, { state: NodeState.ONLINE }))).toBeUndefined();
    expect(pendingUpdate(create(NodeSchema, { state: NodeState.CONNECTING, pendingBuild: "13a8e8e1ab69" }))).toBeUndefined();
  });
});

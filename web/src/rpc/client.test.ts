import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { NodeSchema } from "@trizano/proto/hub/v1/node";

vi.hoisted(() => vi.stubGlobal("window", { location: { origin: "http://localhost:5733" }, addEventListener: () => {} }));

import { useAuth } from "~/state/auth";
import { resetAppStore, useAppStore } from "~/state/store";

import { describeUnimplemented, rpcErrorMessage, signOutWhenRefused } from "./client";

/** Calls the interceptor with a next that answers res. */
const call = (res: unknown) =>
  signOutWhenRefused(async () => res as never)({} as never) as Promise<{ stream: boolean; message: AsyncIterable<unknown> }>;

async function* refusedAfter<T>(messages: T[], code: Code) {
  yield* messages;
  throw new ConnectError("refused", code);
}

beforeEach(() => useAuth.setState({ me: { name: "devices/d1" } as never }));

describe("signOutWhenRefused", () => {
  it("signs out when a stream is refused in its body", async () => {
    const res = await call({ stream: true, message: refusedAfter([1, 2], Code.Unauthenticated) });
    const got: unknown[] = [];
    await expect(
      (async () => {
        for await (const m of res.message) got.push(m);
      })(),
    ).rejects.toMatchObject({ code: Code.Unauthenticated });
    expect(got).toEqual([1, 2]);
    expect(useAuth.getState().me).toBeNull();
  });

  it("stays signed in when a stream ends for another reason", async () => {
    const res = await call({ stream: true, message: refusedAfter([], Code.Unavailable) });
    await expect(
      (async () => {
        for await (const _ of res.message);
      })(),
    ).rejects.toMatchObject({ code: Code.Unavailable });
    expect(useAuth.getState().me).not.toBeNull();
  });

  it("signs out when a unary call is refused", async () => {
    const refuse = signOutWhenRefused(async () => {
      throw new ConnectError("refused", Code.Unauthenticated);
    });
    await expect(refuse({} as never)).rejects.toMatchObject({ code: Code.Unauthenticated });
    expect(useAuth.getState().me).toBeNull();
  });
});

describe("describeUnimplemented", () => {
  beforeEach(() => resetAppStore());

  it("rewrites hub Unimplemented errors to a Chinese upgrade hint", async () => {
    const intercept = describeUnimplemented()(async () => {
      throw new ConnectError("HTTP 404", Code.Unimplemented);
    });
    await expect(intercept({} as never)).rejects.toMatchObject({
      code: Code.Unimplemented,
      rawMessage: "Hub 版本过旧，还不支持这个功能",
    });
  });

  it("rewrites node Unimplemented errors with the node title and version", async () => {
    useAppStore.setState({
      nodes: {
        vps: {
          node: create(NodeSchema, { name: "nodes/vps", title: "vps-1", info: { version: "0.10.0" } }),
          agents: [],
          workspaces: {},
          sessions: {},
          terminals: {},
          browserTabs: {},
          tasks: {},
          settings: undefined,
          rateLimits: {},
        },
        offline: {
          node: create(NodeSchema, { name: "nodes/offline", title: "mac-mini" }),
          agents: [],
          workspaces: {},
          sessions: {},
          terminals: {},
          browserTabs: {},
          tasks: {},
          settings: undefined,
          rateLimits: {},
        },
      },
    });
    const intercept = describeUnimplemented("vps")(async () => {
      throw new ConnectError("HTTP 404", Code.Unimplemented);
    });
    await expect(intercept({} as never)).rejects.toMatchObject({
      code: Code.Unimplemented,
      rawMessage: "vps-1 上的节点版本过旧（0.10.0），还不支持这个功能",
    });
    expect(rpcErrorMessage(new ConnectError("HTTP 404", Code.Unimplemented), "offline")).toBe(
      "mac-mini 上的节点版本过旧，还不支持这个功能",
    );
    expect(rpcErrorMessage(new ConnectError("timeout", Code.DeadlineExceeded), "vps")).toBe("timeout");
  });
});

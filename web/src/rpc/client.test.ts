import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.hoisted(() => vi.stubGlobal("window", { location: { origin: "http://localhost:5733" } }));

import { useAuth } from "~/state/auth";

import { signOutWhenRefused } from "./client";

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

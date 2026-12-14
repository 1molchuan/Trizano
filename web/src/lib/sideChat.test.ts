import { create } from "@bufbuild/protobuf";
import { afterEach, expect, it, vi } from "vitest";

import { SessionSchema } from "@trizano/proto/node/v1/session";

import { restoreSideChats, sideKey } from "./sideChat";

afterEach(() => vi.unstubAllGlobals());

it("restores known old links without guessing by title or replacing another host", () => {
  const key = sideKey("n/sessions/main");
  const records = new Map([
    [key, "sessions/old"],
    [key + ":saved", JSON.stringify(["sessions/elsewhere", "sessions/main", "sessions/saved", "sessions/foreign"])],
  ]);
  const storage = { getItem: (k: string) => records.get(k), setItem: (k: string, v: string) => records.set(k, v) };
  vi.stubGlobal("sessionStorage", storage);
  vi.stubGlobal("localStorage", storage);
  const list = ["main", "old", "elsewhere", "saved", "ordinary", "foreign"].map((id) =>
    create(SessionSchema, {
      name: "sessions/" + id,
      title: "同名 · 侧栏",
      workspace: id === "foreign" ? "workspaces/other" : "workspaces/w",
      sideSessionOf: id === "elsewhere" ? "sessions/other" : "",
    }),
  );
  restoreSideChats("n", list);
  records.delete(key);
  const sessions = restoreSideChats("n", list);
  expect(Object.values(sessions).map((s) => s.sideSessionOf)).toEqual(["", "sessions/main", "sessions/other", "sessions/main", "", ""]);
});

import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";

import { ItemSchema, PromptKind, PromptState } from "@molchuan/proto/node/v1/item";
import { SessionSchema, SessionState } from "@molchuan/proto/node/v1/session";

import { deliveryOf, markInterrupted, noticeOf, noticeText, takeInterrupted, type DeliveryContext } from "./notifications";

const session = (state: SessionState, more: MessageInitShape<typeof SessionSchema> = {}) => create(SessionSchema, { name: "sessions/s1", state, ...more });
const { IDLE, RUNNING, FAILED } = SessionState;

describe("noticeOf", () => {
  it("names each transition worth a notice", () => {
    expect(noticeOf(session(RUNNING), session(RUNNING, { attention: true }))).toBe("input");
    expect(noticeOf(session(RUNNING), session(IDLE))).toBe("completed");
    expect(noticeOf(session(RUNNING), session(FAILED, { error: "boom" }))).toBe("failed");
    expect(noticeOf(session(IDLE), session(FAILED))).toBe("failed");
  });

  it("says nothing about the rest", () => {
    expect(noticeOf(undefined, session(IDLE))).toBeNull();
    expect(noticeOf(session(IDLE), session(RUNNING))).toBeNull();
    expect(noticeOf(session(RUNNING, { attention: true }), session(RUNNING, { attention: true }))).toBeNull();
    expect(noticeOf(session(RUNNING, { attention: true }), session(RUNNING))).toBeNull();
    expect(noticeOf(session(FAILED), session(FAILED))).toBeNull();
    expect(noticeOf(session(FAILED), session(IDLE))).toBeNull();
    expect(noticeOf(session(IDLE), session(IDLE, { title: "renamed" }))).toBeNull();
  });

  it("keeps archived sessions quiet", () => {
    const archiveTime = timestampFromMs(1);
    expect(noticeOf(session(RUNNING, { archiveTime }), session(IDLE, { archiveTime }))).toBeNull();
  });
});

describe("noticeText", () => {
  const s = session(IDLE, { title: "修复登录" });
  const prompt = (kind: PromptKind) =>
    create(ItemSchema, { id: "p", body: { case: "prompt", value: { kind, state: PromptState.PENDING } } });

  it("tells a question from an approval", () => {
    expect(noticeText("input", s, [prompt(PromptKind.QUESTION)])).toBe("修复登录 有问题要问你");
    expect(noticeText("input", s, [prompt(PromptKind.TOOL_APPROVAL)])).toBe("修复登录 等待你的确认");
    expect(noticeText("input", s, undefined)).toBe("修复登录 等待你的确认");
    expect(noticeText("completed", s, undefined)).toBe("修复登录 已完成");
    expect(noticeText("failed", s, undefined)).toBe("修复登录 失败了");
  });
});

describe("deliveryOf", () => {
  const base: DeliveryContext = { visible: true, focused: true, onScreen: false, mode: "both", inApp: true, permission: "granted" };
  const at = (more: Partial<DeliveryContext>) => deliveryOf("completed", { ...base, ...more });

  it("toasts in a window in front showing another session", () => {
    expect(at({})).toEqual({ system: false, sound: true, toast: true });
    expect(at({ inApp: false })).toEqual({ system: false, sound: true, toast: false });
  });

  it("stays quiet about the session on screen", () => {
    expect(at({ onScreen: true })).toEqual({ system: false, sound: false, toast: false });
  });

  it("goes to the system while hidden or unfocused", () => {
    expect(at({ visible: false, onScreen: true })).toEqual({ system: true, sound: true, toast: false });
    expect(at({ focused: false })).toEqual({ system: true, sound: true, toast: false });
  });

  it("follows the mode and the permission", () => {
    expect(at({ focused: false, permission: "default" })).toEqual({ system: false, sound: true, toast: false });
    expect(at({ focused: false, permission: "denied", mode: "system" })).toEqual({ system: false, sound: false, toast: false });
    expect(at({ focused: false, mode: "system" })).toEqual({ system: true, sound: false, toast: false });
    expect(at({ focused: false, mode: "sound" })).toEqual({ system: false, sound: true, toast: false });
    expect(at({ mode: "off" })).toEqual({ system: false, sound: false, toast: true });
  });
});

describe("interrupted", () => {
  it("answers once per stop", () => {
    markInterrupted("n/sessions/s1");
    expect(takeInterrupted("n/sessions/s1")).toBe(true);
    expect(takeInterrupted("n/sessions/s1")).toBe(false);
  });
});

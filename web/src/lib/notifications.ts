// What a session's change tells the person, and how it reaches them. The rules
// follow t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/ThreadNotificationCoordinator.tsx and threadNotifications.ts.

import { PromptKind, PromptState, type Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import type { DeviceSettings } from "~/lib/settings";

export type NoticeKind = "input" | "completed" | "failed";

/** The notice a session's change from prev to next is worth; archived sessions say nothing. */
export function noticeOf(prev: Session | undefined, next: Session): NoticeKind | null {
  if (!prev || next.archiveTime) return null;
  if (next.attention && !prev.attention) return "input";
  if (next.state === SessionState.FAILED && prev.state !== SessionState.FAILED) return "failed";
  if (prev.state === SessionState.RUNNING && next.state === SessionState.IDLE) return "completed";
  return null;
}

/** The notice's headline; a question is told from an approval once the timeline is loaded. */
export function noticeText(kind: NoticeKind, session: Session, items: Item[] | undefined): string {
  if (kind === "completed") return `${session.title} 已完成`;
  if (kind === "failed") return `${session.title} 失败了`;
  const prompt = items?.findLast((it) => it.body.case === "prompt" && it.body.value.state === PromptState.PENDING)?.body;
  const question = prompt?.case === "prompt" && prompt.value.kind === PromptKind.QUESTION;
  return question ? `${session.title} 有问题要问你` : `${session.title} 等待你的确认`;
}

export interface DeliveryContext {
  /** The page is shown. */
  visible: boolean;
  /** The window has the keyboard. */
  focused: boolean;
  /** The session is the one the page shows. */
  onScreen: boolean;
  mode: DeviceSettings["notifications"];
  inApp: boolean;
  permission: NotificationPermission;
}

/**
 * Where a notice goes: a system notification while the window is hidden or
 * unfocused, a toast in a window in front that shows another session, a
 * sound unless the person is looking at the session.
 */
export function deliveryOf(_kind: NoticeKind, s: DeliveryContext): { system: boolean; sound: boolean; toast: boolean } {
  const front = s.visible && s.focused;
  return {
    system: !front && (s.mode === "system" || s.mode === "both") && s.permission === "granted",
    sound: !(front && s.onScreen) && (s.mode === "sound" || s.mode === "both"),
    toast: front && !s.onScreen && s.inApp,
  };
}

/** Sessions this tab interrupted, by timelineKey: their turn ending is no news. */
const interrupted = new Set<string>();

/** The person stopped the session's turn here; its going idle notifies nothing. */
export function markInterrupted(key: string) {
  interrupted.add(key);
}

/** Whether the session's turn ended because this tab stopped it; asks once per stop. */
export function takeInterrupted(key: string): boolean {
  return interrupted.delete(key);
}

let audio: AudioContext | undefined;

/** Called from a gesture: browsers let a page play sound only after one. */
export function unlockSound() {
  audio ??= new AudioContext();
  void audio.resume();
}

// Finished work rises 880 → 1320 Hz; a question or a failure knocks twice at 660 Hz.
const TONES: Record<NoticeKind, number[]> = { completed: [880, 1320], input: [660, 0, 660], failed: [660, 0, 660] };
const TONE_S = 0.12;

export function playSound(kind: NoticeKind) {
  const ctx = audio;
  if (ctx?.state !== "running") return;
  TONES[kind].forEach((hz, i) => {
    if (hz === 0) return;
    const at = ctx.currentTime + i * TONE_S;
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.frequency.value = hz;
    gain.gain.setValueAtTime(0.12, at);
    gain.gain.exponentialRampToValueAtTime(0.001, at + TONE_S);
    osc.connect(gain).connect(ctx.destination);
    osc.start(at);
    osc.stop(at + TONE_S);
  });
}

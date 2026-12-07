// What was written and not yet sent, per conversation: the composer's text,
// its attachments and the answers of a question the agent asks. A view that
// unmounts (another session opened, the split closed) finds them as left
// when it shows the conversation again. They live in memory for the page's
// life and in sessionStorage across a reload of this tab only, so another
// tab does not send them twice.

import { useSyncExternalStore } from "react";

import type { Attachment, UserMessage } from "@trizano/proto/node/v1/item";

import { isRecord, readJSON, removeItem, writeJSON } from "~/lib/safeStorage";
import type { UploadedAttachment } from "~/lib/uploads";

let restoredSeq = 0;

export interface DraftAttachment {
  key: string;
  name: string;
  mimeType: string;
  size: number;
  /** A local object URL shown until the upload is done; not kept across a reload. */
  previewUrl?: string;
  uploaded?: UploadedAttachment;
}

/** The answers of a prompt with several questions, while they are being written. */
export interface PromptDraft {
  item: string;
  /** The question shown. */
  index: number;
  /** Labels picked, per question. */
  chosen: string[][];
  /** Free answers of the questions not shown; the shown one's is the composer text. */
  own: string[];
  collapsed: boolean;
}

/** A user message currently being edited in the composer, with the draft it displaced. */
export interface EditDraft {
  item: string;
  turnIndex: number;
  savedText: string;
  savedAttachments: DraftAttachment[];
}

export interface Draft {
  text: string;
  attachments: DraftAttachment[];
  prompt?: PromptDraft;
  edit?: EditDraft;
}

const EMPTY: Draft = { text: "", attachments: [] };

const drafts = new Map<string, Draft>();
const listeners = new Set<() => void>();

const storageKey = (scope: string) => `trizano:draft:${scope}`;

const isStrings = (v: unknown): v is string[] => Array.isArray(v) && v.every((x) => typeof x === "string");

function attachmentOf(raw: unknown): DraftAttachment[] {
  if (!isRecord(raw) || typeof raw.key !== "string" || !isRecord(raw.uploaded) || typeof raw.uploaded.id !== "string") return [];
  const uploaded = raw.uploaded as unknown as UploadedAttachment;
  return [{ key: raw.key, name: uploaded.name, mimeType: uploaded.mimeType, size: uploaded.size, uploaded }];
}

function promptOf(raw: unknown): PromptDraft | undefined {
  if (!isRecord(raw) || typeof raw.item !== "string" || typeof raw.index !== "number") return undefined;
  if (!Array.isArray(raw.chosen) || !raw.chosen.every(isStrings) || !isStrings(raw.own)) return undefined;
  return { item: raw.item, index: raw.index, chosen: raw.chosen, own: raw.own, collapsed: raw.collapsed === true };
}

function editOf(raw: unknown): EditDraft | undefined {
  if (!isRecord(raw) || typeof raw.item !== "string" || typeof raw.turnIndex !== "number" || typeof raw.savedText !== "string") {
    return undefined;
  }
  const savedAttachments = Array.isArray(raw.savedAttachments) ? raw.savedAttachments.flatMap(attachmentOf) : [];
  return { item: raw.item, turnIndex: raw.turnIndex, savedText: raw.savedText, savedAttachments };
}

/** A stored draft as this version reads it; uploads that had not finished are gone. */
export function draftShape(raw: unknown): Draft | undefined {
  if (!isRecord(raw) || typeof raw.text !== "string") return undefined;
  const attachments = Array.isArray(raw.attachments) ? raw.attachments.flatMap(attachmentOf) : [];
  const prompt = promptOf(raw.prompt);
  const edit = editOf(raw.edit);
  return { text: raw.text, attachments, ...(prompt ? { prompt } : {}), ...(edit ? { edit } : {}) };
}

export function draftOf(scope: string): Draft {
  let draft = drafts.get(scope);
  if (!draft) {
    draft = readJSON(storageKey(scope), draftShape, "session") ?? EMPTY;
    drafts.set(scope, draft);
  }
  return draft;
}

function isEmpty(d: Draft): boolean {
  return d.text === "" && d.attachments.length === 0 && d.prompt === undefined && d.edit === undefined;
}

function persistAttachments(list: DraftAttachment[]): DraftAttachment[] {
  return list.filter((a) => a.uploaded).map(({ previewUrl: _, ...a }) => a);
}

function draftAttachments(d: Draft): DraftAttachment[] {
  return d.edit ? [...d.attachments, ...d.edit.savedAttachments] : d.attachments;
}

function revokeDroppedPreviews(prev: Draft, next: Draft) {
  const prevList = draftAttachments(prev);
  if (!prevList.some((a) => a.previewUrl)) return;
  const kept = new Set(draftAttachments(next).flatMap((a) => (a.previewUrl ? [a.previewUrl] : [])));
  for (const a of prevList) if (a.previewUrl && !kept.has(a.previewUrl)) URL.revokeObjectURL(a.previewUrl);
}

export function updateDraft(scope: string, f: (d: Draft) => Draft) {
  const prev = draftOf(scope);
  const next = f(prev);
  revokeDroppedPreviews(prev, next);
  drafts.set(scope, isEmpty(next) ? EMPTY : next);
  if (isEmpty(next)) removeItem(storageKey(scope), "session");
  else
    writeJSON(
      storageKey(scope),
      {
        ...next,
        attachments: persistAttachments(next.attachments),
        ...(next.edit ? { edit: { ...next.edit, savedAttachments: persistAttachments(next.edit.savedAttachments) } } : {}),
      },
      "session",
    );
  for (const l of listeners) l();
}

/** Revokes and drops any local object URLs held in scope's draft when leaving its view. */
export function revokeDraftPreviews(scope: string) {
  const cur = drafts.get(scope);
  if (!cur || !draftAttachments(cur).some((a) => a.previewUrl)) return;
  const strip = (list: DraftAttachment[]) => list.map(({ previewUrl: _, ...a }) => a);
  updateDraft(scope, (d) => ({
    ...d,
    attachments: strip(d.attachments),
    ...(d.edit ? { edit: { ...d.edit, savedAttachments: strip(d.edit.savedAttachments) } } : {}),
  }));
}

export function toDraftAttachment(a: Attachment): DraftAttachment {
  const size = Number(a.size);
  return {
    key: `restored-${++restoredSeq}`,
    name: a.name,
    mimeType: a.mimeType,
    size,
    uploaded: { id: a.id, name: a.name, mimeType: a.mimeType, size },
  };
}

/** Opens a user message in the composer; switching targets while editing keeps the original saved draft. */
export function enterEditDraft(scope: string, item: string, turnIndex: number, msg: UserMessage) {
  updateDraft(scope, (d) => ({
    ...d,
    text: msg.text,
    attachments: msg.attachments.map(toDraftAttachment),
    edit: {
      item,
      turnIndex,
      savedText: d.edit ? d.edit.savedText : d.text,
      savedAttachments: d.edit ? d.edit.savedAttachments : d.attachments,
    },
  }));
}

/** Leaves edit mode and restores the draft saved when editing began. */
export function exitEditDraft(scope: string) {
  updateDraft(scope, (d) => {
    if (!d.edit) return d;
    const { edit, ...rest } = d;
    return { ...rest, text: edit.savedText, attachments: edit.savedAttachments };
  });
}

/** Prepends a withdrawn turn's message ahead of whatever the composer currently holds. */
export function prependWithdrawnDraft(scope: string, msg: UserMessage) {
  updateDraft(scope, (d) => ({
    ...d,
    text: msg.text ? (d.text ? `${msg.text}\n${d.text}` : msg.text) : d.text,
    attachments: [...msg.attachments.map(toDraftAttachment), ...d.attachments],
  }));
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function useDraft(scope: string): Draft {
  const get = () => draftOf(scope);
  return useSyncExternalStore(subscribe, get, get);
}

/**
 * What stays in the composer once text went: nothing when it still holds
 * just that, what was typed after it while it was on its way, and all of it
 * when it was edited meanwhile, as then nothing tells what went.
 */
export function unsentText(now: string, sent: string): string {
  if (now === sent) return "";
  return now.startsWith(sent) ? now.slice(sent.length).replace(/^\s+/, "") : now;
}

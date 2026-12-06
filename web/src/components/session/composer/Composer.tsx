// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerSurface.tsx.

import { BookmarkIcon, ClockIcon, MessageSquareIcon, PaperclipIcon, PencilIcon, SparklesIcon, Trash2Icon, UsersIcon, XIcon, ZapIcon } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useOptimistic, useRef, useState, useTransition, type DragEvent, type ReactNode } from "react";

import type { Agent } from "@trizano/proto/node/v1/agent";
import type { Item } from "@trizano/proto/node/v1/item";
import { SendMode, SessionState, type Session, type UpdateSessionRequest } from "@trizano/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { Hint } from "~/components/ui/hint";
import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import { Spinner } from "~/components/ui/spinner";
import { optionChanges } from "~/lib/agentOptions";
import { formatAnnotationsForPrompt, type TextAnnotation } from "~/lib/annotations";
import { formatWebAnnotationsForPrompt } from "~/lib/webAnnotations";
import { BackToBottom } from "~/components/session/timeline/BackToBottom";
import { extractDelegationTokens, removeDelegationToken } from "~/lib/delegationTokens";
import { isDiscussionSession } from "~/lib/discussion";
import { fileIcon } from "~/lib/fileIcon";
import { formatBytes } from "~/lib/format";
import { useCommand } from "~/lib/keybindings";
import { isMac } from "~/lib/platform";
import { useSetting, type DeviceSettings } from "~/lib/settings";
import { mergeSkillCommands, useWorkspaceSkills } from "~/lib/skills";
import { clearStashedPrompts, removeStashedPrompt, stashPrompt, usePromptStash } from "~/lib/stash";
import type { SubagentRef } from "~/lib/subagents";
import { attachmentUrl, isImageMime, transferFiles, uploadAttachment, type UploadedAttachment } from "~/lib/uploads";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { panes, wsKey } from "~/state/panes";
import { focusKnowledge } from "~/state/knowledge";
import { exitEditDraft, unsentText, updateDraft, useDraft, type DraftAttachment, type PromptDraft } from "~/state/drafts";
import { paneFocused, usePaneFocused } from "~/state/split";
import { timelineKey, useAppStore, useCommands, useNode } from "~/state/store";
import { putSession } from "~/state/sync";
import { useOverlay } from "~/state/overlay";
import { attempt, toast } from "~/state/toast";
import { useScopeWebAnnotations, webAnnotationsStore } from "~/state/webAnnotations";

import { AnnotationDock } from "./AnnotationDock";
import { WebAnnotationDock } from "./WebAnnotationDock";
import { ChangesDock } from "./ChangesDock";
import { useCommandMenu, type MenuSource } from "./CommandMenu";
import { ContextRing } from "./ContextRing";
import {
  EditConfirmDialog,
  interruptWithWithdraw,
  submitEditMessage,
  type EditConfirmChoice,
  type EditConfirmSpec,
} from "./EditConfirmDialog";
import { ModelPicker, type ModelChoice } from "./ModelPicker";
import { ModeMenu } from "./ModeMenu";
import { usePendingPrompts, usePromptSlots, type AnswerFn, type MarkdownHandlers } from "./PendingPromptPanel";
import { PinnedKnowledgeBar } from "./PinnedKnowledgeBar";
import { PlanToggle } from "./PlanToggle";
import type { QueuedMessage } from "./queue";
import { SendButton } from "./SendButton";
import { SubagentsDock } from "./SubagentsDock";
import { TelemetryBar } from "./TelemetryBar";
import { TodosDock } from "./TodosDock";

export type { DraftAttachment };

let draftSeq = 0;

/** How long a first Esc away from the input waits for the second that stops the turn. */
export const ESC_ARM_MS = 1500;

/** Browsers that size a textarea to its text from CSS; the others are sized from its scrollHeight. */
const FIELD_SIZING = typeof CSS !== "undefined" && CSS.supports("field-sizing", "content");

/** Whether a key sends: Enter, or with "mod-enter" only ⌘/Ctrl+Enter; Shift+Enter always breaks the line. */
export function isSendKey(e: Pick<KeyboardEvent, "key" | "shiftKey" | "metaKey" | "ctrlKey">, shortcut: DeviceSettings["sendShortcut"]): boolean {
  return e.key === "Enter" && !e.shiftKey && (shortcut === "enter" || (isMac ? e.metaKey : e.ctrlKey));
}

/**
 * The message box under a conversation. The send shortcut follows the
 * device settings; Esc stops a running turn. The text is the caller's when
 * it passes text and onTextChange; onSubmit, when passed, is what the send
 * shortcut and the send button do instead of sending. With queued, sending
 * while the agent works is allowed: onSend then queues the text.
 */
export function Composer({
  placeholder,
  running,
  stopping = false,
  disabled,
  onSend,
  onSteer,
  onStop,
  edit,
  footer,
  above,
  below,
  hasExtraContent = false,
  attached,
  onHeightChange,
  text: heldText,
  onTextChange,
  attachments: heldAttachments,
  onAttachmentsChange,
  uploadNodeId,
  primary,
  onSubmit,
  menu,
  queued,
  paneId,
}: {
  placeholder: string;
  running: boolean;
  stopping?: boolean;
  disabled?: boolean;
  onSend: (text: string, attachments: UploadedAttachment[]) => Promise<boolean>;
  onSteer?: (text: string, attachments: UploadedAttachment[]) => Promise<boolean>;
  onStop?: () => void;
  edit?: {
    item: string;
    turnIndex: number;
    onCancel: () => void;
    onSend: (text: string, attachments: UploadedAttachment[]) => Promise<boolean>;
  };
  footer: ReactNode;
  above?: ReactNode;
  below?: ReactNode;
  hasExtraContent?: boolean;
  attached?: ReactNode; // a panel over the input, such as a pending question
  onHeightChange?: (px: number) => void;
  text?: string;
  onTextChange?: (next: string | ((prev: string) => string)) => void;
  attachments?: DraftAttachment[];
  onAttachmentsChange?: (next: DraftAttachment[] | ((prev: DraftAttachment[]) => DraftAttachment[])) => void;
  /** Node to upload pasted, dropped or picked files to. */
  uploadNodeId?: string;
  primary?: ReactNode; // replaces the send button
  onSubmit?: (() => void) | undefined;
  menu?: MenuSource; // the / and @ menus draw from it
  queued?: { items: QueuedMessage[]; onEdit(i: number): Promise<void>; onRemove(i: number): void; onSteer?(i: number): void };
  /** The split pane it belongs to: shortcuts, and Esc outside any field, act on the focused pane only. */
  paneId?: string;
}) {
  const [ownText, setOwnText] = useState("");
  const text = heldText ?? ownText;
  const setText = onTextChange ?? setOwnText;
  const [ownAttachments, setOwnAttachments] = useState<DraftAttachment[]>([]);
  const attachments = heldAttachments ?? ownAttachments;
  const setAttachments = onAttachmentsChange ?? setOwnAttachments;
  const [dragging, setDragging] = useState<false | "files" | "ref">(false);
  const dragDepth = useRef(0);
  const [caret, setCaret] = useState(text.length);
  const [sending, setSending] = useState(false);
  // Set at once, unlike sending: a second Enter before React renders again must not send twice.
  const inFlight = useRef(false);
  const latestAttachments = useRef(attachments);
  latestAttachments.current = attachments;
  const focusedPane = usePaneFocused(paneId);
  const [stashOpen, setStashOpen] = useState(false);
  const stashes = usePromptStash();
  const sendShortcut = useSetting("sendShortcut");
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const movedCaret = useRef<number | null>(null);

  const uploading = attachments.some((a) => !a.uploaded);
  const readyAttachments = attachments.flatMap((a) => (a.uploaded ? [a.uploaded] : []));
  const delegationTokens = extractDelegationTokens(text);
  const hasContent = text.trim() !== "" || readyAttachments.length > 0 || hasExtraContent;
  const isWithdraw = !!edit && text.trim() === "" && attachments.length === 0;
  const canAttach = !!uploadNodeId && !disabled && !onSubmit;
  const canSend = hasContent && !uploading && (!running || queued !== undefined) && !sending && !disabled;
  const canEditSend = !!edit && !uploading && !sending && !disabled;
  const canSteer = !edit && running && hasContent && !uploading && !sending && !disabled && !onSubmit && !!onSteer;

  const stashCurrent = () => {
    const trimmed = text.trim();
    if (!trimmed) {
      setStashOpen((o) => !o);
      return;
    }
    if (stashPrompt(trimmed)) {
      setText("");
      toast("草稿已暂存", "可在输入框左下角书签图标中随时取回", { tone: "success", duration: 2200 });
    }
  };
  useCommand("composer.stash", stashCurrent, !disabled && !onSubmit && focusedPane);

  const commandMenu = useCommandMenu(menu, text, caret, (next) => {
    setText(next.text);
    setCaret(next.caret);
    movedCaret.current = next.caret;
  });

  // A completion puts the caret after what it inserted, once the new text is in the textarea.
  useLayoutEffect(() => {
    if (movedCaret.current === null) return;
    inputRef.current!.setSelectionRange(movedCaret.current, movedCaret.current);
    movedCaret.current = null;
  });

  useLayoutEffect(() => {
    const el = rootRef.current!;
    if (!onHeightChange) return;
    onHeightChange(el.offsetHeight);
    const observer = new ResizeObserver(() => onHeightChange(el.offsetHeight));
    observer.observe(el);
    return () => observer.disconnect();
  }, [onHeightChange]);

  const editItem = edit?.item;
  useEffect(() => {
    if (editItem) inputRef.current?.focus();
  }, [editItem]);

  useLayoutEffect(() => {
    if (onHeightChange) onHeightChange(rootRef.current!.offsetHeight);
  }, [attached, !!edit, onHeightChange]);

  // Esc cancels edit mode immediately; otherwise stops a running turn once nothing over the page takes it
  // (at once from the input, else on a second press within ESC_ARM_MS).
  const [stopArmed, setStopArmed] = useState(false);
  useEffect(() => {
    if (!stopArmed) return;
    const t = setTimeout(() => setStopArmed(false), ESC_ARM_MS);
    return () => clearTimeout(t);
  }, [stopArmed]);
  useEffect(() => {
    if (!running || edit) setStopArmed(false);
  }, [running, edit]);
  const takesEsc = () => {
    const focus = document.activeElement;
    if (rootRef.current!.contains(focus)) return true;
    return !focus?.closest("input, textarea, select, [contenteditable]") && !rootRef.current!.closest("[data-pane]") && paneFocused(paneId);
  };
  useOverlay("composer", !!edit, () => edit!.onCancel(), takesEsc);
  useOverlay(
    "composer",
    running && !!onStop && !edit,
    () => {
      if (document.activeElement !== inputRef.current && !stopArmed && !stopping) return setStopArmed(true);
      setStopArmed(false);
      onStop!();
    },
    takesEsc,
  );

  // Revoke local preview URLs when the composer unmounts, unless a draft the caller holds keeps them.
  const ownsAttachments = heldAttachments === undefined;
  useEffect(
    () => () => {
      if (!ownsAttachments) return;
      for (const a of latestAttachments.current) if (a.previewUrl) URL.revokeObjectURL(a.previewUrl);
    },
    [ownsAttachments],
  );

  useLayoutEffect(() => {
    if (FIELD_SIZING) return;
    const el = inputRef.current!;
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  }, [text]);

  const addFiles = (files: File[]) => {
    if (!uploadNodeId || files.length === 0) return;
    const targetNode = uploadNodeId;
    for (const file of files) {
      const key = `draft-${++draftSeq}`;
      const previewUrl = isImageMime(file.type) ? URL.createObjectURL(file) : undefined;
      setAttachments((prev) => [...prev, { key, name: file.name, mimeType: file.type, size: file.size, previewUrl }]);
      void uploadAttachment(targetNode, file)
        .then((uploaded) => {
          setAttachments((prev) =>
            prev.map((item) =>
              item.key === key
                ? { ...item, name: uploaded.name, mimeType: uploaded.mimeType, size: uploaded.size, uploaded }
                : item,
            ),
          );
        })
        .catch((err) => {
          if (previewUrl) URL.revokeObjectURL(previewUrl);
          setAttachments((prev) => prev.filter((item) => item.key !== key));
          toast("上传失败", err instanceof Error ? err.message : String(err), { tone: "error" });
        });
    }
  };

  const removeAttachment = (key: string) => {
    setAttachments((prev) => {
      const target = prev.find((item) => item.key === key);
      if (target?.previewUrl) URL.revokeObjectURL(target.previewUrl);
      return prev.filter((item) => item.key !== key);
    });
  };

  /**
   * Hands the text and the uploaded attachments to deliver, once at a time.
   * What it took leaves the composer when delivered; what was typed or
   * attached meanwhile stays.
   */
  const deliver = async (to: (text: string, attachments: UploadedAttachment[]) => Promise<boolean>) => {
    if (inFlight.current) return;
    inFlight.current = true;
    setSending(true);
    const sentText = text;
    const sent = attachments.filter((a) => a.uploaded);
    const ok = await to(text.trim(), readyAttachments).finally(() => {
      inFlight.current = false;
      setSending(false);
    });
    if (!ok) return;
    const keys = new Set(sent.map((a) => a.key));
    for (const a of sent) if (a.previewUrl) URL.revokeObjectURL(a.previewUrl);
    setText((now) => unsentText(now, sentText));
    setAttachments((prev) => prev.filter((a) => !keys.has(a.key)));
    inputRef.current?.focus();
  };
  const sendEdit = async () => {
    if (!edit || !canEditSend || inFlight.current) return;
    inFlight.current = true;
    setSending(true);
    const ok = await edit.onSend(text.trim(), readyAttachments).finally(() => {
      inFlight.current = false;
      setSending(false);
    });
    if (ok) inputRef.current?.focus();
  };
  const submit = () => (edit ? void sendEdit() : onSubmit ? onSubmit() : void send());
  const send = async () => {
    if (canSend) await deliver(onSend);
  };
  const steerNow = async () => {
    if (canSteer && onSteer) await deliver(onSteer);
  };

  const dragKind = (e: DragEvent): false | "files" | "ref" => {
    const types = Array.from(e.dataTransfer.types);
    if (types.includes("application/x-trizano-session") || types.includes("application/x-trizano-file")) return "ref";
    if (canAttach && types.includes("Files")) return "files";
    return false;
  };

  const insertAtCaret = (snippet: string) => {
    const pos = Math.min(caret, text.length);
    const prefix = text.slice(0, pos);
    const suffix = text.slice(pos);
    const sep = prefix && !/\s$/.test(prefix) ? " " : "";
    const nextText = `${prefix}${sep}${snippet}${suffix && !/^\s/.test(suffix) ? " " : ""}${suffix}`;
    const nextPos = pos + sep.length + snippet.length;
    setText(nextText);
    setCaret(nextPos);
    movedCaret.current = nextPos;
    inputRef.current?.focus();
  };

  const topCard = edit ? (
    <div className="flex items-center gap-1.5 px-4 pt-2 text-muted-foreground text-xs">
      <PencilIcon className="size-3 shrink-0 text-primary" />
      <span>正在编辑第 {edit.turnIndex} 轮的消息</span>
      <span aria-hidden>·</span>
      <button
        type="button"
        onClick={edit.onCancel}
        className="cursor-pointer rounded px-1 py-0.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
      >
        取消
      </button>
    </div>
  ) : (
    attached
  );

  return (
    <div ref={rootRef} data-composer className={cn("relative", disabled && "opacity-60")}>
      {(stopArmed || (running && stopping && !edit)) && (
        <div
          role="status"
          className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-2 -translate-x-1/2 whitespace-nowrap rounded-full border border-border bg-popover/95 px-3 py-1 text-popover-foreground text-xs shadow-panel-sm backdrop-blur-md"
        >
          {running && stopping && !edit ? "正在停止… 再按一次强制结束" : "再按一次 Esc 停止当前回复"}
        </div>
      )}
      {commandMenu.popup}
      {above}
      {queued && queued.items.length > 0 && (
        <QueuedList
          {...queued}
          editDisabled={!!edit}
          onEdit={async (i) => {
            await queued.onEdit(i);
            inputRef.current?.focus();
          }}
        />
      )}
      {/* A card over the input continues into it: one surface, the input's top edge the line between. */}
      {topCard && <div className="rounded-t-composer border border-input border-b-0 bg-card pb-2">{topCard}</div>}
      <div
        onDragEnter={(e) => {
          const kind = dragKind(e);
          if (!kind || disabled) return;
          e.preventDefault();
          e.stopPropagation();
          dragDepth.current++;
          setDragging(kind);
        }}
        onDragOver={(e) => {
          const kind = dragKind(e);
          if (!kind || disabled) return;
          e.preventDefault();
          e.stopPropagation();
          e.dataTransfer.dropEffect = "copy";
        }}
        onDragLeave={(e) => {
          const kind = dragKind(e);
          if (!kind) return;
          dragDepth.current = Math.max(0, dragDepth.current - 1);
          if (dragDepth.current === 0) setDragging(false);
        }}
        onDrop={(e) => {
          const kind = dragKind(e);
          if (!kind || disabled) return;
          e.preventDefault();
          e.stopPropagation();
          dragDepth.current = 0;
          setDragging(false);
          if (kind === "ref") {
            const rawSession = e.dataTransfer.getData("application/x-trizano-session");
            if (rawSession) {
              try {
                const parsed = JSON.parse(rawSession) as { nodeId: string; sessionName: string; title: string };
                const cleanTitle = (parsed.title || parsed.sessionName).replace(/[\[\]()]/g, "");
                insertAtCaret(`[@${cleanTitle}](trizano-session://${parsed.nodeId}/${parsed.sessionName}) `);
                return;
              } catch {
                // ignore malformed drag payload
              }
            }
            const filePath = e.dataTransfer.getData("application/x-trizano-file");
            if (filePath) {
              insertAtCaret(`@${filePath} `);
              return;
            }
          }
          if (canAttach) addFiles(transferFiles(e.dataTransfer));
        }}
        className={cn(
          "relative rounded-composer bg-card shadow-composer transition-shadow focus-within:shadow-composer-focus",
          topCard && "rounded-t-none",
          dragging && "ring-2 ring-primary/60",
        )}
      >
        {dragging && (
          <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-composer bg-background/85 text-foreground text-sm font-medium backdrop-blur-[1px]">
            {dragging === "ref" ? "松开以引用到输入框" : "松开以添加图片或文件"}
          </div>
        )}
        {attachments.length > 0 && (
          <div className="flex max-h-36 flex-wrap gap-2 overflow-y-auto px-4 pt-3">
            {attachments.map((a) => (
              <AttachmentChip key={a.key} item={a} nodeId={uploadNodeId} onRemove={() => removeAttachment(a.key)} />
            ))}
          </div>
        )}
        {delegationTokens.length > 0 && (
          <div className="flex flex-wrap gap-1.5 px-4 pt-2.5">
            {delegationTokens.map((tok, i) => (
              <span
                key={`${tok.kind}:${tok.start}:${i}`}
                className="inline-flex h-6 max-w-64 items-center gap-1 rounded-md border border-border bg-accent/55 ps-2 pe-1 text-foreground text-xs"
              >
                {tok.kind === "delegate" ? (
                  <AgentIcon agent={tok.agentId} className="size-3.5 shrink-0" />
                ) : (
                  <MessageSquareIcon className="size-3 shrink-0 text-muted-foreground" />
                )}
                <span className="min-w-0 truncate">
                  {tok.kind === "delegate" ? `#${tok.label}` : `@${tok.label}`}
                </span>
                <button
                  type="button"
                  aria-label={`移除 ${tok.label}`}
                  onClick={() => setText(removeDelegationToken(text, tok))}
                  className="flex size-4 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
                >
                  <XIcon className="size-2.5" />
                </button>
              </span>
            ))}
          </div>
        )}
        <div className="px-4 pt-3.5 pb-2">
          <textarea
            ref={inputRef}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              setCaret(e.target.selectionStart);
            }}
            onSelect={(e) => setCaret(e.currentTarget.selectionStart)}
            onPaste={(e) => {
              if (!canAttach) return;
              const files = transferFiles(e.clipboardData);
              if (files.length === 0) return;
              if (!e.clipboardData.getData("text/plain")) e.preventDefault();
              addFiles(files);
            }}
            onKeyDown={(e) => {
              if (isComposing(e.nativeEvent) || commandMenu.onKeyDown(e)) return;
              if (e.key === "Enter" && e.altKey && !e.shiftKey) {
                if (!canSteer) return;
                e.preventDefault();
                void steerNow();
                return;
              }
              if (!isSendKey(e, sendShortcut)) return;
              e.preventDefault();
              submit();
            }}
            placeholder={placeholder}
            disabled={disabled}
            rows={1}
            className="field-sizing-content max-h-52 min-h-[calc(2lh)] w-full resize-none bg-transparent text-[15px] leading-[21px] outline-none placeholder:text-placeholder"
            data-composer-input
          />
        </div>
        {/* The footer's controls name themselves by icon alone as it narrows, the least needed first. */}
        <div className="@container/composer-footer flex items-center gap-1 px-2 pb-2">
          {canAttach && (
            <>
              <input
                ref={fileInputRef}
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  const list = Array.from(e.target.files ?? []);
                  e.target.value = "";
                  addFiles(list);
                }}
              />
              <Hint label="添加图片或文件">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  aria-label="添加图片或文件"
                  className="text-muted-foreground hover:text-foreground"
                  onClick={() => fileInputRef.current?.click()}
                >
                  <PaperclipIcon className="size-4" />
                </Button>
              </Hint>
            </>
          )}
          {!disabled && !onSubmit && (
            <Popover open={stashOpen} onOpenChange={setStashOpen}>
              <Hint label={text.trim() ? "草稿暂存箱 (⌘⇧S 暂存当前)" : `草稿暂存箱 (${stashes.length})`}>
                <PopoverTrigger
                  render={
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-xs"
                      aria-label="草稿暂存箱"
                      className="relative text-muted-foreground hover:text-foreground"
                    />
                  }
                >
                  <BookmarkIcon className="size-3.5" />
                  {stashes.length > 0 && (
                    <span className="absolute top-0.5 right-0.5 size-1.5 rounded-full bg-clay" aria-hidden />
                  )}
                </PopoverTrigger>
              </Hint>
              <PopoverPopup side="top" align="start" className="w-72 p-0">
                <div className="flex items-center justify-between border-divider border-b px-3 py-2">
                  <span className="font-medium text-xs">草稿暂存箱</span>
                  <div className="flex items-center gap-1">
                    {text.trim() && (
                      <Button
                        type="button"
                        variant="outline"
                        size="xs"
                        onClick={() => {
                          stashCurrent();
                          setStashOpen(false);
                        }}
                      >
                        暂存当前
                      </Button>
                    )}
                    {stashes.length > 0 && (
                      <Button type="button" variant="ghost" size="xs" onClick={() => clearStashedPrompts()}>
                        清空
                      </Button>
                    )}
                  </div>
                </div>
                {stashes.length === 0 ? (
                  <p className="px-3 py-4 text-center text-muted-foreground text-xs">
                    暂无暂存草稿，按 {isMac ? "⌘⇧S" : "Ctrl+Shift+S"} 可随时暂存。
                  </p>
                ) : (
                  <ul className="max-h-56 divide-y divide-divider overflow-y-auto">
                    {stashes.map((item) => (
                      <li key={item.id} className="group flex items-start gap-2 px-3 py-2 hover:bg-accent/50">
                        <button
                          type="button"
                          onClick={() => {
                            setText(text.trim() ? `${text}\n${item.text}` : item.text);
                            removeStashedPrompt(item.id);
                            setStashOpen(false);
                            inputRef.current?.focus();
                          }}
                          className="min-w-0 flex-1 cursor-pointer text-left text-xs leading-relaxed line-clamp-2 text-foreground"
                        >
                          {item.text}
                        </button>
                        <button
                          type="button"
                          aria-label="删除暂存草稿"
                          onClick={() => removeStashedPrompt(item.id)}
                          className="mt-0.5 flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground opacity-70 hover:bg-accent hover:text-foreground hover:opacity-100"
                        >
                          <Trash2Icon className="size-3" />
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </PopoverPopup>
            </Popover>
          )}
          <div className="flex min-w-0 flex-1 items-center gap-0.5">{footer}</div>
          {canSteer && (
            <Hint label="立即插话介入当前回合 (Alt+Enter)">
              <Button
                type="button"
                variant="outline"
                size="xs"
                aria-label="立即插话"
                className="shrink-0 gap-1 border-clay/40 text-clay hover:bg-clay/10 hover:text-clay"
                onClick={() => void steerNow()}
              >
                <ZapIcon className="size-3" />
                <span className="@max-[30rem]/composer-footer:hidden">插话</span>
              </Button>
            </Hint>
          )}
          {edit ? (
            isWithdraw ? (
              <Button
                type="button"
                size="xs"
                variant="destructive"
                disabled={!canEditSend}
                onClick={() => void sendEdit()}
                className="h-8 shrink-0 rounded-full px-3"
              >
                撤回
              </Button>
            ) : (
              <SendButton running={false} empty={false} disabled={!canEditSend} onSend={() => void sendEdit()} />
            )
          ) : (
            primary ?? (
              <SendButton
                running={running && !onSubmit}
                stopping={stopping}
                empty={!hasContent}
                disabled={onSubmit ? !!disabled : !canSend}
                queues={queued !== undefined}
                onSend={submit}
                onStop={onStop}
              />
            )
          )}
        </div>
      </div>
      {below}
    </div>
  );
}

function AttachmentChip({ item, nodeId, onRemove }: { item: DraftAttachment; nodeId: string | undefined; onRemove: () => void }) {
  const image = isImageMime(item.mimeType);
  const src = item.previewUrl ?? (item.uploaded && nodeId ? attachmentUrl(nodeId, item.uploaded.id) : undefined);
  const Icon = fileIcon(item.name);
  if (image && src) {
    return (
      <div className="group relative size-14 shrink-0 overflow-hidden rounded-lg border border-border bg-accent/40" title={item.name}>
        <img src={src} alt={item.name} className={cn("size-full object-cover", !item.uploaded && "opacity-50")} />
        {!item.uploaded && (
          <span className="absolute inset-0 flex items-center justify-center bg-background/40">
            <Spinner className="size-4" />
          </span>
        )}
        <button
          type="button"
          aria-label={`移除 ${item.name}`}
          onClick={onRemove}
          className="absolute top-0.5 right-0.5 flex size-5 cursor-pointer items-center justify-center rounded-full bg-background/85 text-foreground shadow-xs transition-opacity hover:bg-background"
        >
          <XIcon className="size-3" />
        </button>
      </div>
    );
  }
  return (
    <div className="flex h-9 max-w-56 items-center gap-1.5 rounded-lg border border-border bg-accent/40 ps-2 pe-1 text-xs" title={item.name}>
      {item.uploaded ? <Icon className="size-3.5 shrink-0 text-subtle" /> : <Spinner className="size-3.5 shrink-0" />}
      <span className="min-w-0 truncate text-foreground">{item.name}</span>
      <span className="shrink-0 text-muted-foreground tabular-nums">{formatBytes(item.size)}</span>
      <button
        type="button"
        aria-label={`移除 ${item.name}`}
        onClick={onRemove}
        className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
      >
        <XIcon className="size-3" />
      </button>
    </div>
  );
}

/** Messages waiting for the turn to end, oldest first, each to steer immediately, take back into the input, or drop. */
function QueuedList({
  items,
  editDisabled = false,
  onEdit,
  onRemove,
  onSteer,
}: {
  items: QueuedMessage[];
  editDisabled?: boolean;
  onEdit(i: number): Promise<void>;
  onRemove(i: number): void;
  onSteer?(i: number): void;
}) {
  // The message being taken back: it is out of the queue, and in the input, once the node answers.
  const [editing, setEditing] = useState<number>();
  return (
    <ul aria-label="排队的消息" className="mb-2 flex flex-col gap-1">
      {items.map((item, i) => (
        <li key={i} className="flex items-center gap-2 rounded-lg bg-accent px-3 py-1.5 text-sm">
          <ClockIcon className="size-3.5 shrink-0 text-muted-foreground" />
          <span className="shrink-0 text-muted-foreground text-xs">排队中</span>
          <span className="min-w-0 flex-1 truncate">
            {item.text || item.attachments?.map((a) => a.name).join("、")}
            {item.text && item.attachments?.length ? `（+${item.attachments.length} 个附件）` : ""}
          </span>
          {onSteer && (
            <Hint label="立即插话介入当前回合">
              <Button variant="ghost" size="xs" className="gap-1 text-clay hover:text-clay" onClick={() => onSteer(i)}>
                <ZapIcon className="size-3" />
                立即插话
              </Button>
            </Hint>
          )}
          <Button
            variant="ghost"
            size="xs"
            disabled={editDisabled || editing !== undefined}
            onClick={() => {
              setEditing(i);
              void onEdit(i).finally(() => setEditing(undefined));
            }}
          >
            {editing === i ? <Spinner className="size-3" /> : "编辑"}
          </Button>
          <Button variant="ghost" size="icon-xs" aria-label="移出队列" onClick={() => onRemove(i)}>
            <XIcon />
          </Button>
        </li>
      ))}
    </ul>
  );
}

/** A setting shown as chosen while the node applies it, back to what the session says once it answers. */
function useOptimisticSetting<T>(current: T, commit: (next: T) => Promise<unknown>) {
  const [shown, setShown] = useOptimistic(current);
  const [busy, startTransition] = useTransition();
  const set = (next: T) =>
    startTransition(async () => {
      setShown(next);
      await commit(next);
    });
  return [shown, set, busy] as const;
}

/**
 * The composer of an open session: its model, mode, plan and context in the
 * footer, any question or plan it waits on, and the messages written while
 * it works, sent one by one as its turns end.
 */
export function SessionComposer({
  nodeId,
  session,
  agent,
  items,
  onAnswer,
  onReview,
  onHandoffAgent,
  annotations = [],
  onJumpAnnotation,
  onHoverAnnotation,
  onRemoveAnnotation,
  onClearAnnotations,
  onHeightChange,
  paneId,
  markdown,
  placeholder,
  onOpenSubagent,
  onBackToBottom,
}: {
  nodeId: string;
  session: Session;
  agent: Agent | undefined;
  items: Item[] | undefined;
  onAnswer: AnswerFn;
  onReview: (path?: string) => void;
  onHandoffAgent?: (agentId: string) => void;
  annotations?: TextAnnotation[];
  onJumpAnnotation?: (itemId: string) => void;
  onHoverAnnotation?: (itemId: string | undefined) => void;
  onRemoveAnnotation?: (id: string) => void;
  onClearAnnotations?: () => void;
  onHeightChange?: (px: number) => void;
  paneId?: string;
  /** What a prompt's markdown does with the files, commands and images it names. */
  markdown?: MarkdownHandlers;
  /** Overrides the default idle/running placeholder (e.g. subagent follow-up). */
  placeholder?: string;
  /** Opens a running subagent from the "运行中 N" chip above the composer. */
  onOpenSubagent?: (ref: SubagentRef) => void;
  /** Scrolls the conversation back to its end, while it is far from there. */
  onBackToBottom?: () => void;
}) {
  const agents = useNode(nodeId)?.agents ?? [];
  const baseCommands = useCommands(nodeId, session, agent);
  const skills = useWorkspaceSkills(nodeId, session.workspace);
  const commands = useMemo(() => mergeSkillCommands(baseCommands, skills), [baseCommands, skills]);
  const api = nodeApi(nodeId).sessions;
  const scope = timelineKey(nodeId, session.name);
  const webAnnotations = useScopeWebAnnotations(scope);
  const earlierChanges = useAppStore((s) => s.timelines[scope]?.earlierChanges);
  const serverQueue = session.queuedMessages ?? [];
  const queuedItems = useMemo<QueuedMessage[]>(
    () =>
      serverQueue.map((q) => ({
        text: q.text,
        ...(q.attachments.length > 0
          ? {
              attachments: q.attachments.map((a) => ({
                id: a.id,
                name: a.name,
                mimeType: a.mimeType,
                size: Number(a.size),
              })),
            }
          : {}),
      })),
    [serverQueue],
  );
  // The draft outlives this view: another session opened in its place leaves it for when this one shows again.
  const { text, attachments, prompt: promptDraft, edit } = useDraft(scope);
  const setText = (next: string | ((prev: string) => string)) =>
    updateDraft(scope, (d) => ({ ...d, text: typeof next === "function" ? next(d.text) : next }));
  const setAttachments = (next: DraftAttachment[] | ((prev: DraftAttachment[]) => DraftAttachment[])) =>
    updateDraft(scope, (d) => ({ ...d, attachments: typeof next === "function" ? next(d.attachments) : next }));
  const setPromptDraft = (f: (d: PromptDraft | undefined) => PromptDraft) => updateDraft(scope, (d) => ({ ...d, prompt: f(d.prompt) }));
  const running = session.state === SessionState.RUNNING;
  const isDiscussion = isDiscussionSession(session);
  const hasDiscussionEntries = useMemo(() => (items ?? []).some((it) => it.body.case === "discussion"), [items]);
  const [summarizing, setSummarizing] = useState(false);
  const [editConfirm, setEditConfirm] = useState<{ spec: EditConfirmSpec; resolve: (choice: EditConfirmChoice) => void }>();
  const stoppingCount = useRef(0);
  const [stopping, setStopping] = useState(false);

  // Leave edit mode and restore the saved draft if the edited message disappears from the timeline.
  useEffect(() => {
    if (edit && items !== undefined && !items.some((it) => it.id === edit.item)) {
      exitEditDraft(scope);
    }
  }, [edit, items, scope]);

  useEffect(() => {
    if (!running) {
      stoppingCount.current = 0;
      setStopping(false);
    }
  }, [running, session.name]);

  const askEditConfirm = (spec: EditConfirmSpec) =>
    new Promise<EditConfirmChoice>((resolve) => setEditConfirm({ spec, resolve }));

  const handleStop = () => {
    stoppingCount.current++;
    setStopping(true);
    const targetSession = session.name;
    const targetScope = scope;
    void interruptWithWithdraw(nodeId, targetSession, targetScope).finally(() => {
      stoppingCount.current = Math.max(0, stoppingCount.current - 1);
      if (stoppingCount.current === 0) setStopping(false);
    });
  };

  const summarizeNow = async () => {
    if (summarizing) return;
    setSummarizing(true);
    try {
      await send("/summarize", [], running ? SendMode.STEER : SendMode.UNSPECIFIED);
    } finally {
      setSummarizing(false);
    }
  };

  const update = async (title: string, req: Partial<Omit<UpdateSessionRequest, "name" | "$typeName">>) => {
    const res = await attempt(title, () => api.updateSession({ name: session.name, ...req }));
    if (res) putSession(nodeId, res.session!);
  };
  const [choice, setChoice, choiceBusy] = useOptimisticSetting<ModelChoice>(
    { agent: session.agent, model: session.model, options: session.options },
    (next) =>
      update("无法切换模型", {
        ...(next.model !== session.model ? { model: next.model } : {}),
        options: optionChanges(session.options, next.options),
      }),
  );
  const [mode, setMode, modeBusy] = useOptimisticSetting(session.mode, (next) => update("无法切换模式", { mode: next }));
  const [plan, setPlan, planBusy] = useOptimisticSetting(session.plan, (next) => update("无法切换计划模式", { plan: next }));

  const send = async (t: string, atts: UploadedAttachment[] = [], sendMode: SendMode = SendMode.UNSPECIFIED) =>
    (await attempt("发送失败", () =>
      api.sendMessage({ session: session.name, text: t, attachments: atts.map((a) => a.id), mode: sendMode }),
    )) !== undefined;

  /** Sends the annotations with the text; those added while it is on its way stay for the next message. */
  const sendWithAnnotations = async (t: string, atts: UploadedAttachment[], sendMode: SendMode) => {
    const sentText = annotations;
    const sentWeb = webAnnotations;
    const withTextAnns = formatAnnotationsForPrompt(sentText, t);
    const webFormatted = formatWebAnnotationsForPrompt(sentWeb, withTextAnns);
    const mergedAtts = [...webFormatted.attachments, ...atts];
    const ok = await send(webFormatted.text, mergedAtts, sendMode);
    if (ok) {
      for (const a of sentText) onRemoveAnnotation?.(a.id);
      for (const a of sentWeb) webAnnotationsStore.remove(scope, a.id);
    }
    return ok;
  };

  const pending = usePendingPrompts(items, onBackToBottom);
  const slots = usePromptSlots({
    item: edit ? undefined : pending.item,
    nav: pending.nav,
    agentTitle: agent?.title ?? session.agent,
    text,
    setText,
    held: promptDraft,
    setHeld: setPromptDraft,
    onAnswer,
    markdown,
    paneId,
    onBackToBottom,
  });

  return (
    <>
      <Composer
        placeholder={
          edit
            ? "修改消息，清空发送即撤回"
            : slots.placeholder ??
              placeholder ??
              (isDiscussion
                ? running
                  ? "输入插话（Enter 排队，Alt+Enter 注入下一轮 · @ 参与者）"
                  : "向讨论室发言（@ 参与者定向提问 · /summarize 立即总结）"
                : running
                  ? "继续输入（回车排队，Alt+Enter 立即插话）"
                  : "继续对话")
        }
        running={running}
        stopping={stopping}
        text={text}
        onTextChange={setText}
        attachments={attachments}
        onAttachmentsChange={setAttachments}
        uploadNodeId={nodeId}
        hasExtraContent={annotations.length > 0 || webAnnotations.length > 0}
        edit={
          edit
            ? {
                item: edit.item,
                turnIndex: edit.turnIndex,
                onCancel: () => exitEditDraft(scope),
                onSend: (t, atts) =>
                  submitEditMessage({
                    nodeId,
                    sessionName: session.name,
                    scope,
                    edit,
                    text: t,
                    attachments: atts,
                    agentTitle: agent?.title ?? session.agent,
                    confirm: askEditConfirm,
                  }),
              }
            : undefined
        }
      above={
        <>
          <div className="mb-1.5 flex flex-wrap items-center gap-1.5 empty:hidden">
            {onOpenSubagent && <SubagentsDock nodeId={nodeId} session={session} onOpenSubagent={onOpenSubagent} />}
            <TodosDock items={items} />
            <ChangesDock
              nodeId={nodeId}
              workspace={session.workspace}
              items={items}
              earlier={earlierChanges}
              running={running}
              onOpenDiff={(path) => {
                const key = wsKey(nodeId, session.workspace);
                panes.setDiffScope(key, "session");
                if (path) panes.showDiffFile(scope, key, path);
                else panes.open(scope, "diff");
              }}
              onReview={onReview}
            />
            {onBackToBottom && (!pending.item || edit) && <BackToBottom attention={session.attention} onClick={onBackToBottom} className="only:mx-auto" />}
          </div>
          <WebAnnotationDock
            nodeId={nodeId}
            annotations={webAnnotations}
            onRemove={(id) => webAnnotationsStore.remove(scope, id)}
            onRemoveScreenshot={(id) => webAnnotationsStore.removeScreenshot(scope, id)}
            onClear={() => webAnnotationsStore.clear(scope)}
          />
          <AnnotationDock
            annotations={annotations}
            onJump={(id) => onJumpAnnotation?.(id)}
            onHover={(id) => onHoverAnnotation?.(id)}
            onRemove={(id) => onRemoveAnnotation?.(id)}
            onClear={() => onClearAnnotations?.()}
          />
          <PinnedKnowledgeBar
            nodeId={nodeId}
            session={session}
            onOpen={(kind, name) => {
              focusKnowledge(nodeId, session.workspace, kind === "note" ? "notes" : "plans", name);
              panes.open(scope, "knowledge");
            }}
          />
        </>
      }
      below={<TelemetryBar context={session.context} />}
      onSend={(t, atts) => sendWithAnnotations(t, atts, running ? SendMode.QUEUE : SendMode.UNSPECIFIED)}
      onSteer={(t, atts) => sendWithAnnotations(t, atts, SendMode.STEER)}
      onStop={handleStop}
      attached={slots.attached}
      primary={slots.primary}
      onSubmit={slots.onSubmit}
      onHeightChange={onHeightChange}
      menu={{
        nodeId,
        workspace: session.workspace,
        commands,
        ...(isDiscussion
          ? {
              participants: session.discussion!.participants,
              discussionMode: session.discussion!.modeSnapshot!,
            }
          : {}),
      }}
      paneId={paneId}
      queued={{
        items: queuedItems,
        // Back into the input only once out of the queue: a message the turn's end took meanwhile was sent and stays sent.
        onEdit: async (i) => {
          const raw = serverQueue[i]!;
          const item = queuedItems[i]!;
          const res = await attempt("无法取出排队消息", () => api.deleteQueuedMessage({ session: session.name, id: raw.id }));
          if (!res) return;
          putSession(nodeId, res.session!);
          setText((now) => (now ? `${item.text}\n${now}` : item.text));
          if (item.attachments?.length) {
            setAttachments((prev) => [
              ...prev,
              ...item.attachments!.map((a) => ({ key: `restored-${++draftSeq}`, name: a.name, mimeType: a.mimeType, size: a.size, uploaded: a })),
            ]);
          }
        },
        onSteer: (i) => {
          const raw = serverQueue[i];
          if (!raw) return;
          void attempt("无法立即插话", () =>
            api.updateQueuedMessage({ session: session.name, id: raw.id, mode: SendMode.STEER }),
          ).then((res) => {
            if (res?.session) putSession(nodeId, res.session);
          });
        },
        onRemove: (i) => {
          const raw = serverQueue[i];
          if (!raw) return;
          void attempt("无法移除排队消息", () => api.deleteQueuedMessage({ session: session.name, id: raw.id })).then((res) => {
            if (res?.session) putSession(nodeId, res.session);
          });
        },
      }}
      footer={
        isDiscussion ? (
          <>
            <span className="inline-flex items-center gap-1.5 rounded-full border border-clay/30 bg-clay/10 px-2.5 py-0.5 text-[11px] text-clay">
              <UsersIcon className="size-3" />
              <span>
                {session.discussion!.modeSnapshot!.title} · {session.discussion!.participants.length} 人
              </span>
            </span>
            <Button
              type="button"
              variant="outline"
              size="chip"
              disabled={summarizing || (!running && !hasDiscussionEntries)}
              onClick={() => void summarizeNow()}
              className="gap-1 border-clay/35 text-clay hover:bg-clay/10"
            >
              <SparklesIcon className="size-3" />
              <span>{summarizing ? "正在触发总结…" : "立即总结"}</span>
            </Button>
            <ContextRing nodeId={nodeId} session={session} items={items} commands={commands} onSend={(t) => void send(t)} className="ms-auto" paneId={paneId} />
          </>
        ) : (
          <>
            <ModelPicker
              nodeId={nodeId}
              agents={agents}
              lockedAgent={session.agent}
              onHandoffAgent={onHandoffAgent}
              value={choice}
              onChange={setChoice}
              busy={choiceBusy}
              paneId={paneId}
            />
            {agent && (
              <>
                <ModeMenu agent={agent} value={mode} onChange={setMode} busy={modeBusy} paneId={paneId} />
                <PlanToggle agent={agent} value={plan} onChange={setPlan} busy={planBusy} />
              </>
            )}
            <ContextRing nodeId={nodeId} session={session} items={items} commands={commands} onSend={(t) => void send(t)} className="ms-auto" paneId={paneId} />
          </>
        )
      }
      />
      <EditConfirmDialog
        spec={editConfirm?.spec}
        onChoose={(choice) => {
          editConfirm?.resolve(choice);
          setEditConfirm(undefined);
        }}
      />
    </>
  );
}

/**
 * Read-only bar replacing SessionComposer while the subagent overlay shows a
 * native subagent that cannot accept direct follow-up messages.
 */
export function ReadOnlySubagentComposer({
  message,
  onStop,
  onHeightChange,
}: {
  message: string;
  onStop?: () => Promise<void>;
  onHeightChange: (px: number) => void;
}) {
  const rootRef = useRef<HTMLDivElement>(null);
  const [stopping, setStopping] = useState(false);

  useLayoutEffect(() => {
    const el = rootRef.current!;
    const observer = new ResizeObserver(() => onHeightChange(el.offsetHeight));
    observer.observe(el);
    return () => observer.disconnect();
  }, [onHeightChange]);

  return (
    <div ref={rootRef} data-composer className="relative">
      <div className="flex items-center gap-3 rounded-composer bg-card px-4 py-3 text-muted-foreground text-sm shadow-composer opacity-85">
        <input
          type="text"
          readOnly
          disabled
          aria-label={message}
          value={message}
          className="min-w-0 flex-1 cursor-default bg-transparent text-muted-foreground text-sm outline-none"
        />
        {onStop && (
          <Button
            type="button"
            variant="outline"
            size="xs"
            disabled={stopping}
            onClick={() => {
              setStopping(true);
              void onStop().finally(() => setStopping(false));
            }}
            className="shrink-0"
          >
            停止
          </Button>
        )}
      </div>
    </div>
  );
}

// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerSurface.tsx.

import { BookmarkIcon, ClockIcon, MessageSquareIcon, PaperclipIcon, Trash2Icon, XIcon, ZapIcon } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useOptimistic, useRef, useState, useTransition, type DragEvent, type ReactNode } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import { SendMode, SessionState, type Session, type UpdateSessionRequest } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { Hint } from "~/components/ui/hint";
import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import { Spinner } from "~/components/ui/spinner";
import { optionChanges } from "~/lib/agentOptions";
import { formatAnnotationsForPrompt, type TextAnnotation } from "~/lib/annotations";
import { extractDelegationTokens, removeDelegationToken } from "~/lib/delegationTokens";
import { fileIcon } from "~/lib/fileIcon";
import { formatBytes } from "~/lib/format";
import { useCommand } from "~/lib/keybindings";
import { markInterrupted } from "~/lib/notifications";
import { isMac } from "~/lib/platform";
import { useSetting, type DeviceSettings } from "~/lib/settings";
import { mergeSkillCommands, useWorkspaceSkills } from "~/lib/skills";
import { clearStashedPrompts, removeStashedPrompt, stashPrompt, usePromptStash } from "~/lib/stash";
import { attachmentUrl, isImageMime, transferFiles, uploadAttachment, type UploadedAttachment } from "~/lib/uploads";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { panes, wsKey } from "~/state/panes";
import { timelineKey, useAppStore, useCommands, useNode } from "~/state/store";
import { putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

import { AnnotationDock } from "./AnnotationDock";
import { ChangesDock } from "./ChangesDock";
import { useCommandMenu, type MenuSource } from "./CommandMenu";
import { ContextRing } from "./ContextRing";
import { ModelPicker, type ModelChoice } from "./ModelPicker";
import { ModeMenu } from "./ModeMenu";
import { pendingPrompt, pendingPromptCount, usePromptSlots, type AnswerFn } from "./PendingPromptPanel";
import { PlanToggle } from "./PlanToggle";
import type { QueuedMessage } from "./queue";
import { SendButton } from "./SendButton";
import { TelemetryBar } from "./TelemetryBar";

export interface DraftAttachment {
  key: string;
  name: string;
  mimeType: string;
  size: number;
  previewUrl?: string;
  uploaded?: UploadedAttachment;
}

let draftSeq = 0;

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
  disabled,
  onSend,
  onSteer,
  onStop,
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
}: {
  placeholder: string;
  running: boolean;
  disabled?: boolean;
  onSend: (text: string, attachments: UploadedAttachment[]) => Promise<boolean>;
  onSteer?: (text: string, attachments: UploadedAttachment[]) => Promise<boolean>;
  onStop?: () => void;
  footer: ReactNode;
  above?: ReactNode;
  below?: ReactNode;
  hasExtraContent?: boolean;
  attached?: ReactNode; // a panel over the input, such as a pending question
  onHeightChange?: (px: number) => void;
  text?: string;
  onTextChange?: (text: string) => void;
  attachments?: DraftAttachment[];
  onAttachmentsChange?: (next: DraftAttachment[] | ((prev: DraftAttachment[]) => DraftAttachment[])) => void;
  /** Node to upload pasted, dropped or picked files to. */
  uploadNodeId?: string;
  primary?: ReactNode; // replaces the send button
  onSubmit?: (() => void) | undefined;
  menu?: MenuSource; // the / and @ menus draw from it
  queued?: { items: QueuedMessage[]; onEdit(i: number): void; onRemove(i: number): void; onSteer?(i: number): void };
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
  const canAttach = !!uploadNodeId && !disabled && !onSubmit;
  const canSend = hasContent && !uploading && (!running || queued !== undefined) && !sending && !disabled;
  const canSteer = running && hasContent && !uploading && !sending && !disabled && !onSubmit && !!onSteer;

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
  useCommand("composer.stash", stashCurrent, !disabled && !onSubmit);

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
    const observer = new ResizeObserver(() => onHeightChange(el.offsetHeight));
    observer.observe(el);
    return () => observer.disconnect();
  }, [onHeightChange]);

  useEffect(() => {
    if (!running || !onStop) return;
    const stop = (e: KeyboardEvent) => {
      // Only while nothing else holds focus: Esc first closes menus and popovers.
      if (e.key !== "Escape" || e.defaultPrevented || isComposing(e)) return;
      if (e.target === document.body || e.target === inputRef.current) onStop();
    };
    window.addEventListener("keydown", stop);
    return () => window.removeEventListener("keydown", stop);
  }, [running, onStop]);

  // Revoke any local preview URLs when the composer unmounts.
  const latestAttachments = useRef(attachments);
  latestAttachments.current = attachments;
  useEffect(
    () => () => {
      for (const a of latestAttachments.current) if (a.previewUrl) URL.revokeObjectURL(a.previewUrl);
    },
    [],
  );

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

  const submit = () => (onSubmit ? onSubmit() : void send());
  const send = async () => {
    if (!canSend) return;
    setSending(true);
    const snapshot = attachments;
    const sent = await onSend(text.trim(), readyAttachments);
    setSending(false);
    if (sent) {
      for (const a of snapshot) if (a.previewUrl) URL.revokeObjectURL(a.previewUrl);
      setText("");
      setAttachments([]);
      inputRef.current?.focus();
    }
  };
  const steerNow = async () => {
    if (!canSteer || !onSteer) return;
    setSending(true);
    const snapshot = attachments;
    const sent = await onSteer(text.trim(), readyAttachments);
    setSending(false);
    if (sent) {
      for (const a of snapshot) if (a.previewUrl) URL.revokeObjectURL(a.previewUrl);
      setText("");
      setAttachments([]);
      inputRef.current?.focus();
    }
  };

  const dragKind = (e: DragEvent): false | "files" | "ref" => {
    const types = Array.from(e.dataTransfer.types);
    if (types.includes("application/x-molchuan-session") || types.includes("application/x-molchuan-file")) return "ref";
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

  return (
    <div ref={rootRef} data-composer className={cn("relative", disabled && "opacity-60")}>
      {commandMenu.popup}
      {above}
      {queued && queued.items.length > 0 && (
        <QueuedList
          {...queued}
          onEdit={(i) => {
            queued.onEdit(i);
            inputRef.current!.focus();
          }}
        />
      )}
      {/* A card over the input continues into it: one surface, the input's top edge the line between. */}
      {attached && <div className="rounded-t-composer border border-input border-b-0 bg-card pb-2">{attached}</div>}
      <div
        onDragEnter={(e) => {
          const kind = dragKind(e);
          if (!kind || disabled) return;
          e.preventDefault();
          dragDepth.current++;
          setDragging(kind);
        }}
        onDragOver={(e) => {
          const kind = dragKind(e);
          if (!kind || disabled) return;
          e.preventDefault();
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
          dragDepth.current = 0;
          setDragging(false);
          if (kind === "ref") {
            const rawSession = e.dataTransfer.getData("application/x-molchuan-session");
            if (rawSession) {
              try {
                const parsed = JSON.parse(rawSession) as { nodeId: string; sessionName: string; title: string };
                const cleanTitle = (parsed.title || parsed.sessionName).replace(/[\[\]()]/g, "");
                insertAtCaret(`[@${cleanTitle}](molchuan-session://${parsed.nodeId}/${parsed.sessionName}) `);
                return;
              } catch {
                // ignore malformed drag payload
              }
            }
            const filePath = e.dataTransfer.getData("application/x-molchuan-file");
            if (filePath) {
              insertAtCaret(`@${filePath} `);
              return;
            }
          }
          if (canAttach) addFiles(transferFiles(e.dataTransfer));
        }}
        className={cn(
          "relative rounded-composer bg-card shadow-composer transition-shadow focus-within:shadow-composer-focus",
          attached && "rounded-t-none",
          dragging && "ring-2 ring-primary/60",
        )}
      >
        {dragging && (
          <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-composer bg-background/85 text-foreground text-sm font-medium backdrop-blur-[1px]">
            {dragging === "ref" ? "松开以引用到输入框" : "松开以添加图片或文件"}
          </div>
        )}
        {attachments.length > 0 && (
          <div className="flex flex-wrap gap-2 px-4 pt-3">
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
              if (e.key === "Enter" && e.altKey && !e.shiftKey && canSteer) {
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
          />
        </div>
        <div className="flex items-center gap-1 px-2 pb-2">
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
                <span>插话</span>
              </Button>
            </Hint>
          )}
          {primary ?? (
            <SendButton
              running={running && !onSubmit}
              empty={!hasContent}
              disabled={onSubmit ? !!disabled : !canSend}
              queues={queued !== undefined}
              onSend={submit}
              onStop={onStop}
            />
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
  onEdit,
  onRemove,
  onSteer,
}: {
  items: QueuedMessage[];
  onEdit(i: number): void;
  onRemove(i: number): void;
  onSteer?(i: number): void;
}) {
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
          <Button variant="ghost" size="xs" onClick={() => onEdit(i)}>
            编辑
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
  onHandoffAgent,
  annotations = [],
  onJumpAnnotation,
  onHoverAnnotation,
  onRemoveAnnotation,
  onClearAnnotations,
  onHeightChange,
}: {
  nodeId: string;
  session: Session;
  agent: Agent | undefined;
  items: Item[] | undefined;
  onAnswer: AnswerFn;
  onHandoffAgent?: (agentId: string) => void;
  annotations?: TextAnnotation[];
  onJumpAnnotation?: (itemId: string) => void;
  onHoverAnnotation?: (itemId: string | undefined) => void;
  onRemoveAnnotation?: (id: string) => void;
  onClearAnnotations?: () => void;
  onHeightChange?: (px: number) => void;
}) {
  const agents = useNode(nodeId)?.agents ?? [];
  const baseCommands = useCommands(nodeId, session, agent);
  const skills = useWorkspaceSkills(nodeId, session.workspace);
  const commands = useMemo(() => mergeSkillCommands(baseCommands, skills), [baseCommands, skills]);
  const api = nodeApi(nodeId).sessions;
  const scope = timelineKey(nodeId, session.name);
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
  const [text, setText] = useState("");
  const [attachments, setAttachments] = useState<DraftAttachment[]>([]);
  const running = session.state === SessionState.RUNNING;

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

  const slots = usePromptSlots({
    item: pendingPrompt(items),
    pendingCount: pendingPromptCount(items),
    agentTitle: agent?.title ?? session.agent,
    text,
    setText,
    onAnswer,
  });

  return (
    <Composer
      placeholder={slots.placeholder ?? (running ? "继续输入（回车排队，Alt+Enter 立即插话）" : "继续对话")}
      running={running}
      text={text}
      onTextChange={setText}
      attachments={attachments}
      onAttachmentsChange={setAttachments}
      uploadNodeId={nodeId}
      hasExtraContent={annotations.length > 0}
      above={
        <>
          <ChangesDock
            items={items}
            earlier={earlierChanges}
            running={running}
            onOpenDiff={() => {
              panes.setDiffScope(wsKey(nodeId, session.workspace), "session");
              panes.open(scope, "diff");
            }}
          />
          <AnnotationDock
            annotations={annotations}
            onJump={(id) => onJumpAnnotation?.(id)}
            onHover={(id) => onHoverAnnotation?.(id)}
            onRemove={(id) => onRemoveAnnotation?.(id)}
            onClear={() => onClearAnnotations?.()}
          />
        </>
      }
      below={<TelemetryBar context={session.context} />}
      onSend={async (t, atts) => {
        const outgoing = formatAnnotationsForPrompt(annotations, t);
        const ok = await send(outgoing, atts, running ? SendMode.QUEUE : SendMode.UNSPECIFIED);
        if (ok && annotations.length > 0) onClearAnnotations?.();
        return ok;
      }}
      onSteer={async (t, atts) => {
        const outgoing = formatAnnotationsForPrompt(annotations, t);
        const ok = await send(outgoing, atts, SendMode.STEER);
        if (ok && annotations.length > 0) onClearAnnotations?.();
        return ok;
      }}
      onStop={() => {
        markInterrupted(scope);
        void attempt("无法中断", () => api.interrupt({ session: session.name }));
      }}
      attached={slots.attached}
      primary={slots.primary}
      onSubmit={slots.onSubmit}
      onHeightChange={onHeightChange}
      menu={{ nodeId, workspace: session.workspace, commands }}
      queued={{
        items: queuedItems,
        onEdit: (i) => {
          const raw = serverQueue[i];
          const item = queuedItems[i];
          if (!raw || !item) return;
          setText(text ? `${item.text}\n${text}` : item.text);
          if (item.attachments?.length) {
            setAttachments((prev) => [
              ...prev,
              ...item.attachments!.map((a) => ({ key: `restored-${++draftSeq}`, name: a.name, mimeType: a.mimeType, size: a.size, uploaded: a })),
            ]);
          }
          void attempt("无法取出排队消息", () => api.deleteQueuedMessage({ session: session.name, id: raw.id })).then((res) => {
            if (res?.session) putSession(nodeId, res.session);
          });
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
        <>
          <ModelPicker
            nodeId={nodeId}
            agents={agents}
            lockedAgent={session.agent}
            onHandoffAgent={onHandoffAgent}
            value={choice}
            onChange={setChoice}
            busy={choiceBusy}
          />
          {agent && (
            <>
              <ModeMenu agent={agent} value={mode} onChange={setMode} busy={modeBusy} />
              <PlanToggle agent={agent} value={plan} onChange={setPlan} busy={planBusy} />
            </>
          )}
          <ContextRing nodeId={nodeId} session={session} items={items} commands={commands} onSend={(t) => void send(t)} className="ms-auto" />
        </>
      }
    />
  );
}

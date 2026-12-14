// Lazy source editor. Only the explicit save-conflict comparison uses a diff editor.

import { Code, ConnectError } from "@connectrpc/connect";
import { AlertCircleIcon, FileQuestionIcon, MessageSquareQuoteIcon } from "lucide-react";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { LargeTextView } from "~/components/panes/files/LargeTextView";
import { rawUrl } from "~/components/panes/files/files";
import { Skeleton } from "~/components/ui/skeleton";
import { IDE_SETTINGS_URI, ideSettingsSchema, isIdeSettingsPath, serializeIdeSettings } from "~/lib/ideSettings";
import { isMac } from "~/lib/platform";
import { onSettingsChange, useSetting } from "~/lib/settings";
import { nodeApi } from "~/rpc/client";
import { panes } from "~/state/panes";
import { toast } from "~/state/toast";

import { firstLineOf } from "./language";
import { editorUriString, modelPool, type ConflictKind, type ModelEntry } from "./models";
import { ensureJsonSchema, ensureLanguage, ensureLanguageId, ensureMonacoReady, monaco } from "./monaco";
import { bindActiveEditor } from "./monaco-bridge";
import { ConflictBanner } from "./ConflictBanner";
import type { EditorTabProps } from "./types";

/** Thresholds above which syntax highlighting and word wrap are turned off (docs/ide.md §7). */
const LARGE_TEXT_LENGTH = 256 * 1024;
const MAX_LINE_LENGTH = 4_000;
const MOD_L = isMac ? "⌘L" : "Ctrl+L";

type MonacoEntry = ModelEntry<monaco.editor.ITextModel>;

type LoadState =
  | { status: "loading"; key: string }
  | { status: "ready"; key: string; large: boolean }
  | { status: "large-readonly"; key: string }
  | { status: "fallback"; key: string }
  | { status: "error"; key: string; error: ConnectError };

function isLargeText(text: string): boolean {
  if (text.length > LARGE_TEXT_LENGTH) return true;
  let start = 0;
  while (start < text.length) {
    const nl = text.indexOf("\n", start);
    const end = nl === -1 ? text.length : nl;
    if (end - start > MAX_LINE_LENGTH) return true;
    if (nl === -1) break;
    start = nl + 1;
  }
  return false;
}

function isFallbackMime(mimeType: string): boolean {
  return (
    mimeType.startsWith("image/") ||
    mimeType.startsWith("video/") ||
    mimeType.startsWith("audio/") ||
    mimeType === "application/pdf"
  );
}

function editorFontFamily(): string {
  return (
    getComputedStyle(document.documentElement).getPropertyValue("--font-mono-stack").trim() ||
    "ui-monospace, Menlo, Consolas, monospace"
  );
}

function getEntry(wsKey: string, path: string): MonacoEntry | undefined {
  return modelPool.get(wsKey, path) as MonacoEntry | undefined;
}

function getOrCreateModel(
  nodeId: string,
  workspace: string,
  path: string,
  text: string,
  lang: string,
): monaco.editor.ITextModel {
  const uri = monaco.Uri.parse(
    isIdeSettingsPath(path) ? IDE_SETTINGS_URI : editorUriString("trizano", nodeId, workspace, path),
  );
  const existing = monaco.editor.getModel(uri);
  if (existing) {
    if (existing.getValue() !== text) existing.setValue(text);
    if (existing.getLanguageId() !== lang) monaco.editor.setModelLanguage(existing, lang);
    return existing;
  }
  return monaco.editor.createModel(text, lang, uri);
}

export default function EditorView(props: EditorTabProps) {
  const {
    nodeId,
    workspace,
    wsKey,
    path,
    line,
    lineNonce,
    reviewRev,
    fallback,
    onQuote,
    onUserEdit,
    onCursor,
  } = props;
  const tabKey = `${wsKey}\0${path}`;

  const codeFontSize = useSetting("codeFontSize");
  const codeFontFamily = useSetting("codeFontFamily");
  const codeWrap = useSetting("codeWrap");
  const editorTabSize = useSetting("editorTabSize");
  const editorInsertSpaces = useSetting("editorInsertSpaces");
  const editorMinimap = useSetting("editorMinimap");
  const editorStickyScroll = useSetting("editorStickyScroll");

  const [load, setLoad] = useState<LoadState>(() => {
    const existing = getEntry(wsKey, path);
    if (existing && !existing.refreshBeforeEdit) {
      return { status: "ready", key: tabKey, large: isLargeText(existing.model.getValue()) };
    }
    return { status: "loading", key: tabKey };
  });
  const [viewingDiskDiff, setViewingDiskDiff] = useState(false);
  const [busy, setBusy] = useState(false);
  const [hasSelection, setHasSelection] = useState(false);
  const conflict: ConflictKind | null = useSyncExternalStore(
    modelPool.subscribe,
    () => modelPool.conflictOf(wsKey, path),
    () => null,
  );
  const saveError: string | null = useSyncExternalStore(
    modelPool.subscribe,
    () => modelPool.saveErrorOf(wsKey, path),
    () => null,
  );

  const hostRef = useRef<HTMLDivElement>(null);
  const codeEditorRef = useRef<monaco.editor.IStandaloneCodeEditor | null>(null);
  const diffEditorRef = useRef<monaco.editor.IStandaloneDiffEditor | null>(null);
  const diskModelRef = useRef<monaco.editor.ITextModel | null>(null);
  const busyRef = useRef(false);
  const onQuoteRef = useRef(onQuote);
  onQuoteRef.current = onQuote;
  const onUserEditRef = useRef(onUserEdit);
  onUserEditRef.current = onUserEdit;
  const onCursorRef = useRef(onCursor);
  onCursorRef.current = onCursor;
  const setBusyState = (next: boolean) => {
    busyRef.current = next;
    setBusy(next);
  };

  // Reset per-tab transient UI state when switching files.
  useEffect(() => {
    setViewingDiskDiff(false);
    setHasSelection(false);
  }, [tabKey]);

  // Clear disk-diff overlay once conflict is resolved.
  useEffect(() => {
    if (conflict === null) setViewingDiskDiff(false);
  }, [conflict]);

  // Refresh clean files on workspace changes. Keep a draft when the disk changes.
  useEffect(() => {
    let cancelled = false;
    const existing = getEntry(wsKey, path);
    const alreadyReady = existing !== undefined && !existing.refreshBeforeEdit;
    if (alreadyReady) {
      setLoad({ status: "ready", key: tabKey, large: isLargeText(existing.model.getValue()) });
    } else {
      setLoad((prev) => (prev.key === tabKey && prev.status === "large-readonly" ? prev : { status: "loading", key: tabKey }));
    }

    const fetchContent = async () => {
      if (isIdeSettingsPath(path)) {
        await ensureMonacoReady();
        await ensureJsonSchema(IDE_SETTINGS_URI, ideSettingsSchema());
        return {
          binary: false,
          truncated: false,
          mimeType: "application/json",
          text: serializeIdeSettings(),
          sha256: "",
        };
      }
      const res = await nodeApi(nodeId).files.readFile({ workspace, path });
      return {
        binary: res.binary,
        truncated: res.truncated,
        mimeType: res.mimeType,
        text: res.text,
        sha256: res.sha256,
      };
    };

    fetchContent()
      .then(async (data) => {
        if (cancelled) return;
        if ((data.binary || data.truncated || isFallbackMime(data.mimeType)) && getEntry(wsKey, path)?.dirty) {
          modelPool.setConflict(wsKey, path, "disk-changed");
          return;
        }
        if (data.binary || isFallbackMime(data.mimeType)) {
          if (getEntry(wsKey, path)) modelPool.close(wsKey, path);
          setLoad({ status: "fallback", key: tabKey });
          return;
        }
        if (data.truncated) {
          if (getEntry(wsKey, path)) modelPool.close(wsKey, path);
          setLoad({ status: "large-readonly", key: tabKey });
          return;
        }
        await ensureMonacoReady();
        if (cancelled) return;

        const large = isLargeText(data.text);
        const override = getEntry(wsKey, path)?.languageOverride;
        const lang = isIdeSettingsPath(path)
          ? await ensureLanguageId("json")
          : override
            ? await ensureLanguageId(override)
            : await ensureLanguage(path, large, firstLineOf(data.text));
        if (cancelled) return;

        let entry = getEntry(wsKey, path);
        if (!entry) {
          const model = getOrCreateModel(nodeId, workspace, path, data.text, lang);
          entry = modelPool.register({
            nodeId,
            workspace,
            wsKey,
            path,
            model,
            sha256: data.sha256,
          }) as MonacoEntry;
        } else {
          if (!entry.dirty) {
            const active = diffEditorRef.current?.getModifiedEditor() ?? codeEditorRef.current;
            const savedScroll = active?.getModel() === entry.model ? active.getScrollTop() : undefined;
            const savedView = active?.getModel() === entry.model ? active.saveViewState() : undefined;
            if (entry.refreshBeforeEdit || data.text !== entry.model.getValue() || data.sha256 !== entry.sha256) {
              modelPool.syncFromDisk(wsKey, path, data.text, data.sha256);
              if (active && active.getModel() === entry.model) {
                if (savedView) active.restoreViewState(savedView);
                if (savedScroll !== undefined) active.setScrollTop(savedScroll);
              }
            }
          } else if (data.sha256 !== entry.sha256) {
            modelPool.setConflict(wsKey, path, "disk-changed", { text: data.text, sha256: data.sha256 });
          }
        }

        setLoad({ status: "ready", key: tabKey, large });
      })
      .catch((err) => {
        if (cancelled) return;
        const connectErr = ConnectError.from(err);
        if (alreadyReady) {
          toast("刷新文件失败", connectErr.rawMessage, { tone: "error" });
        } else {
          setLoad({ status: "error", key: tabKey, error: connectErr });
        }
      });

    return () => {
      cancelled = true;
    };
  }, [nodeId, workspace, wsKey, path, tabKey, reviewRev]);

  // Keep a clean settings.json tab in sync when preferences change from the UI.
  useEffect(() => {
    if (!isIdeSettingsPath(path)) return;
    return onSettingsChange(() => {
      const entry = getEntry(wsKey, path);
      if (!entry || entry.dirty) return;
      const next = serializeIdeSettings();
      if (next === entry.model.getValue()) return;
      const active = codeEditorRef.current;
      const savedScroll = active?.getModel() === entry.model ? active.getScrollTop() : undefined;
      const savedView = active?.getModel() === entry.model ? active.saveViewState() : undefined;
      modelPool.syncFromDisk(wsKey, path, next, "");
      if (active && active.getModel() === entry.model) {
        if (savedView) active.restoreViewState(savedView);
        if (savedScroll !== undefined) active.setScrollTop(savedScroll);
      }
    });
  }, [wsKey, path]);

  const activeCodeEditor = () => diffEditorRef.current?.getModifiedEditor() ?? codeEditorRef.current;

  const quoteSelection = () => {
    const editor = activeCodeEditor();
    const model = editor?.getModel();
    const sel = editor?.getSelection();
    if (!model || !sel || sel.isEmpty()) return;
    const endLine =
      sel.endColumn === 1 && sel.endLineNumber > sel.startLineNumber ? sel.endLineNumber - 1 : sel.endLineNumber;
    onQuoteRef.current({
      path,
      startLine: sel.startLineNumber,
      endLine,
      text: model.getValueInRange(sel),
    });
  };

  const handleSave = async (force = false) => {
    try {
      await modelPool.save(wsKey, path, force);
    } catch (err) {
      if (!isIdeSettingsPath(path)) {
        toast("保存失败", ConnectError.from(err).rawMessage, { tone: "error" });
      }
    }
  };

  const toggleConflictDiff = async () => {
    if (viewingDiskDiff) {
      setViewingDiskDiff(false);
      return;
    }
    const entry = getEntry(wsKey, path);
    if (!entry) return;
    if (entry.diskText === null) {
      setBusyState(true);
      try {
        const res = await nodeApi(nodeId).files.readFile({ workspace, path });
        modelPool.setConflict(wsKey, path, entry.conflict, { text: res.text, sha256: res.sha256 });
      } catch (err) {
        toast("读取磁盘文件失败", ConnectError.from(err).rawMessage, { tone: "error" });
        return;
      } finally {
        setBusyState(false);
      }
    }
    setViewingDiskDiff(true);
  };

  const reloadFromDisk = async () => {
    const entry = getEntry(wsKey, path);
    if (!entry) return;
    setBusyState(true);
    try {
      if (entry.diskText !== null && entry.diskSha256 !== null) {
        modelPool.syncFromDisk(wsKey, path, entry.diskText, entry.diskSha256);
      } else {
        const res = await nodeApi(nodeId).files.readFile({ workspace, path });
        modelPool.syncFromDisk(wsKey, path, res.text, res.sha256);
      }
      setViewingDiskDiff(false);
    } catch (err) {
      toast("重新加载失败", ConnectError.from(err).rawMessage, { tone: "error" });
    } finally {
      setBusyState(false);
    }
  };

  const forceOverwrite = async () => {
    setBusyState(true);
    try {
      await handleSave(true);
      setViewingDiskDiff(false);
    } finally {
      setBusyState(false);
    }
  };

  // Keep action refs current so Monaco commands installed once per widget call fresh closures.
  const actionsRef = useRef({ quoteSelection, handleSave });
  actionsRef.current = { quoteSelection, handleSave };

  const isReady = load.status === "ready" && load.key === tabKey;
  const isLarge = isReady && load.large;
  const currentEntry = isReady ? getEntry(wsKey, path) : undefined;
  const showConflict = viewingDiskDiff && currentEntry?.diskText != null;

  // Mount and tear down the Monaco editor / diff editor when file or mode changes.
  useEffect(() => {
    if (!isReady || !hostRef.current) return;
    const entry = getEntry(wsKey, path);
    if (!entry) return;

    const common: monaco.editor.IStandaloneEditorConstructionOptions = {
      fontFamily: editorFontFamily(),
      fontSize: codeFontSize,
      wordWrap: isLarge ? "off" : codeWrap ? "on" : "off",
      // Defaults for a file whose indentation Monaco cannot detect, as in VS Code.
      tabSize: editorTabSize,
      insertSpaces: editorInsertSpaces,
      minimap: { enabled: editorMinimap },
      stickyScroll: { enabled: editorStickyScroll, defaultModel: "outlineModel" },
      bracketPairColorization: { enabled: true },
      guides: { bracketPairs: "active", indentation: true },
      smoothScrolling: true,
      automaticLayout: true,
      scrollBeyondLastLine: false,
      maxTokenizationLineLength: MAX_LINE_LENGTH,
      lineNumbersMinChars: 4,
      renderLineHighlight: "line",
      padding: { top: 8, bottom: 16 },
      ...(path.toLowerCase().endsWith(".star") ? { unicodeHighlight: { ambiguousCharacters: false } } : {}),
    };

    const disposables: { dispose(): void }[] = [];
    let activeEditor: monaco.editor.IStandaloneCodeEditor;

    if (!showConflict) {
      const ed = monaco.editor.create(hostRef.current, { ...common, model: entry.model });
      codeEditorRef.current = ed;
      diffEditorRef.current = null;
      activeEditor = ed;
    } else {
      const diff = monaco.editor.createDiffEditor(hostRef.current, {
        ...common,
        renderSideBySide: false,
        useInlineViewWhenSpaceIsLimited: false,
        originalEditable: false,
        renderOverviewRuler: true,
      });
      diffEditorRef.current = diff;
      codeEditorRef.current = null;

      const originalModel = monaco.editor.createModel(entry.diskText ?? "", entry.model.getLanguageId());
      diskModelRef.current = originalModel;
      diff.setModel({ original: originalModel, modified: entry.model });
      activeEditor = diff.getModifiedEditor();
    }

    if (entry.viewState) {
      activeEditor.restoreViewState(entry.viewState as monaco.editor.ICodeEditorViewState);
    }
    if (panes.consumeReviewFocus(wsKey, path) && document.activeElement === document.body) activeEditor.focus();
    const at = activeEditor.getPosition()!;
    entry.cursorLine = at.lineNumber;
    onCursorRef.current?.(at.lineNumber, at.column);

    activeEditor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => {
      void actionsRef.current.handleSave();
    });
    activeEditor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyL, () => {
      actionsRef.current.quoteSelection();
    });

    disposables.push(
      bindActiveEditor(wsKey, path, activeEditor, entry),
      activeEditor.onDidChangeModelContent((e) => {
        if (!e.isFlush && !busyRef.current) {
          panes.pinFile(wsKey, path);
          onUserEditRef.current?.();
        }
      }),
      activeEditor.onDidChangeCursorSelection((e) => {
        entry.cursorLine = e.selection.positionLineNumber;
        setHasSelection(!e.selection.isEmpty());
        onCursorRef.current?.(e.selection.positionLineNumber, e.selection.positionColumn);
      }),
    );

    return () => {
      entry.viewState = activeEditor.saveViewState();
      for (const d of disposables) d.dispose();
      if (diffEditorRef.current) {
        diffEditorRef.current.setModel(null);
        diffEditorRef.current.dispose();
        diffEditorRef.current = null;
      }
      if (codeEditorRef.current) {
        codeEditorRef.current.setModel(null);
        codeEditorRef.current.dispose();
        codeEditorRef.current = null;
      }
      if (diskModelRef.current) {
        diskModelRef.current.dispose();
        diskModelRef.current = null;
      }
    };
  }, [isReady, tabKey, wsKey, path, showConflict, isLarge]);

  // Update live editor options without recreating the editor.
  useEffect(() => {
    const editor = activeCodeEditor();
    if (!editor) return;
    editor.updateOptions({
      fontFamily: editorFontFamily(),
      fontSize: codeFontSize,
      wordWrap: isLarge ? "off" : codeWrap ? "on" : "off",
      minimap: { enabled: editorMinimap },
      stickyScroll: { enabled: editorStickyScroll, defaultModel: "outlineModel" },
    });
  }, [codeFontSize, codeFontFamily, codeWrap, editorMinimap, editorStickyScroll, isLarge, isReady, showConflict]);

  // Reveal requested line whenever line or lineNonce changes.
  useEffect(() => {
    if (!isReady || line === undefined) return;
    const editor = activeCodeEditor();
    const model = editor?.getModel();
    if (!editor || !model) return;
    const clamped = Math.max(1, Math.min(line, model.getLineCount()));
    editor.setPosition({ lineNumber: clamped, column: 1 });
    editor.revealLineInCenter(clamped);
  }, [isReady, showConflict, line, lineNonce]);

  if (load.key !== tabKey || load.status === "loading") {
    return (
      <div className="flex flex-col gap-2.5 p-4">
        <Skeleton className="h-4 w-3/5" />
        <Skeleton className="h-4 w-4/5" />
        <Skeleton className="h-4 w-2/5" />
      </div>
    );
  }

  if (load.status === "large-readonly") {
    return (
      <LargeTextView
        key={tabKey}
        url={rawUrl(nodeId, workspace, path)}
        downloadUrl={rawUrl(nodeId, workspace, path, { download: true })}
        notice="文件较大，只读查看"
      />
    );
  }

  if (load.status === "fallback") {
    return <>{fallback}</>;
  }

  if (load.status === "error") {
    return (
      <PaneEmpty icon={FileQuestionIcon}>
        {load.error.code === Code.NotFound ? "文件不存在或已被删除。" : load.error.rawMessage}
      </PaneEmpty>
    );
  }

  return (
    <div data-editor="" className="relative flex h-full min-h-0 flex-col bg-background">
      {saveError && (
        <div role="alert" className="flex shrink-0 items-center gap-2 border-destructive/40 border-b bg-destructive/10 px-3 py-1.5 text-destructive text-xs">
          <AlertCircleIcon className="size-3.5 shrink-0" />
          <span className="min-w-0 flex-1 truncate">无法保存 settings.json：{saveError}</span>
        </div>
      )}
      {conflict && (
        <ConflictBanner
          conflict={conflict}
          viewingDiskDiff={viewingDiskDiff}
          busy={busy}
          onToggleDiff={() => void toggleConflictDiff()}
          onReload={() => void reloadFromDisk()}
          onForceSave={() => void forceOverwrite()}
        />
      )}
      <div className="relative min-h-0 flex-1">
        <div ref={hostRef} className="size-full" />
        {hasSelection && (
          <button
            type="button"
            onMouseDown={(e) => e.preventDefault()}
            onClick={quoteSelection}
            className="absolute top-2 right-5 z-20 inline-flex h-6 cursor-pointer items-center gap-1 rounded-md border border-border-line bg-popover/92 px-2 text-xs font-medium text-foreground shadow-panel-sm backdrop-blur-md transition-colors hover:bg-accent"
          >
            <MessageSquareQuoteIcon className="size-3.5 text-subtle" />
            添加到对话
            <span className="text-[10px] text-muted-foreground">{MOD_L}</span>
          </button>
        )}
      </div>
    </div>
  );
}

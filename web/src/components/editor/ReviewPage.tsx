import { ConnectError } from "@connectrpc/connect";
import { ChevronDownIcon, ChevronLeftIcon, ChevronRightIcon, ChevronUpIcon, MessageSquareQuoteIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";

import { FileChangeKind } from "@trizano/proto/node/v1/item";
import type { GetReviewFileResponse, ReviewFile } from "@trizano/proto/node/v1/review";

import { Dialog, DialogHeader, DialogPopup, DialogTitle } from "~/components/ui/dialog";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { annotationsStore } from "~/state/annotations";
import { panes, usePanes, wsKey } from "~/state/panes";
import { loadReview, type ReviewEntry } from "~/state/review";
import { adjacentFile, decideReview, rememberOrder, rememberPosition, retryReview, undoReview, useReviewSession } from "~/state/reviewSession";
import { toast } from "~/state/toast";

import { locateBlock, quoteBlock, reviewDiff } from "./hunks";
import { editorModels } from "./models";
import { ReviewCode, type ReviewCodeHandle } from "./ReviewCode";

const button = "inline-flex h-7 shrink-0 cursor-pointer items-center gap-1 whitespace-nowrap rounded px-2 font-medium hover:bg-accent disabled:pointer-events-none disabled:opacity-45";
const keepButton = cn(button, "bg-diff-addition text-diff-addition-foreground hover:brightness-95");
const restoreButton = cn(button, "text-diff-deletion-foreground hover:bg-diff-deletion");
const arrow = cn(button, "px-1 text-subtle [&_svg]:size-4");

export function fileAction(file: ReviewFile, reject: boolean) {
  if (file.kind === FileChangeKind.ADD) return reject ? "删除新文件" : "保留新文件";
  if (file.kind === FileChangeKind.DELETE) return reject ? "恢复文件" : "确认删除";
  return reject ? "还原本文件" : "保留本文件";
}

export function ReviewButton({ id, path, review }: { id: string; path: string | null; review?: ReviewEntry }) {
  const session = useReviewSession(id);
  const pending = review?.review?.files;
  const current = pending?.find((f) => f.path === path);
  const resume = session.position?.path;
  const target = current?.path ?? (resume && pending?.some((f) => f.path === resume) ? resume : undefined);
  if (!target) return null;
  return (
    <button
      type="button"
      className={cn(button, "h-5 text-xs text-primary")}
      onClick={() => panes.showReview(id, target)}
      title={target}
    >
      {resume === target ? "继续审阅" : "审阅此文件"}
    </button>
  );
}

interface Snapshot {
  path: string;
  rev: bigint;
  pair?: GetReviewFileResponse;
  error?: string;
}

interface Props {
  nodeId: string;
  workspace: string;
  scope?: string;
  path: string;
  entry?: ReviewEntry;
}

export function ReviewPage({ nodeId, workspace, scope, path, entry }: Props) {
  const key = wsKey(nodeId, workspace);
  const session = useReviewSession(key);
  const review = entry?.review?.rev === entry?.rev ? entry?.review : undefined;
  const file = review?.files.find((f) => f.path === path);
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [compare, setCompare] = useState<Snapshot>();
  const [compact, setCompact] = useState(false);
  const [retry, setRetry] = useState(0);
  const [saving, setSaving] = useState(false);
  const page = useRef<HTMLDivElement>(null);
  const code = useRef<ReviewCodeHandle>(null);
  const dirty = editorModels.useDirty(key, path);
  const current = snapshot?.path === path && snapshot.rev === review?.rev ? snapshot : undefined;
  const pair = current?.pair;
  const error = current?.error ?? (session.error?.path === path ? session.error.message : undefined);
  const busy = Boolean(session.busy || saving);
  const done = review?.files.length === 0 && !busy && !error;
  const diff = useMemo(() => pair && !pair.binary && !pair.truncated ? reviewDiff(pair.baseText, pair.text) : undefined, [pair]);
  const blocks = diff?.blocks ?? [];
  const anchor = session.position?.path === path ? session.position.anchor : undefined;
  const active = locateBlock(blocks, anchor);
  const block = blocks[active];
  const canDecide = Boolean(file && pair && !busy && !dirty && !error && !compare);
  const canDecideBlock = Boolean(canDecide && block && pair?.exists && pair.baseExists);
  const prev = review && adjacentFile(session.order, review.files, path, true);
  const next = review && adjacentFile(session.order, review.files, path);
  const rev = review?.rev;
  const pending = Boolean(file);

  useEffect(() => {
    page.current?.focus({ preventScroll: true });
  }, []);

  useEffect(() => {
    if (!review) return;
    rememberOrder(key, review);
    // Both the write response and the newest complete list must have arrived.
    if (!pending && !busy && !error && next && !dirty) panes.showReview(key, next);
  }, [key, review, pending, busy, next, dirty, error]);

  useEffect(() => {
    if (!pending || rev === undefined) return;
    let cancelled = false;
    nodeApi(nodeId).review.getReviewFile({ workspace, path }).then(
      (value) => {
        if (!cancelled) setSnapshot({ path, rev, pair: value });
      },
      (err) => {
        if (!cancelled) setSnapshot({ path, rev, error: ConnectError.from(err).rawMessage });
      },
    );
    return () => { cancelled = true; };
  }, [nodeId, workspace, path, rev, pending, retry]);

  useEffect(() => {
    if (!pair || busy || error) return;
    if (session.position?.path !== path || block !== anchor) rememberPosition(key, path, block);
  }, [key, path, pair, busy, error, block, anchor, session.position]);

  function select(index: number) {
    if (busy || !blocks.length) return;
    rememberPosition(key, path, blocks[(index + blocks.length) % blocks.length]);
  }

  function edit(line: number) {
    panes.returnToSource(key, path, line);
  }

  function close() {
    if (!usePanes.getState().files[key]?.active && pair?.exists) edit(block?.line ?? 1);
    else panes.returnToSource(key);
  }

  function quote(text: string, startLine: number, endLine: number, reason = false) {
    if (!scope) return;
    const id = (reason ? "reject:" : "file:") + path + ":" + startLine + "-" + endLine;
    annotationsStore.add(scope, id, text, reason ? "已还原此处改动" : "", { path, startLine, endLine });
    requestAnimationFrame(() => {
      for (let el = page.current?.parentElement; el; el = el.parentElement) {
        const input = el.querySelector<HTMLElement>("[data-composer-input]");
        if (input) {
          input.focus();
          break;
        }
      }
    });
  }

  async function decide(reject: boolean, single: boolean, reason = false) {
    if (!review || !file || !pair || !canDecide) return;
    if (single && (!canDecideBlock || !code.current?.ensureVisible())) return;
    const ok = await decideReview({
      nodeId, workspace, review, files: [file], reject, pair,
      block: single ? block : undefined,
      next: single && blocks.length > 1 ? blocks[(active + 1) % blocks.length] : undefined,
    });
    if (ok && reason && diff && block) {
      const count = Math.max(1, block.originalEndLineNumber - block.originalStartLineNumber + 1);
      quote(quoteBlock(diff.rows, block), block.line, block.line + count - 1, true);
    }
  }

  async function save() {
    setSaving(true);
    try {
      await editorModels.save(key, path);
      if (editorModels.dirtyPaths(key).includes(path)) {
        toast("草稿还未保存", "请在源码中检查磁盘冲突或新输入的内容。", { tone: "error" });
      }
      if (error) await retryReview(nodeId, workspace);
      else await loadReview(nodeId, workspace);
      setRetry((n) => n + 1);
    } catch (err) {
      toast("保存失败", ConnectError.from(err).rawMessage, { tone: "error" });
    } finally {
      setSaving(false);
    }
  }

  function keyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (compare || event.ctrlKey || event.metaKey || event.altKey || isComposing(event.nativeEvent)) return;
    const pressed = event.key.toLowerCase();
    if (!["j", "k", "y", "n", "escape"].includes(pressed)) return;
    event.preventDefault();
    event.stopPropagation();
    if (event.repeat) return;
    if (pressed === "escape") close();
    else if (pressed === "j" || pressed === "k") select(active + (pressed === "j" ? 1 : -1));
    else void decide(pressed === "n", true);
  }

  const undoButton = (
    <button type="button" className={button} disabled={busy || !session.undo} onClick={() => void undoReview(nodeId, workspace)}>
      撤销上次
    </button>
  );
  const position = session.order.indexOf(path) + 1;

  return (
    <>
      <div
        ref={page}
        tabIndex={0}
        data-editor=""
        aria-label="目录待审阅"
        className="flex h-full min-h-0 flex-col bg-background text-xs outline-none"
        onKeyDown={keyDown}
        onClickCapture={(event) => {
          if (event.detail > 1) {
            event.stopPropagation();
            return;
          }
          // A focused button loses keyboard focus when it becomes disabled during a write.
          if (event.target instanceof Element && event.target.closest("button")) event.currentTarget.focus({ preventScroll: true });
        }}
      >
        <header className="flex shrink-0 flex-wrap items-center gap-1 border-b border-divider px-2 py-1">
          <strong className="min-w-20 flex-1 truncate font-medium" title={path}>{path}</strong>
          {file && blocks.length > 0 && <span className="text-muted-foreground">本文件剩余 {blocks.length} 处</span>}
          {file && (
            <>
              <button type="button" className={restoreButton} disabled={!canDecide} onClick={() => void decide(true, false)}>
                {fileAction(file, true)}
              </button>
              <button type="button" className={keepButton} disabled={!canDecide} onClick={() => void decide(false, false)}>
                {fileAction(file, false)}
              </button>
            </>
          )}
          <button type="button" className={button} onClick={close} title="Esc">返回编辑</button>
        </header>
        {done ? (
          <div role="status" className="flex flex-1 items-center justify-center gap-3 text-sm">审阅完成 {undoButton}</div>
        ) : (
          <>
            <div className="flex shrink-0 flex-wrap items-center gap-1 border-b border-divider px-2 py-1 text-subtle">
              <span className="me-auto">审阅基线 → 已保存版本</span>
              {blocks.length > 0 && (
                <button type="button" className={button} aria-pressed={compact} onClick={() => setCompact(!compact)}>
                  {compact ? "完整上下文" : "只看改动"}
                </button>
              )}
              {(pair?.exists || dirty) && (
                <button type="button" className={button} onClick={() => edit(block?.line ?? 1)}>在源码中编辑</button>
              )}
            </div>
            {dirty && (
              <div className="flex flex-wrap items-center gap-1 bg-warning-surface px-2 py-1">
                <span className="me-auto">此文件有未保存草稿，正在显示磁盘版本</span>
                <button type="button" className={button} disabled={busy} onClick={() => void save()}>保存并继续</button>
                {next && <button type="button" className={button} onClick={() => panes.showReview(key, next)}>跳过文件</button>}
              </div>
            )}
            {file?.manualConflict && (
              <div className="flex flex-wrap items-center gap-1 bg-warning-surface px-3 py-1">
                手改与待审内容重叠，请核对还原范围。
                {pair?.beforeManualText !== undefined && (
                  <button className={button} type="button" onClick={() => setCompare(current)}>查看手改前</button>
                )}
              </div>
            )}
            {error && (
              <div role="alert" className="flex flex-wrap items-center gap-2 bg-error-surface px-3 py-1 text-destructive">
                {error}
                <button type="button" className={button} onClick={() => {
                  setSnapshot(undefined);
                  setRetry((n) => n + 1);
                  void retryReview(nodeId, workspace);
                }}>重新核对</button>
              </div>
            )}
            {diff && diff.rows.length && pair ? (
              <ReviewCode
                ref={code}
                path={path}
                pair={pair}
                rows={diff.rows}
                blocks={blocks}
                active={active}
                compact={compact}
                onSelect={select}
                onEdit={pair.exists ? edit : undefined}
                onQuote={scope ? quote : undefined}
              />
            ) : (
              <div className="flex flex-1 items-center justify-center text-muted-foreground">
                {pair?.binary ? "二进制文件" : pair?.truncated ? "文件过大，仅支持整文件审阅" : pair ? "无可显示的文本差异" : error ? "" : "正在加载…"}
              </div>
            )}
            <div role="toolbar" aria-label="审阅操作" className="flex shrink-0 flex-wrap items-center justify-center gap-1 border-t border-divider bg-sidebar px-1 py-1 tabular-nums">
              <div className="flex items-center gap-1">
                <button type="button" className={arrow} disabled={busy || !prev} aria-label="上一个文件" title="上一个文件" onClick={() => prev && panes.showReview(key, prev)}><ChevronLeftIcon /></button>
                <span title={"待审阅 " + (review?.files.length ?? 0) + " 个文件"}>文件 {position}/{session.order.length}</span>
                <button type="button" className={arrow} disabled={busy || !next} aria-label="下一个文件" title="下一个文件" onClick={() => next && panes.showReview(key, next)}><ChevronRightIcon /></button>
              </div>
              <div className="flex items-center gap-1">
                <button type="button" className={arrow} disabled={busy || !block} aria-label="上一处" title="上一处 (K)" onClick={() => select(active - 1)}><ChevronUpIcon /></button>
                <span>第 {block ? active + 1 : 0}/{blocks.length} 处</span>
                <button type="button" className={arrow} disabled={busy || !block} aria-label="下一处" title="下一处 (J)" onClick={() => select(active + 1)}><ChevronDownIcon /></button>
                <span className="w-[7ch] text-muted-foreground">{block && "L" + block.line}</span>
              </div>
              <div className="flex items-center gap-1">
                <button type="button" className={restoreButton} disabled={!canDecideBlock} title="还原此处 (N)" onClick={() => void decide(true, true)}>还原此处</button>
                {scope && (
                  <button type="button" className={arrow} disabled={!canDecideBlock} aria-label="还原并说明原因" title="还原并说明原因" onClick={() => void decide(true, true, true)}>
                    <MessageSquareQuoteIcon />
                  </button>
                )}
                <button type="button" className={keepButton} disabled={!canDecideBlock} title="保留此处 (Y)" onClick={() => void decide(false, true)}>保留此处</button>
              </div>
              {undoButton}
            </div>
          </>
        )}
      </div>
      {compare?.pair && (
        <Dialog open onOpenChange={(open) => !open && setCompare(undefined)}>
          <DialogPopup className="h-[75vh] max-w-4xl overflow-hidden">
            <DialogHeader>
              <DialogTitle className="pe-6 text-base">手改前 → 已保存版本 · {compare.path}</DialogTitle>
            </DialogHeader>
            <ManualComparison path={compare.path} pair={compare.pair} />
          </DialogPopup>
        </Dialog>
      )}
    </>
  );
}

function ManualComparison({ path, pair }: { path: string; pair: GetReviewFileResponse }) {
  const [active, setActive] = useState(0);
  const previous = useMemo(() => ({ ...pair, baseText: pair.beforeManualText! }), [pair]);
  const diff = useMemo(() => reviewDiff(previous.baseText, previous.text), [previous]);
  if (!diff.blocks.length) return <p className="px-6 text-sm">已保存版本与手改前一致。</p>;
  return (
    <ReviewCode ref={null} path={path} pair={previous} rows={diff.rows} blocks={diff.blocks} active={active} compact={false} onSelect={setActive} />
  );
}

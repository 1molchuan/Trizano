// Read-only large plain-text file viewer: fetches 256 KiB byte chunks via HTTP
// Range, keeps at most 4 chunks (~1 MiB) in memory, renders only visible lines
// with fixed line height and no wrapping, and tails EOF while pinned & visible.

import { ArrowDownToLineIcon, ArrowUpToLineIcon, DownloadIcon, FileQuestionIcon } from "lucide-react";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { Skeleton } from "~/components/ui/skeleton";
import { formatBytes } from "~/lib/format";
import { useSetting } from "~/lib/settings";

import { CHUNK_BYTES, MAX_CHUNKS, countNewlinesBetween, sliceChunksToLines, type ByteChunk } from "./largeText";

/** Extra lines rendered above and below the viewport to absorb fast wheel scrolling. */
const OVERSCAN_LINES = 15;
/** Prefetch the next/previous chunk when within this many lines (~3-4 screens) of a loaded edge. */
const LOAD_MARGIN_LINES = 80;
/** Poll file size every 2 s while pinned to EOF and visible, balancing tail latency against remote requests. */
const FOLLOW_INTERVAL_MS = 2_000;
/** Scroll distance (px, ~2 lines) from bottom that counts as pinned to EOF for tail-follow. */
const TAIL_THRESHOLD_PX = 40;
/** Top and bottom padding (px) inside the scroll surface, matching CodePreview's py-2. */
const VERTICAL_PAD = 8;

interface WindowState {
  chunks: ByteChunk[];
  totalSize: number;
  /** 1-based line number of slice.lines[0], or null when not continuously read from byte 0. */
  firstLine: number | null;
}

type PendingScroll = { kind: "delta"; dy: number } | { kind: "to"; top: number } | { kind: "bottom" };

interface RangeResult {
  offset: number;
  bytes: Uint8Array;
  total: number;
  outOfRange?: boolean;
}

async function fetchRange(url: string, start: number, end: number, signal: AbortSignal): Promise<RangeResult> {
  const res = await fetch(url, {
    headers: { Range: `bytes=${start}-${end}` },
    signal,
    cache: "no-store",
  });
  if (res.status === 206) {
    const cr = res.headers.get("content-range") ?? "";
    const match = /^bytes (\d+)-(\d+)\/(\d+)$/.exec(cr);
    if (!match) throw new Error(`无效的 Content-Range：${cr}`);
    return {
      offset: Number(match[1]),
      bytes: new Uint8Array(await res.arrayBuffer()),
      total: Number(match[3]),
    };
  }
  if (res.status === 200) {
    const bytes = new Uint8Array(await res.arrayBuffer());
    return { offset: 0, bytes, total: bytes.byteLength };
  }
  if (res.status === 416) {
    const cr = res.headers.get("content-range") ?? "";
    const match = /^bytes \*\/(\d+)$/.exec(cr);
    return { offset: 0, bytes: new Uint8Array(0), total: match ? Number(match[1]) : 0, outOfRange: true };
  }
  throw new Error(`加载失败（HTTP ${res.status}）`);
}

async function fetchTotalSize(url: string, signal: AbortSignal): Promise<number | null> {
  const res = await fetch(url, { method: "HEAD", signal, cache: "no-store" });
  if (!res.ok) return null;
  const raw = res.headers.get("content-length");
  if (raw === null) return null;
  const size = Number(raw);
  return Number.isFinite(size) && size >= 0 ? size : null;
}

export function LargeTextView(props: {
  url: string;
  downloadUrl?: string;
  /** Short notice shown in the toolbar, e.g. "文件较大，只读查看". */
  notice?: string;
}) {
  const { url, downloadUrl, notice } = props;
  const codeFontSize = useSetting("codeFontSize");
  const lineHeight = Math.round(codeFontSize * 1.5);

  const [win, setWin] = useState<WindowState | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewportHeight, setViewportHeight] = useState(600);
  const [atTail, setAtTail] = useState(false);
  const [pctInput, setPctInput] = useState("");

  const scrollRef = useRef<HTMLDivElement>(null);
  const winRef = useRef<WindowState | null>(null);
  winRef.current = win;
  const fetchingRef = useRef(false);
  const genRef = useRef(0);
  const abortRef = useRef<AbortController | null>(null);
  const pendingScrollRef = useRef<PendingScroll | null>(null);
  const lastScrollTopRef = useRef(0);

  const windowStart = win && win.chunks.length > 0 ? win.chunks[0]!.offset : 0;
  const windowEnd = win && win.chunks.length > 0 ? win.chunks[win.chunks.length - 1]!.offset + win.chunks[win.chunks.length - 1]!.bytes.byteLength : 0;
  const atStart = windowStart === 0;
  const atEnd = win !== null && windowEnd >= win.totalSize;

  const slice = useMemo(
    () => (win ? sliceChunksToLines(win.chunks, { atStart, atEnd }) : null),
    [win, atStart, atEnd],
  );
  const sliceRef = useRef(slice);
  sliceRef.current = slice;

  const totalLines = slice?.lines.length ?? 0;
  const totalHeight = totalLines * lineHeight + VERTICAL_PAD * 2;
  const maxScroll = Math.max(0, totalHeight - viewportHeight);

  const approxPercent = useMemo(() => {
    if (!win || !slice || win.totalSize === 0) return 0;
    const localFrac = maxScroll > 0 ? Math.min(1, Math.max(0, scrollTop / maxScroll)) : atEnd ? 1 : 0;
    const approxByte = slice.startOffset + localFrac * (slice.endOffset - slice.startOffset);
    return Math.round((approxByte / win.totalSize) * 100);
  }, [win, slice, maxScroll, scrollTop, atEnd]);

  const startJump = useCallback(() => {
    abortRef.current?.abort();
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    fetchingRef.current = false;
    return { gen: ++genRef.current, signal: ctrl.signal };
  }, []);

  const loadFromStart = useCallback(async () => {
    const { gen, signal } = startJump();
    setError(null);
    setAtTail(false);
    try {
      const res = await fetchRange(url, 0, CHUNK_BYTES - 1, signal);
      if (gen !== genRef.current) return;
      const chunks: ByteChunk[] = res.bytes.byteLength > 0 ? [{ offset: res.offset, bytes: res.bytes }] : [];
      pendingScrollRef.current = { kind: "to", top: 0 };
      setWin({ chunks, totalSize: res.total, firstLine: 1 });
    } catch (err) {
      if (signal.aborted || gen !== genRef.current) return;
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [url, startJump]);

  const loadFromEnd = useCallback(async () => {
    const { gen, signal } = startJump();
    setError(null);
    try {
      const headSize = await fetchTotalSize(url, signal);
      if (gen !== genRef.current) return;
      const knownSize = headSize ?? winRef.current?.totalSize ?? 0;
      if (knownSize === 0) {
        pendingScrollRef.current = { kind: "to", top: 0 };
        setWin({ chunks: [], totalSize: 0, firstLine: 1 });
        setAtTail(true);
        return;
      }
      const start = Math.max(0, knownSize - CHUNK_BYTES);
      let res = await fetchRange(url, start, knownSize - 1, signal);
      if (gen !== genRef.current) return;
      if (res.outOfRange && res.total > 0) {
        const clampedStart = Math.max(0, res.total - CHUNK_BYTES);
        res = await fetchRange(url, clampedStart, res.total - 1, signal);
        if (gen !== genRef.current) return;
      }
      const chunks: ByteChunk[] = res.bytes.byteLength > 0 ? [{ offset: res.offset, bytes: res.bytes }] : [];
      pendingScrollRef.current = { kind: "bottom" };
      setWin({ chunks, totalSize: res.total, firstLine: res.offset === 0 ? 1 : null });
      setAtTail(true);
    } catch (err) {
      if (signal.aborted || gen !== genRef.current) return;
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [url, startJump]);

  const jumpToPercent = useCallback(
    async (rawPct: number) => {
      const pct = Math.max(0, Math.min(100, rawPct));
      if (pct <= 0) {
        await loadFromStart();
        return;
      }
      if (pct >= 100) {
        await loadFromEnd();
        return;
      }
      const cur = winRef.current;
      if (!cur || cur.totalSize === 0) return;
      const { gen, signal } = startJump();
      setError(null);
      setAtTail(false);
      try {
        const targetByte = Math.floor((pct / 100) * cur.totalSize);
        const start = Math.max(0, targetByte - Math.floor(CHUNK_BYTES / 2));
        const end = Math.min(cur.totalSize - 1, start + CHUNK_BYTES - 1);
        const res = await fetchRange(url, start, end, signal);
        if (gen !== genRef.current) return;
        const chunks: ByteChunk[] = res.bytes.byteLength > 0 ? [{ offset: res.offset, bytes: res.bytes }] : [];
        const nextAtStart = res.offset === 0;
        const nextAtEnd = res.offset + res.bytes.byteLength >= res.total;
        const nextSlice = sliceChunksToLines(chunks, { atStart: nextAtStart, atEnd: nextAtEnd });
        const span = Math.max(1, nextSlice.endOffset - nextSlice.startOffset);
        const frac = Math.min(1, Math.max(0, (targetByte - nextSlice.startOffset) / span));
        const targetTop = Math.floor(frac * nextSlice.lines.length) * lineHeight;
        pendingScrollRef.current = { kind: "to", top: targetTop };
        setWin({ chunks, totalSize: res.total, firstLine: nextAtStart ? 1 : null });
      } catch (err) {
        if (signal.aborted || gen !== genRef.current) return;
        setError(err instanceof Error ? err.message : String(err));
      }
    },
    [url, lineHeight, loadFromStart, loadFromEnd, startJump],
  );

  const loadNext = useCallback(async () => {
    const cur = winRef.current;
    const curSlice = sliceRef.current;
    if (!cur || !curSlice || fetchingRef.current || cur.chunks.length === 0) return;
    const last = cur.chunks[cur.chunks.length - 1]!;
    const end = last.offset + last.bytes.byteLength;
    if (end >= cur.totalSize) return;

    fetchingRef.current = true;
    const gen = genRef.current;
    const signal = abortRef.current!.signal;
    try {
      const fetchEnd = Math.min(cur.totalSize - 1, end + CHUNK_BYTES - 1);
      const res = await fetchRange(url, end, fetchEnd, signal);
      if (gen !== genRef.current || res.outOfRange) return;

      const combined = [...cur.chunks, { offset: res.offset, bytes: res.bytes }];
      let nextChunks = combined;
      let removedLines = 0;
      if (combined.length > MAX_CHUNKS) {
        nextChunks = combined.slice(combined.length - MAX_CHUNKS);
        const nextAtStart = nextChunks[0]!.offset === 0;
        const nextAtEnd = nextChunks[nextChunks.length - 1]!.offset + nextChunks[nextChunks.length - 1]!.bytes.byteLength >= res.total;
        const nextSlice = sliceChunksToLines(nextChunks, { atStart: nextAtStart, atEnd: nextAtEnd });
        removedLines = countNewlinesBetween(combined, curSlice.startOffset, nextSlice.startOffset);
        pendingScrollRef.current = { kind: "delta", dy: -removedLines * lineHeight };
        const nextFirstLine = cur.firstLine !== null && nextSlice.alignedStart ? cur.firstLine + removedLines : null;
        setWin({ chunks: nextChunks, totalSize: res.total, firstLine: nextFirstLine });
      } else {
        setWin({ chunks: nextChunks, totalSize: res.total, firstLine: cur.firstLine });
      }
    } catch (err) {
      if (!signal.aborted && gen === genRef.current) {
        setError(err instanceof Error ? err.message : String(err));
      }
    } finally {
      if (gen === genRef.current) fetchingRef.current = false;
    }
  }, [url, lineHeight]);

  const loadPrev = useCallback(async () => {
    const cur = winRef.current;
    const curSlice = sliceRef.current;
    if (!cur || !curSlice || fetchingRef.current || cur.chunks.length === 0) return;
    const first = cur.chunks[0]!;
    if (first.offset <= 0) return;

    fetchingRef.current = true;
    const gen = genRef.current;
    const signal = abortRef.current!.signal;
    try {
      const fetchStart = Math.max(0, first.offset - CHUNK_BYTES);
      const res = await fetchRange(url, fetchStart, first.offset - 1, signal);
      if (gen !== genRef.current || res.outOfRange) return;

      const combined = [{ offset: res.offset, bytes: res.bytes }, ...cur.chunks];
      const nextChunks = combined.length > MAX_CHUNKS ? combined.slice(0, MAX_CHUNKS) : combined;
      const nextAtStart = nextChunks[0]!.offset === 0;
      const nextAtEnd = nextChunks[nextChunks.length - 1]!.offset + nextChunks[nextChunks.length - 1]!.bytes.byteLength >= res.total;
      const nextSlice = sliceChunksToLines(nextChunks, { atStart: nextAtStart, atEnd: nextAtEnd });
      const addedLines = countNewlinesBetween(nextChunks, nextSlice.startOffset, curSlice.startOffset);
      pendingScrollRef.current = { kind: "delta", dy: addedLines * lineHeight };
      const nextFirstLine = nextAtStart
        ? 1
        : cur.firstLine !== null && nextSlice.alignedStart
          ? Math.max(1, cur.firstLine - addedLines)
          : null;
      setWin({ chunks: nextChunks, totalSize: res.total, firstLine: nextFirstLine });
    } catch (err) {
      if (!signal.aborted && gen === genRef.current) {
        setError(err instanceof Error ? err.message : String(err));
      }
    } finally {
      if (gen === genRef.current) fetchingRef.current = false;
    }
  }, [url, lineHeight]);

  // Initial fetch from file start on mount or URL change.
  useEffect(() => {
    void loadFromStart();
    return () => {
      genRef.current++;
      abortRef.current?.abort();
    };
  }, [loadFromStart]);

  // Track scroll container height for virtual window calculations.
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;
    const update = () => setViewportHeight(el.clientHeight || 600);
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [win !== null]);

  // Apply scroll anchoring synchronously before paint when chunks are prepended, evicted, or jumped.
  useLayoutEffect(() => {
    const action = pendingScrollRef.current;
    const el = scrollRef.current;
    if (!action || !el) return;
    pendingScrollRef.current = null;
    if (action.kind === "delta") {
      el.scrollTop = Math.max(0, el.scrollTop + action.dy);
    } else if (action.kind === "to") {
      el.scrollTop = Math.max(0, action.top);
    } else {
      el.scrollTop = el.scrollHeight;
    }
    lastScrollTopRef.current = el.scrollTop;
    setScrollTop(el.scrollTop);
  }, [win]);

  // If the first chunk has so few lines that it doesn't fill the viewport, fetch more up to MAX_CHUNKS.
  useEffect(() => {
    if (!win || !slice || fetchingRef.current) return;
    if (win.chunks.length < MAX_CHUNKS && !atEnd && totalHeight <= viewportHeight) {
      void loadNext();
    }
  }, [win, slice, atEnd, totalHeight, viewportHeight, loadNext]);

  // Tail-f follow: while pinned to EOF and tab is visible, poll file size every 2 s and append new bytes.
  useEffect(() => {
    if (!atTail || !atEnd) return;
    let timer: ReturnType<typeof setInterval> | null = null;

    const poll = async () => {
      if (document.visibilityState !== "visible" || fetchingRef.current) return;
      const cur = winRef.current;
      const curSlice = sliceRef.current;
      if (!cur || !curSlice) return;
      const gen = genRef.current;
      const signal = abortRef.current!.signal;
      fetchingRef.current = true;
      try {
        const nextSize = await fetchTotalSize(url, signal);
        if (gen !== genRef.current || nextSize === null || nextSize === cur.totalSize) return;
        if (nextSize < cur.totalSize) {
          // File was truncated/rotated on disk: reload from the new tail.
          const start = Math.max(0, nextSize - CHUNK_BYTES);
          const res = nextSize > 0 ? await fetchRange(url, start, nextSize - 1, signal) : { offset: 0, bytes: new Uint8Array(0), total: 0 };
          if (gen !== genRef.current) return;
          const chunks: ByteChunk[] = res.bytes.byteLength > 0 ? [{ offset: res.offset, bytes: res.bytes }] : [];
          pendingScrollRef.current = { kind: "bottom" };
          setWin({ chunks, totalSize: res.total, firstLine: res.offset === 0 ? 1 : null });
          return;
        }
        const delta = nextSize - cur.totalSize;
        if (delta > CHUNK_BYTES) {
          const res = await fetchRange(url, nextSize - CHUNK_BYTES, nextSize - 1, signal);
          if (gen !== genRef.current) return;
          pendingScrollRef.current = { kind: "bottom" };
          setWin({ chunks: [{ offset: res.offset, bytes: res.bytes }], totalSize: res.total, firstLine: null });
          return;
        }
        const res = await fetchRange(url, cur.totalSize, nextSize - 1, signal);
        if (gen !== genRef.current || res.outOfRange) return;
        const last = cur.chunks[cur.chunks.length - 1];
        let nextChunks: ByteChunk[];
        let nextFirstLine = cur.firstLine;
        if (last && last.bytes.byteLength + res.bytes.byteLength <= CHUNK_BYTES) {
          // Merge small tail appends into the final chunk so steady logging doesn't evict 256 KiB chunks.
          const merged = new Uint8Array(last.bytes.byteLength + res.bytes.byteLength);
          merged.set(last.bytes, 0);
          merged.set(res.bytes, last.bytes.byteLength);
          nextChunks = [...cur.chunks.slice(0, -1), { offset: last.offset, bytes: merged }];
        } else {
          const combined = [...cur.chunks, { offset: res.offset, bytes: res.bytes }];
          if (combined.length > MAX_CHUNKS) {
            nextChunks = combined.slice(combined.length - MAX_CHUNKS);
            const nextSlice = sliceChunksToLines(nextChunks, { atStart: nextChunks[0]!.offset === 0, atEnd: true });
            const removedLines = countNewlinesBetween(combined, curSlice.startOffset, nextSlice.startOffset);
            nextFirstLine = cur.firstLine !== null && nextSlice.alignedStart ? cur.firstLine + removedLines : null;
          } else {
            nextChunks = combined;
          }
        }
        pendingScrollRef.current = { kind: "bottom" };
        setWin({ chunks: nextChunks, totalSize: res.total, firstLine: nextFirstLine });
      } catch {
        // Ignore transient poll errors; next tick retries while visible.
      } finally {
        if (gen === genRef.current) fetchingRef.current = false;
      }
    };

    const syncTimer = () => {
      if (timer !== null) {
        clearInterval(timer);
        timer = null;
      }
      if (document.visibilityState === "visible") {
        timer = setInterval(() => void poll(), FOLLOW_INTERVAL_MS);
      }
    };

    syncTimer();
    document.addEventListener("visibilitychange", syncTimer);
    return () => {
      document.removeEventListener("visibilitychange", syncTimer);
      if (timer !== null) clearInterval(timer);
    };
  }, [atTail, atEnd, url]);

  const handleScroll = () => {
    const el = scrollRef.current;
    if (!el || !win) return;
    const nextTop = el.scrollTop;
    const dy = nextTop - lastScrollTopRef.current;
    lastScrollTopRef.current = nextTop;
    setScrollTop(nextTop);

    const distFromBottom = el.scrollHeight - (nextTop + el.clientHeight);
    const pinnedBottom = atEnd && distFromBottom <= TAIL_THRESHOLD_PX;
    if (pinnedBottom !== atTail) setAtTail(pinnedBottom);

    const marginPx = LOAD_MARGIN_LINES * lineHeight;
    if (dy > 0 && !atEnd && distFromBottom <= marginPx) {
      void loadNext();
    } else if (dy < 0 && !atStart && nextTop <= marginPx) {
      void loadPrev();
    }
  };

  if (error && !win) {
    return (
      <PaneEmpty icon={FileQuestionIcon} action={{ label: "重试", run: () => void loadFromStart() }}>
        {error}
      </PaneEmpty>
    );
  }

  if (!win || !slice) {
    return (
      <div className="flex flex-col gap-2.5 p-4">
        <Skeleton className="h-4 w-3/5" />
        <Skeleton className="h-4 w-4/5" />
        <Skeleton className="h-4 w-2/5" />
      </div>
    );
  }

  const startIdx = Math.max(0, Math.floor((scrollTop - VERTICAL_PAD) / lineHeight) - OVERSCAN_LINES);
  const endIdx = Math.min(totalLines, Math.ceil((scrollTop + viewportHeight - VERTICAL_PAD) / lineHeight) + OVERSCAN_LINES);
  const showLineNumbers = win.firstLine !== null;
  const maxLineNumber = showLineNumbers ? win.firstLine! + totalLines : 0;
  const gutterWidth = showLineNumbers ? `calc(${Math.max(4, String(maxLineNumber).length)}ch + 1.75rem)` : undefined;

  return (
    <div className="flex h-full min-h-0 flex-col bg-background">
      <div className="flex shrink-0 flex-wrap items-center gap-x-2.5 gap-y-1 border-divider border-b bg-sidebar/50 px-3 py-1 text-muted-foreground text-xs">
        {notice && <span className="font-medium text-foreground">{notice}</span>}
        <span className="tabular-nums">{formatBytes(win.totalSize)}</span>
        <span className="tabular-nums">约 {approxPercent}%</span>
        {atTail && atEnd && (
          <span className="inline-flex items-center gap-1 text-primary">
            <span className="size-1.5 rounded-full bg-primary" />
            跟随中
          </span>
        )}
        <div className="ms-auto flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => void loadFromStart()}
            className="inline-flex h-6 cursor-pointer items-center gap-1 rounded px-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          >
            <ArrowUpToLineIcon className="size-3" />
            开头
          </button>
          <button
            type="button"
            onClick={() => void loadFromEnd()}
            className="inline-flex h-6 cursor-pointer items-center gap-1 rounded px-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          >
            <ArrowDownToLineIcon className="size-3" />
            结尾
          </button>
          <form
            className="inline-flex items-center gap-1"
            onSubmit={(e) => {
              e.preventDefault();
              const parsed = Number.parseFloat(pctInput);
              if (Number.isFinite(parsed)) {
                void jumpToPercent(parsed);
                setPctInput("");
              }
            }}
          >
            <input
              type="text"
              inputMode="decimal"
              value={pctInput}
              onChange={(e) => setPctInput(e.target.value)}
              placeholder={`${approxPercent}`}
              aria-label="跳转到百分比"
              className="h-6 w-12 rounded border border-border bg-background px-1.5 text-end text-foreground text-xs tabular-nums outline-none focus:border-ring"
            />
            <span>%</span>
            <button
              type="submit"
              className="inline-flex h-6 cursor-pointer items-center rounded px-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            >
              跳转
            </button>
          </form>
          {downloadUrl && (
            <a
              href={downloadUrl}
              download
              className="inline-flex h-6 items-center gap-1 rounded px-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            >
              <DownloadIcon className="size-3" />
              下载
            </a>
          )}
        </div>
      </div>
      {error && (
        <div className="shrink-0 border-destructive/40 border-b bg-destructive/10 px-3 py-1 text-destructive text-xs">
          {error}
        </div>
      )}
      <div
        ref={scrollRef}
        onScroll={handleScroll}
        className="pane-scroll min-h-0 flex-1 overflow-auto"
      >
        <div
          className="w-max min-w-full"
          style={{
            fontFamily: "var(--font-mono)",
            fontSize: codeFontSize,
            whiteSpace: "pre",
            tabSize: 4,
            paddingTop: VERTICAL_PAD + startIdx * lineHeight,
            paddingBottom: VERTICAL_PAD + (totalLines - endIdx) * lineHeight,
          }}
        >
          {slice.lines.slice(startIdx, endIdx).map((text, offset) => {
            const idx = startIdx + offset;
            return (
              <div
                key={idx}
                className="flex"
                style={{ height: lineHeight, lineHeight: `${lineHeight}px` }}
              >
                {showLineNumbers && (
                  <span
                    className="shrink-0 select-none ps-3 pe-4 text-end text-muted-foreground tabular-nums"
                    style={{ width: gutterWidth }}
                  >
                    {win.firstLine! + idx}
                  </span>
                )}
                <span className={showLineNumbers ? "pe-4" : "px-3"}>{text}</span>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

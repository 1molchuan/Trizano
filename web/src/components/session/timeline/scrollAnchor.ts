// Where the reader left a conversation, by the row at the top of the view
// rather than by pixels (after t3code's timelineScrollAnchoring.ts), so it
// comes back in place though rows loaded or changed height meanwhile.

/** A row and how far its top sits below the top of the view, in px: negative once it started above. */
export interface ScrollAnchor {
  itemId: string;
  offset: number;
}

export const MAX_ANCHORS = 50;

/** Anchors by key, the least recently used dropped past max. */
export function anchorCache(max = MAX_ANCHORS) {
  const anchors = new Map<string, ScrollAnchor>();
  return {
    get(key: string): ScrollAnchor | undefined {
      const anchor = anchors.get(key);
      if (anchor) {
        anchors.delete(key);
        anchors.set(key, anchor);
      }
      return anchor;
    },
    set(key: string, anchor: ScrollAnchor) {
      anchors.delete(key);
      anchors.set(key, anchor);
      if (anchors.size > max) anchors.delete(anchors.keys().next().value!);
    },
    delete(key: string) {
      anchors.delete(key);
    },
  };
}

/** A row's box against the view: top and bottom in px below the top of the view. */
export interface RowBox {
  top: number;
  bottom: number;
}

/**
 * The row the view starts in, of rows in document order, which in a column
 * of blocks puts their tops in order, a row nested in another after it. The
 * last row starting at or above the view's top, when it reaches into the
 * view; else the first one after it. box reads a row's box, O(log n) times.
 */
export function anchorRow(count: number, box: (i: number) => RowBox): number | undefined {
  let lo = 0;
  let hi = count; // the first row starting below the top of the view
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (box(mid).top <= 0) lo = mid + 1;
    else hi = mid;
  }
  const covering = lo - 1;
  if (covering >= 0 && box(covering).bottom > 0) return covering;
  return lo < count ? lo : undefined;
}

/** How far to scroll by to put the anchor's row, now top px below the top of the view, back at its offset. */
export function restoreBy(anchor: ScrollAnchor, top: number): number {
  return top - anchor.offset;
}
